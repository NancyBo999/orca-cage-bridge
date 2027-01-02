package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestLocalNotesCommandChecksTheOriginalOrcaChat(t *testing.T) {
	for _, scenario := range []string{"codex", "antigravity", "wrong-workspace", "outside-orca", "remote", "other-agent", "no-file"} {
		t.Run(scenario, func(t *testing.T) {
			s := newSandbox(t)
			link := projectTeam(s.dir)
			call := link.call
			link.call = func(ctx context.Context, in string, args ...string) (json.RawMessage, error) {
				if args[0] == "agent" && args[1] == "show" {
					host, agent := "local", "codex"
					switch scenario {
					case "antigravity":
						agent = "antigravity"
					case "remote":
						host = "remote"
					case "other-agent":
						agent = "unknown"
					}
					return json.Marshal(map[string]any{"places": []any{map[string]string{"agent": agent, "kind": "chat", "hostId": host, "worktreeId": "source", "orcaSessionId": selfID}}})
				}
				return call(ctx, in, args...)
			}
			if scenario == "outside-orca" {
				link = nil
			}
			if scenario == "wrong-workspace" {
				link.dir = s.home
			}
			if scenario != "no-file" {
				writeFile(t, s.dir+"/ORCA_MEMORY.local", "# Orca 项目记忆\nLOCAL_NOTE\n")
			}
			if err := os.Remove(s.bin); err != nil {
				t.Fatal(err)
			}
			var out, diag bytes.Buffer
			b := bridge{home: s.home, dir: s.dir, team: link, out: &out, diagnostic: &diag}
			code := b.run(context.Background(), []string{"--project-memory"})
			want := scenario == "codex" || scenario == "antigravity"
			if code != 0 || diag.Len() != 0 || strings.Contains(out.String(), "LOCAL_NOTE") != want || (!want && out.Len() != 0) {
				t.Errorf("memory scope %d %q %q", code, out.String(), diag.String())
			}
		})
	}
	if _, err := parseLaunch([]string{"--project-memory", "/another"}); err == nil {
		t.Fatal("accepted another path")
	}
}
