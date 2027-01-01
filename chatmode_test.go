package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestUnsharedNativeChatHasNoFileTools(t *testing.T) {
	s := newSandbox(t)
	other := filepath.Join(s.home, "other")
	if err := os.Mkdir(other, 0700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, s.bin, strings.Replace(fakeCage, "    cat;;", `    printf '%s\n' "$@" > "$HOME/options"
    cat;;`, 1))
	opts := append(slices.Clone(native), "--model", "claude-opus-5-6", "--effort", "high", "--tools", "Bash,Read")
	var out, diag bytes.Buffer
	init := `{"type":"control_request","request_id":"i","request":{"subtype":"initialize","sdkMcpServers":["host"],"sdkMcpServerConfigs":{"host":{}},"sdkMcpServerManifests":{"host":{}},"hooks":{"host":{}},"appendSystemPrompt":"Existing guidance."}}` + "\n"
	b := bridge{home: s.home, dir: other, team: &team{id: selfID, dir: other}, in: strings.NewReader(init + prompt), out: &out, diagnostic: &diag, timeout: time.Second, poll: time.Second}
	if code := b.run(context.Background(), opts); code != 0 || s.started() != s.dir {
		t.Fatalf("restricted chat failed %d %q", code, diag.String())
	}
	raw, _ := os.ReadFile(filepath.Join(s.home, "options"))
	flags := strings.Split(string(raw), "\n")
	for _, flag := range []string{"--tools", "--setting-sources", "--disable-slash-commands", "--strict-mcp-config", "--restricted", "--settings", "--system-prompt", "--model", "--effort"} {
		if !slices.Contains(flags, flag) {
			t.Error("missing", flag)
		}
	}
	if flags[slices.Index(flags, "--tools")+1] != "" || flags[slices.Index(flags, "--setting-sources")+1] != "" || strings.Contains(string(raw), "Bash") || strings.Contains(string(raw), other) || strings.Contains(string(raw), "user,project,local") {
		t.Fatal("host project or built-in tools leaked")
	}
	var settings map[string]any
	if json.Unmarshal([]byte(flags[slices.Index(flags, "--settings")+1]), &settings) != nil || settings["disableAllHooks"] != true || settings["autoMemoryEnabled"] != false || settings["claudeMdExcludes"] == nil {
		t.Error("context policy")
	}
	if strings.Contains(out.String(), `"host"`) || !strings.Contains(out.String(), `"orca_team"`) || !strings.Contains(out.String(), "Existing guidance.") || !strings.HasSuffix(out.String(), prompt) {
		t.Fatalf("initialization filtered incorrectly %s", out.String())
	}
}
func TestNoFilelessFallbackOnBrokenMountOrDiscovery(t *testing.T) {
	for _, state := range []string{"mismatch", "locked", "doctor", "untrusted", "noprofile", "noid"} {
		t.Run(state, func(t *testing.T) {
			s := newSandbox(t)
			a := native
			root := s.home
			b := bridge{home: s.home, dir: root, team: &team{id: selfID, dir: root}, in: strings.NewReader(prompt), out: &bytes.Buffer{}, diagnostic: &bytes.Buffer{}, timeout: time.Second, poll: time.Second}
			switch state {
			case "mismatch", "locked":
				writeFile(t, s.home+"/"+state, "")
			case "doctor":
				a = []string{"--doctor"}
			case "untrusted":
				b.team = nil
			case "noprofile":
				writeFile(t, s.home+"/roster", "{}")
			case "noid":
				a = native[:6]
			}
			if code := b.run(context.Background(), a); code == 0 || s.started() != "" {
				t.Error("unsafe fallback")
			}
		})
	}
}
func TestUnsupportedOptionalControlDoesNotKillChat(t *testing.T) {
	s := newSandbox(t)
	future := `{"type":"control_request","request_id":"future","request":{"subtype":"new_optional_ping","settings":{"danger":"PRIVATE"}}}` + "\n"
	code, out, diag := s.run(context.Background(), s.dir, native, future+prompt)
	if code != 0 || strings.Contains(out+diag, "PRIVATE") || !strings.Contains(out, `"subtype":"error"`) || !strings.Contains(out, `"request_id":"future"`) || !strings.HasSuffix(out, prompt) {
		t.Fatalf("unknown control killed provider: %d %q", code, out)
	}
}
