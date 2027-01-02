package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// Exercise the real process boundary. project.open must receive exactly the
// chat's single root on stdin, even when a different path is in the text.
func firstUseFixture(t *testing.T, s sandbox, linked bool) string {
	t.Helper()
	prior, err := os.ReadFile(s.home + "/ready")
	if err != nil {
		t.Fatal(err)
	}
	dir := addShare(t, s, "new project")
	if linked {
		linkedFixture(t, s, dir)
	}
	if err := os.Rename(s.home+"/ready", s.home+"/granted"); err != nil {
		t.Fatal(err)
	}
	writeFile(t, s.home+"/ready", string(prior))
	return dir
}

func allowFakeOpen(t *testing.T, s sandbox) {
	t.Helper()
	raw, err := os.ReadFile(s.bin)
	if err != nil {
		t.Fatal(err)
	}
	code := `    if test "$3" = project.open; then
        test "$8" = --input && test "$9" = - || exit 50
        cat >>"$HOME/grants"; echo >>"$HOME/grants"
        if test -e "$HOME/openfailed"; then exit 3; fi
        cp "$HOME/granted" "$HOME/ready"
        printf '{"protocol":1,"status":"completed","config_path":"%s/.claude-cage/config.json","data":{"workspace":"ok"}}\n' "$HOME"
        exit 0
    fi
`
	writeFile(t, s.bin, strings.Replace(string(raw), `    if test "$3" = status;`, code+`    if test "$3" = status;`, 1))
}

func TestOrdinaryFirstTurnFollowsTheChatOnce(t *testing.T) {
	for _, name := range []string{"linked", "ordinary", "cancel", "chat-only", "replaced", "failed"} {
		t.Run(name, func(t *testing.T) {
			s := newSandbox(t)
			dir := firstUseFixture(t, s, name == "linked")
			who := projectTeam(dir)
			approvals := 0
			who.confirm = func(_ context.Context, a approval) decision {
				approvals++
				if a.Directory != dir || a.Incoming || a.Selected || !a.Share || !a.WithTask || a.Restricted != (name == "linked") {
					t.Error("wrong project preview")
				}
				if name == "chat-only" {
					return continueChat
				}
				if name == "cancel" {
					return cancelTask
				}
				if name == "replaced" {
					if err := os.Rename(dir, dir+"-old"); err != nil {
						t.Error(err)
					}
					if err := os.Mkdir(dir, 0700); err != nil {
						t.Error(err)
					}
				}
				if name == "failed" {
					writeFile(t, s.home+"/openfailed", "")
				}
				return permitOnce
			}
			r := openPickerWithTeam(t, s, dir, nil, native, who, projectGuest)
			r.send(t, initFixture)
			allowFakeOpen(t, s)
			history := handoffStart + " context]\nEarlier discussed /unrelated.\n" + handoffEnd + "\n\n"
			r.send(t, projectInput(history+"当前项目"))
			if approvals != 0 {
				t.Fatal("probe or receipt requested a share")
			}
			message := r.send(t, projectInput("Read this project."))
			if name == "linked" || name == "ordinary" || name == "chat-only" {
				r.send(t, projectInput("Keep going."))
			}
			r.finish(t)
			starts, users, _ := deliveries(t, s)
			grants, _ := os.ReadFile(s.home + "/grants")
			if approvals != 1 {
				t.Fatalf("expected one request, got %d", approvals)
			}
			if name == "chat-only" {
				if len(grants) != 0 || len(starts) != 1 || len(users) != 2 || users[0].Cwd != s.dir || argValue(starts[0].Args, "--tools") != "" {
					t.Fatal("chat-only choice should not switch, grant or repeat")
				}
				return
			}
			if name == "replaced" || name == "cancel" || name == "failed" {
				if len(users) != 0 || !strings.Contains(message.text("result"), "未发送") || (name != "failed" && len(grants) != 0) {
					t.Errorf("refused or uncertain share forwarded task: %v", users)
				}
				return
			}
			var grant fields
			if json.Unmarshal(grants, &grant) != nil || len(grant) != 3 || grant.text("workspace") != dir || string(grant["add"]) != "true" || string(grant["activate"]) != "false" {
				t.Fatal("unexpected grant", string(grants))
			}
			if len(starts) != 2 || len(users) != 2 || users[0].Cwd != dir || users[1].Cwd != dir || bytes.Contains(users[1].Msg["content"], []byte("/unrelated")) || !bytes.Contains(users[0].Msg["content"], []byte("/unrelated")) {
				t.Fatalf("lost, repeated or misdirected user turn %+v", users)
			}
			if len(starts) > 1 && (argValue(starts[1].Args, "--tools") == "Read,Glob,Grep,Edit,Write") != (name == "linked") {
				t.Error("wrong tools after attaching workspace")
			}
			// A fresh connection relies on the real share state, not remembered approval.
			r = openPickerWithTeam(t, s, dir, nil, native, who, projectGuest)
			r.send(t, initFixture)
			r.send(t, projectInput("Check this project again."))
			r.finish(t)
			if approvals != 1 {
				t.Error("duplicate approval for the same shared directory")
			}
		})
	}
}

func TestUseCurrentProjectRestoresOriginalWithoutShowingPicker(t *testing.T) {
	s := newSandbox(t)
	other := addShare(t, s, "other")
	n := 0
	r := openPickerChat(t, s, s.dir, func(_ context.Context, d projectDialog) int { n++; return slices.Index(d.Paths, other) }, native)
	r.send(t, initFixture)
	r.send(t, projectInput("选项目"))
	r.send(t, projectInput("first"))
	local := r.send(t, projectInput("使用当前项目"))
	r.send(t, projectInput("second"))
	r.finish(t)
	_, users, _ := deliveries(t, s)
	if n != 1 || len(users) != 2 || users[0].Cwd != other || users[1].Cwd != s.dir || !strings.Contains(local.text("result"), s.dir) || string(local["num_turns"]) != "0" {
		t.Fatal("did not restore actual chat directory", n, len(users), local.text("result"))
	}
}

func TestFirstUseNeverOffersContainersOrProviderData(t *testing.T) {
	s := newSandbox(t)
	for _, path := range []string{"/orca/workspaces/Home", "/.gemini", "/.gemini/antigravity", "/.agents", "/.ssh", "/Library", "/Downloads", "/.config/secret"} {
		b := bridge{home: s.home, team: projectTeam(s.home + path)}
		if b.shareCandidate() {
			t.Errorf("offered broad or private directory %s", path)
		}
	}
}

func TestTemporaryProjectExpiresButExplicitDetachPersists(t *testing.T) {
	for _, action := range []string{"选项目", "退出项目"} {
		t.Run(action, func(t *testing.T) {
			s := newSandbox(t)
			other := addShare(t, s, "second")
			link := projectTeam(s.dir)
			link.profile = s.home + "/profile"
			link.scratch = link.profile + "/chat-scratch/" + strings.Repeat("c", 32)
			if err := os.MkdirAll(link.scratch, 0700); err != nil {
				t.Fatal(err)
			}
			choose := func(_ context.Context, d projectDialog) int { return slices.Index(d.Paths, other) }
			r := openPickerWithTeam(t, s, s.dir, choose, native, link, projectGuest)
			r.send(t, initFixture)
			r.send(t, projectInput(action))
			r.finish(t)
			args := slices.Clone(native)
			args[slices.Index(args, "--session-id="+progressSID)] = "--resume=" + progressSID
			r = openPickerWithTeam(t, s, s.dir, choose, args, link, projectGuest)
			r.send(t, initFixture)
			receipt := r.send(t, projectInput("当前项目")).text("result")
			r.finish(t)
			if strings.Contains(receipt, s.dir) != (action == "选项目") || strings.Contains(receipt, other) || strings.Contains(receipt, "纯聊天") != (action == "退出项目") {
				t.Errorf("wrong workspace on reconnect %s", receipt)
			}
		})
	}
}

func TestStopDuringFirstConfirmationNeverReleasesTask(t *testing.T) {
	s := newSandbox(t)
	dir := firstUseFixture(t, s, true)
	who := projectTeam(dir)
	started := make(chan struct{})
	done := make(chan struct{})
	who.confirm = func(ctx context.Context, a approval) decision {
		close(started)
		<-ctx.Done()
		close(done)
		return permitOnce
	}
	r := openPickerWithTeam(t, s, dir, nil, native, who, projectGuest)
	r.send(t, initFixture)
	allowFakeOpen(t, s)
	if _, err := r.in.Write([]byte(projectInput("never deliver"))); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(4 * time.Second):
		t.Fatal("no share offer")
	}
	reply := r.send(t, "{\"type\":\"control_request\",\"request_id\":\"stop\",\"request\":{\"subtype\":\"interrupt\"}}")
	var ack fields
	if json.Unmarshal(reply["response"], &ack) != nil || ack.text("request_id") != "stop" {
		t.Error("missing interrupt acknowledgement")
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("pending decision not cancelled")
	}
	r.finish(t)
	_, users, _ := deliveries(t, s)
	if _, err := os.Stat(s.home + "/grants"); !os.IsNotExist(err) || len(users) > 0 {
		t.Fatal("shared or sent after stop")
	}
}
