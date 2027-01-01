package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Orca can ask to resume the native ID after a bridge-only first message.
// Claude has no persisted turn for that ID until it sees a genuine user turn.
func TestResumeAfterLocalOnlyCommandAndAfterRealTurn(t *testing.T) {
	s := newSandbox(t)
	profile := filepath.Join(s.home, "profile")
	scratchDir := filepath.Join(profile, "chat-scratch", strings.Repeat("a", 32))
	if err := os.MkdirAll(scratchDir, 0700); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"ORCA_AGENT_SESSION_ID": selfID, "ORCA_USER_DATA_PATH": profile, "ORCA_STRUCTURED_SESSION": "1", "ORCA_AGENT_SESSION_SPAWN_TOKEN": "mock-only", "ORCA_CLI_COMMAND": orcaCLI, "ORCA_CHAT_SCRATCH_DIR": scratchDir}
	a := slices.Clone(native)
	a[slices.Index(a, "--add-dir=/tmp/orca/chat-scratch/0123456789abcdef0123456789abcdef")] = "--add-dir=" + scratchDir
	writeFile(t, s.bin, strings.Replace(fakeCage, "    cat;;", `    printf '%s\n' "$@" > "$HOME/options"; cat;;`, 1))
	run := func(name string, text string) []string {
		t.Helper()
		link := localTeam(s.home, s.home, func(k string) string { return env[k] })
		if link == nil {
			t.Fatal("missing native chat")
		}
		var out, diag bytes.Buffer
		b := bridge{home: s.home, dir: s.home, in: strings.NewReader(projectInput(text)), out: &out, diagnostic: &diag, timeout: time.Second, poll: time.Second, team: link}
		if code := b.run(context.Background(), a); code != 0 {
			t.Fatalf("%s: code=%d %s", name, code, diag.String())
		}
		raw, err := os.ReadFile(s.home + "/options")
		if err != nil {
			t.Fatal(err)
		}
		return strings.Split(string(raw), "\n")
	}
	run("local status", "当前项目")
	a[slices.Index(a, "--session-id="+progressSID)] = "--resume=" + progressSID
	env["ORCA_AGENT_SESSION_ID"] = childID
	if args := run("other session", "private marker test"); argValue(args, "--resume") != progressSID {
		t.Error("marker crossed chat boundary")
	}
	env["ORCA_AGENT_SESSION_ID"] = selfID
	if args := run("reconnect", "first real turn"); argValue(args, "--session-id") != progressSID || slices.Contains(args, "--resume") {
		t.Error("attempted to resume a non-existent transcript")
	}
	if args := run("resume", "another turn"); argValue(args, "--resume") != progressSID || slices.Contains(args, "--session-id") {
		t.Error("real transcript not resumed")
	}
	entries, _ := os.ReadDir(scratchDir)
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || info.Size() != 0 || strings.Contains(e.Name(), progressSID) {
			t.Error("stored conversation data or session id")
		}
	}
}

func TestReconnectingAfterMovingProjectsOnlyRestoresChat(t *testing.T) {
	s := newSandbox(t)
	profile := filepath.Join(s.home, "profile")
	dir := filepath.Join(profile, "chat-scratch", strings.Repeat("b", 32))
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"ORCA_AGENT_SESSION_ID": selfID, "ORCA_USER_DATA_PATH": profile, "ORCA_STRUCTURED_SESSION": "1", "ORCA_AGENT_SESSION_SPAWN_TOKEN": "mock-only", "ORCA_CLI_COMMAND": orcaCLI, "ORCA_CHAT_SCRATCH_DIR": dir}
	link := localTeam(s.home, s.dir, func(k string) string { return env[k] })
	if link == nil {
		t.Fatal("native chat")
	}
	a := slices.Clone(native)
	a[slices.Index(a, "--session-id="+progressSID)] = "--resume=" + progressSID
	b := bridge{home: s.home, dir: s.dir, team: link, timeout: time.Second, poll: time.Second}
	status, err := b.status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	marks := link.chatMarkers(status, progressSID)
	if !marks.detached.set() {
		t.Fatal("did not persist safe mode")
	}
	var out, diag bytes.Buffer
	b.in, b.out, b.diagnostic = strings.NewReader(projectInput("当前项目")), &out, &diag
	if code := b.run(context.Background(), a); code != 0 || !strings.Contains(out.String(), "纯聊天") || strings.Contains(out.String(), s.dir) {
		t.Fatalf("old workspace became active again: code %d %s", code, diag.String())
	}
	for _, bad := range []string{"/", dir + "/..", filepath.Join(s.dir, "chat-scratch", strings.Repeat("a", 32)), filepath.Join(profile, "chat-scratch", "untrusted")} {
		env["ORCA_CHAT_SCRATCH_DIR"] = bad
		link = localTeam(s.home, s.dir, func(k string) string { return env[k] })
		if link.chatMarkers(status, progressSID).local != "" {
			t.Fatal("unsafe scratch accepted")
		}
	}
}
