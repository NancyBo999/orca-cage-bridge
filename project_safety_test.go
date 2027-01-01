package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestPickerExcludesUnsafeDirectoriesAndBadIndices(t *testing.T) {
	s := newSandbox(t)
	second := addShare(t, s, "中文 项目")
	addShare(t, s, "line\nbreak")
	addShare(t, s, "hidden\u202eabc")
	link := filepath.Join(s.home, "alias")
	if err := os.Symlink(s.dir, link); err != nil {
		t.Fatal(err)
	}
	badGit := addShare(t, s, "linked")
	writeFile(t, badGit+"/.git", "gitdir: ../out-of-scope")
	raw, _ := os.ReadFile(s.home + "/ready")
	data, err := readStatus(raw, s.home+"/.claude-cage/config.json")
	if err != nil {
		t.Fatal(err)
	}
	data.Groups = append(data.Groups, projectGroup{Workspace: s.dir, Folders: []string{s.dir, link, "/"}})
	got := projectList(data)
	if !slices.Equal(got, []string{s.dir, second}) {
		t.Errorf("invalid project list %q", got)
	}
	for _, a := range []string{"", "cancel\n", "project:-1\n", "project:2\n", "project:01\n", "project:1\n\n", " 1", "project:1", "1001\n", "project:0\nproject:1\n"} {
		if projectChoice(a, 2) != -1 {
			t.Errorf("malformed decision accepted: %q", a)
		}
	}
	if projectChoice("project:1\n", 2) != 1 || projectChoice("project:0\n", 2) != 0 {
		t.Error("valid decision was ignored")
	}
}

func TestMacSelectionIsRecheckedAndDoesNotFallback(t *testing.T) {
	for _, scenario := range []string{"cancel", "out-of-range", "swapped", "removed", "revoked", "wrong-mount", "changed-account", "moved", "unavailable", "too-long", "invisible", "shutdown", "expired", "ok"} {
		t.Run(scenario, func(t *testing.T) {
			s := newSandbox(t)
			target := addShare(t, s, "new")
			b := bridge{team: projectTeam(s.home), home: s.home, dir: s.home, timeout: time.Second}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			task := "change title"
			if scenario == "invisible" {
				task += "\u202ehidden"
			}
			if scenario == "too-long" {
				task = strings.Repeat("x", 32001)
			}
			if scenario == "unavailable" {
				writeFile(t, s.home+"/fail", "")
			}
			if scenario == "expired" {
				cancel()
			}
			calls := 0
			b.choose = func(_ context.Context, d projectDialog) int {
				calls++
				if d.Task != task || d.Current != "" || !slices.Contains(d.Paths, target) {
					t.Fatal("misleading scope in chooser")
				}
				switch scenario {
				case "cancel":
					return -1
				case "out-of-range":
					return len(d.Paths)
				case "revoked":
					writeFile(t, s.home+"/locked", "")
				case "wrong-mount":
					writeFile(t, s.home+"/mismatch", "")
				case "changed-account":
					writeFile(t, s.home+"/roster", "{}")
				case "moved":
					b.team.dir = target
				case "shutdown":
					cancel()
				case "swapped", "removed":
					if err := os.Rename(target, target+"-old"); err != nil {
						t.Fatal(err)
					}
					if scenario == "swapped" {
						if err := os.Mkdir(target, 0700); err != nil {
							t.Fatal(err)
						}
					}
				}
				return slices.Index(d.Paths, target)
			}
			got, err := b.chooseProject(ctx, "", task)
			if scenario == "ok" {
				if err != nil || got.dir != target || calls != 1 {
					t.Error("incorrect selection", got, err)
				}
			} else if err == nil || got.dir != "" || calls > 1 {
				t.Errorf("invalid decision activated %q", got.dir)
			}
			if (scenario == "too-long" || scenario == "invisible" || scenario == "expired" || scenario == "unavailable") && calls != 0 {
				t.Error("unusable confirmation appeared")
			}
		})
	}
}

func TestInterruptedPickerNeverDeliversOrCarriesTheTask(t *testing.T) {
	s := newSandbox(t)
	waiting := make(chan struct{})
	stopped := make(chan struct{})
	r := openPickerChat(t, s, s.home, func(ctx context.Context, d projectDialog) int { close(waiting); <-ctx.Done(); close(stopped); return 0 }, native)
	r.send(t, initFixture)
	if _, err := io.WriteString(r.in, projectInput("选项目\nNEVER_DELIVER")); err != nil {
		t.Fatal(err)
	}
	select {
	case <-waiting:
	case <-time.After(3 * time.Second):
		t.Fatal("no picker")
	}
	r.send(t, `{"type":"control_request","request_id":"stop","request":{"subtype":"interrupt"}}`)
	select {
	case <-stopped:
	case <-time.After(3 * time.Second):
		t.Fatal("picker still open")
	}
	r.send(t, projectInput("ordinary"))
	r.finish(t)
	starts, users, _ := deliveries(t, s)
	if len(starts) != 1 || len(users) != 1 || !bytes.Contains(users[0].Msg["content"], []byte("ordinary")) || bytes.Contains(users[0].Msg["content"], []byte("NEVER_DELIVER")) {
		t.Fatal("sent cancelled task or changed projects")
	}
}

func TestNoWorkerOrOldFileOperationInSelectedProject(t *testing.T) {
	var guest, sdk bytes.Buffer
	w := sessionWire{selected: true, dir: "/demo", ctx: context.Background(), team: &team{}, guest: &frameWriter{dst: &guest}, sdk: &frameWriter{dst: &sdk}}
	init, err := filterSessionLine([]byte(initFixture), false, &w)
	if err != nil || bytes.Contains(init, []byte("orca_team")) {
		t.Errorf("a cross-project tool was advertised: %s (%v)", init, err)
	}
	for _, sub := range []string{"seed_read_state", "rewind_files", "set_cwd"} {
		line := []byte(`{"type":"control_request","request_id":"test","request":{"subtype":"` + sub + `","path":"/wrong/project"}}`)
		if err := w.forward(line, false); err != nil {
			t.Error(err)
		}
		if guest.Len() != 0 || !strings.Contains(sdk.String(), "error") {
			t.Errorf("control reached selected project: %s", sub)
		}
		guest.Reset()
		sdk.Reset()
	}
}

func TestAttachmentCannotSmuggleTaskIntoOldDirectory(t *testing.T) {
	s := newSandbox(t)
	r := openPickerChat(t, s, s.dir, func(_ context.Context, d projectDialog) int { return 0 }, native)
	r.send(t, initFixture)
	var f fields
	_ = json.Unmarshal([]byte(projectInput("选项目")), &f)
	f["message"] = json.RawMessage(`{"role":"user","content":[{"type":"image","source":{"data":"PRIVATE"}},{"type":"text","text":"选项目\nedit file"}]}`)
	b, _ := json.Marshal(f)
	reply := r.send(t, string(b))
	r.finish(t)
	_, users, _ := deliveries(t, s)
	if len(users) != 0 || !strings.Contains(reply.text("result"), "未发送") || strings.Contains(reply.text("result"), "PRIVATE") {
		t.Error("a combined task with hidden extra input reached the prior project")
	}
}

func TestFailedRestoreDoesNotReleaseTask(t *testing.T) {
	s := newSandbox(t)
	r := openPickerChat(t, s, s.home, func(_ context.Context, d projectDialog) int { return 0 }, native)
	r.send(t, initFixture)
	writeFile(t, s.home+"/fail-init", "")
	_, err := io.WriteString(r.in, projectInput("选项目\nNEVER_DELIVER"))
	if err != nil {
		t.Fatal(err)
	}
	out, _ := io.ReadAll(r.out)
	if code := <-r.done; code == 0 || strings.Contains(r.diag.String()+string(out), "PRIVATE") {
		t.Error("restore failure leaked or accepted", code)
	}
	_, users, _ := deliveries(t, s)
	if len(users) > 0 {
		t.Fatal("guest saw task after failing handshake")
	}
}

// An interrupt that arrives after the Mac confirmation but while the guest
// is still initializing must not release the attached task on startup.
func TestStopBetweenChoiceAndNewGuestReady(t *testing.T) {
	for _, tc := range []struct {
		name   string
		frames int
	}{
		{"stop", 0},
		{"heartbeats-before-stop", 2},
		{"backlog-limit", maxPendingFrames + 1},
	} {
		t.Run(tc.name, func(t *testing.T) { checkStopDuringRestore(t, tc.frames) })
	}
}

func holdProjectRestore(t *testing.T) (sandbox, *pickerRun, string) {
	t.Helper()
	s := newSandbox(t)
	initializing := s.home + "/restoring"
	restore := s.home + "/continue"
	r := openPickerChat(t, s, s.home, func(_ context.Context, _ projectDialog) int {
		code := strings.Replace(projectGuest, `save(req["subtype"],req=req)`, `save(req["subtype"],req=req)
        if req["subtype"]=="initialize":
            import time
            open(home+"/restoring","w").close()
            while not os.path.exists(home+"/continue"):time.sleep(.01)`, 1)
		writeFileSafe := os.WriteFile(s.home+"/next", []byte(code), 0700)
		if writeFileSafe != nil || os.Rename(s.home+"/next", s.home+"/chat") != nil {
			return -1
		}
		return 0
	}, native)
	r.send(t, initFixture)
	if _, err := io.WriteString(r.in, projectInput("选项目\nDO_NOT_START")); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 250; i++ {
		if _, err := os.Stat(initializing); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := os.Stat(initializing); err != nil {
		t.Fatal("guest did not reach the test barrier")
	}
	return s, r, restore
}

func checkStopDuringRestore(t *testing.T, frames int) {
	t.Helper()
	s, r, restore := holdProjectRestore(t)
	heartbeat := "{\"type\":\"keep_alive\"}\n"
	stop := "{\"type\":\"control_request\",\"request_id\":\"stop\",\"request\":{\"subtype\":\"interrupt\"}}\n"
	if _, err := io.WriteString(r.in, strings.Repeat(heartbeat, frames)+stop); err != nil {
		t.Fatal(err)
	}
	if frames > maxPendingFrames {
		// The replacement guest still has not acknowledged initialization.
		// Overflow must close this connection without sending the task.
		if code := <-r.done; code != 65 || !strings.Contains(r.diag.String(), errBacklog.Error()) {
			t.Fatalf("unsafe backlog returned %d: %s", code, r.diag.String())
		}
		_, users, _ := deliveries(t, s)
		if len(users) != 0 {
			t.Fatal("task released on overflow")
		}
		return
	}
	writeFile(t, restore, "")
	for {
		line, err := r.out.ReadBytes('\n')
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(line, []byte("control_response")) {
			break
		}
	}
	r.finish(t)
	_, users, _ := deliveries(t, s)
	if len(users) > 0 {
		t.Fatal("task started after the user stopped during the guest handshake")
	}
}

func TestProjectStatusNamesTheSelectionOnTheFirstLine(t *testing.T) {
	s := newSandbox(t)
	target := addShare(t, s, "Project X")
	r := openPickerChat(t, s, s.home, func(_ context.Context, d projectDialog) int { return slices.Index(d.Paths, target) }, native)
	r.send(t, initFixture)
	status := r.send(t, projectInput("选项目")).text("result")
	r.finish(t)
	if !strings.Contains(strings.Split(status, "\n")[0], "Project X") {
		t.Error("project name clipped in narrow chat")
	}
}

// Approval requests for an old file must never appear as edits of the newly
// selected project. Keep the native SDK permission event for current files.
func TestSelectedFilePermissionUsesCurrentProject(t *testing.T) {
	s := newSandbox(t)
	old := addShare(t, s, "old")
	link := filepath.Join(s.dir, "linked")
	if err := os.Symlink(old, link); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, key, path string
		allow           bool
	}{
		{"Edit", "file_path", s.dir + "/file.go", true},
		{"Write", "file_path", "sub/新文件.go", true},
		{"Edit", "file_path", old + "/file.go", false},
		{"Edit", "file_path", s.dir + "-old/file.go", false},
		{"Read", "file_path", "linked/old.go", false},
		{"Write", "file_path", "../old/new.go", false},
		{"Grep", "path", old, false},
		{"Glob", "path", s.dir, true},
		{"Edit", "file_path", "", false},
		{"Bash", "command", "ls", false},
	} {
		var guest, sdk bytes.Buffer
		w := sessionWire{selected: true, dir: s.dir, team: &team{}, guest: &frameWriter{dst: &guest}, sdk: &frameWriter{dst: &sdk}}
		raw, _ := json.Marshal(map[string]any{"type": "control_request", "request_id": "permission", "request": map[string]any{"subtype": "can_use_tool", "tool_name": tc.name, "input": map[string]string{tc.key: tc.path}}})
		if err := w.receive(raw); err != nil {
			t.Fatal(err)
		}
		if tc.allow {
			if strings.TrimSpace(sdk.String()) != string(raw) || guest.Len() != 0 {
				t.Errorf("native approval lost: %s %q", tc.name, tc.path)
			}
		} else if sdk.Len() != 0 || !strings.Contains(guest.String(), `"behavior":"deny"`) || !strings.Contains(guest.String(), `"request_id":"permission"`) {
			t.Errorf("out-of-scope permission reached host: %s %q", tc.name, tc.path)
		}
	}
}
