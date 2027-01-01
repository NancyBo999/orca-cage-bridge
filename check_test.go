package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

const checkFixture = `
    printf '%s\n' "$@" >"$HOME/check-opts"
    while IFS= read -r line;do
      printf '%s\n' "$line" >>"$HOME/check-lines"
      case "$line" in
        *'"subtype":"initialize"'*) response='{"account":{"email":"PRIVATE"},"claude_code_version":"2.1.358","models":[{"value":"sonnet"}]}';;
        *'"subtype":"mcp_status"'*) response='{"mcpServers":[{"name":"orca_team","status":"connected","tools":[{"name":"consult"},{"name":"report"}]}]}';;
        *'"subtype":"list_models"'*) response='{"models":[{"value":"sonnet"}]}';;
        *) exit 51;;
      esac
      id=$(printf '%s' "$line"|sed -E 's/.*"request_id":"([^"]+)".*/\1/')
      printf '{"type":"control_response","response":{"request_id":"%s","subtype":"success","response":%s}}\n' "$id" "$response"
    done;;`

func TestStandaloneCheckNeverSendsPrompt(t *testing.T) {
	// The check uses raw stream-json and thus needs no Node or Orca SDK install.
	for _, ok := range []bool{true, false} {
		s := newSandbox(t)
		script := checkFixture
		if !ok {
			script = strings.ReplaceAll(script, "consult", "unrecognized")
		}
		writeFile(t, s.bin, strings.Replace(fakeCage, "    cat;;", script, 1))
		code, out, diag := s.run(context.Background(), s.home, []string{"--check"}, prompt)
		lines, _ := os.ReadFile(s.home + "/check-lines")
		opts, _ := os.ReadFile(s.home + "/check-opts")
		if (code == 0) != ok || strings.Contains(out+diag, "PRIVATE") || len(lines) == 0 || strings.Contains(string(lines), "only the guest") || !strings.Contains(string(opts), "--restricted") || !strings.Contains(string(opts), "--no-session-persistence") {
			t.Fatalf("incorrect check %d %q %s", code, out, diag)
		}
		if ok && (!strings.Contains(out, "纯聊天") || !strings.Contains(out, "选择项目") || !strings.Contains(out, "2.1.358") || !strings.Contains(out, "已注册") || strings.Contains(out, "已派发")) {
			t.Fatalf("missing status %s", out)
		}
	}
}

func TestSupportReportUsesOnlyPublicFields(t *testing.T) {
	for _, shared := range []bool{true, false} {
		s := newSandbox(t)
		guest := strings.Replace(checkFixture, "2.1.358", "2.1.358+PRIVATE", 1)
		script := strings.Replace(fakeCage, "    cat;;", guest, 1)
		script = strings.Replace(script, "  agent)", "  version) echo '0.2.9-PRIVATE';;\n  agent)", 1)
		writeFile(t, s.bin, script)
		writeFile(t, s.home+"/orca", "#!/bin/sh\necho '1.4.329'\necho 'PRIVATE' >&2\n")
		var out, diag bytes.Buffer
		b := bridge{home: s.home, dir: s.dir, orcaPath: s.home + "/orca", in: strings.NewReader(prompt),
			out: &out, diagnostic: &diag, timeout: time.Second, poll: time.Second}
		mode := "shared"
		if !shared {
			b.dir, mode = s.home, "chat-only"
		}
		code := b.run(context.Background(), []string{"--support"})
		var report map[string]any
		if err := json.Unmarshal(out.Bytes(), &report); err != nil || code != 0 || diag.Len() != 0 {
			t.Fatalf("unexpected report %d %q %q", code, out.String(), diag.String())
		}
		expected := map[string]any{"schema": float64(1), "bridge": version, "arch": runtime.GOARCH, "mode": mode,
			"cage": "0.2.9", "orca": "1.4.329", "claude_code": "2.1.358", "models": float64(1), "status": "ok", "exit_code": float64(0)}
		if len(report) != len(expected) {
			t.Fatalf("extra data in report: %q", out.String())
		}
		for k, v := range expected {
			if report[k] != v {
				t.Fatalf("unexpected %s: %v", k, report[k])
			}
		}
		frames, err := os.ReadFile(s.home + "/check-lines")
		if err != nil || strings.Contains(string(frames), "only the guest") || strings.Contains(out.String(), "PRIVATE") {
			t.Error("support must only scan control frames")
		}
	}
}

func TestSupportFailuresAreRedacted(t *testing.T) {
	for _, tc := range []struct {
		fixture, status string
		exit            int
	}{
		{"missing", "setup", 78}, {"locked", "network-or-vm", 69}, {"fail", "cage-unavailable", 69},
		{"mismatch", "mount", 77}, {"invalid", "cage-status", 69}, {"account", "account", 77}, {"error", "protocol", 69},
	} {
		t.Run(tc.fixture, func(t *testing.T) {
			s := newSandbox(t)
			switch tc.fixture {
			case "missing":
				if err := os.Remove(s.bin); err != nil {
					t.Fatal(err)
				}
			case "invalid":
				writeFile(t, s.home+"/ready", "PRIVATE")
			case "account":
				writeFile(t, s.home+"/roster", strings.ReplaceAll(strings.ReplaceAll(roster, "/c/config.json", s.home+"/.claude-cage/config.json"), "ready", "PRIVATE"))
			default:
				writeFile(t, s.home+"/"+tc.fixture, "PRIVATE")
			}
			code, out, diag := s.run(context.Background(), s.dir, []string{"--support"}, prompt)
			var r map[string]any
			if code != tc.exit || diag != "" || json.Unmarshal([]byte(out), &r) != nil || r["status"] != tc.status ||
				r["exit_code"] != float64(code) || strings.ContainsAny(out, "/@") || strings.Contains(out, "PRIVATE") {
				t.Fatalf("unexpected error report %d %q %q", code, out, diag)
			}
		})
	}
}

func TestSupportIsStandalone(t *testing.T) {
	for _, args := range [][]string{{"--support", "--projects"}, {"--support=true"}, append([]string{"--support"}, native...)} {
		if _, err := parseLaunch(args); err == nil {
			t.Fatal("support was mixed with another launch mode")
		}
	}
}
