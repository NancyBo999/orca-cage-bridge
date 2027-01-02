package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const panelID = "identity:wt2:local:11111111-1111-4111-8111-111111111111"

func fakePanelWorkspace(t *testing.T, s sandbox, dir string) {
	t.Helper()
	w := map[string]any{"id": "actual", "path": dir, "hostId": "local",
		"address":  map[string]string{"environment": "local", "worktree": panelID},
		"identity": map[string]string{"key": strings.TrimPrefix(panelID, "identity:"), "executionHostId": "local", "instanceId": strings.TrimPrefix(panelID, "identity:wt2:local:")}}
	body, _ := json.Marshal(map[string]any{"ok": true, "result": map[string]any{"worktree": w}})
	writeFile(t, s.home+"/row", string(body))
	writeFile(t, s.home+"/orca", "#!/bin/sh\n"+
		"test \"$*\" = 'worktree show --worktree "+panelID+" --environment local --json' || exit 42\ncat \"$HOME/row\"\n")
}

func panelRun(t *testing.T, s sandbox, dir, action, input string) map[string]string {
	t.Helper()
	var out, diag bytes.Buffer
	b := bridge{home: s.home, dir: dir, orcaPath: s.home + "/orca", in: strings.NewReader(input), out: &out, diagnostic: &diag, timeout: 2 * time.Second}
	code := b.run(context.Background(), []string{action})
	var response map[string]string
	if code != 0 || json.Unmarshal(out.Bytes(), &response) != nil || diag.Len() > 0 || s.started() != "" {
		t.Fatalf("panel call failed or started Claude: %d %q %q", code, out.String(), diag.String())
	}
	return response
}

func TestPanelOnlySharesReviewedFolderOnce(t *testing.T) {
	for _, linked := range []bool{true, false} {
		s := newSandbox(t)
		dir := firstUseFixture(t, s, linked)
		allowFakeOpen(t, s)
		fakePanelWorkspace(t, s, dir)
		preview := panelRun(t, s, dir, "--panel-status", "")
		if preview["state"] != "ready" || (preview["mode"] == "files") != linked || preview["path"] != dir || len(preview["stamp"]) != 64 {
			t.Fatal("bad preview", preview)
		}
		if _, err := os.Stat(s.home + "/grants"); !os.IsNotExist(err) {
			t.Fatal("refresh shared a directory")
		}
		input := `{"workspaceId":"` + panelID + `","stamp":"` + preview["stamp"] + `"}`
		for n := 0; n < 2; n++ {
			after := panelRun(t, s, dir, "--panel-share", input)
			if after["state"] != "shared" || after["path"] != dir || after["stamp"] != preview["stamp"] {
				t.Fatal("unconfirmed share", after)
			}
		}
		body, _ := os.ReadFile(s.home + "/grants")
		var grant fields
		if json.Unmarshal(body, &grant) != nil || len(grant) != 3 || grant.text("workspace") != dir || string(grant["activate"]) != "false" || string(grant["add"]) != "true" {
			t.Fatalf("expected one non-activating grant for exactly the displayed root, got %s", body)
		}
	}
}

func TestPanelRejectsChangedAndUnverifiedTargets(t *testing.T) {
	for _, caseName := range []string{"moved", "replaced", "git", "stamp", "extra", "no-click", "other", "lost", "mount"} {
		t.Run(caseName, func(t *testing.T) {
			s := newSandbox(t)
			dir := firstUseFixture(t, s, true)
			allowFakeOpen(t, s)
			fakePanelWorkspace(t, s, dir)
			preview := panelRun(t, s, dir, "--panel-status", "")
			input := `{"workspaceId":"` + panelID + `","stamp":"` + preview["stamp"] + `"}`
			switch caseName {
			case "moved":
				fakePanelWorkspace(t, s, s.dir)
			case "replaced":
				if err := os.Rename(dir, dir+"-old"); err != nil {
					t.Fatal(err)
				}
				linkedFixture(t, s, dir)
			case "git":
				if err := os.Remove(dir + "/.git"); err != nil {
					t.Fatal(err)
				}
			case "stamp":
				input = strings.Replace(input, preview["stamp"], strings.Repeat("0", 64), 1)
			case "extra":
				input = strings.TrimSuffix(input, "}") + `,"path":"/tmp/PRIVATE"}`
			case "no-click":
				input = ""
			case "other":
				input = strings.Replace(input, panelID, "identity:wt2:ssh:other", 1)
			case "lost":
				writeFile(t, s.home+"/openfailed", "")
			case "mount":
				writeFile(t, s.home+"/mismatch", "")
			}
			after := panelRun(t, s, dir, "--panel-share", input)
			grants, _ := os.ReadFile(s.home + "/grants")
			if caseName == "lost" || caseName == "mount" {
				if after["state"] != "unknown" || bytes.Count(grants, []byte("\n")) != 1 {
					t.Fatal("uncertain result", after, string(grants))
				}
			} else if after["state"] != "stale" || len(grants) > 0 {
				t.Fatal("unsafe share", after, string(grants))
			}
		})
	}
}

func TestPanelNeverOffersPrivateOrBroadRoots(t *testing.T) {
	s := newSandbox(t)
	for _, dir := range []string{s.home, s.home + "/Documents", s.home + "/orca/workspaces/Home", s.home + "/.ssh", s.home + "/Library/Secrets", s.home + "/project/.git", s.home + "/bad\npath", s.home + "/\u202efake"} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		got := panelRun(t, s, dir, "--panel-status", "")
		if got["state"] != "blocked" || got["stamp"] != "" || got["path"] != "" {
			t.Fatal("unexpected prompt for", filepath.Base(dir), got)
		}
	}
}
