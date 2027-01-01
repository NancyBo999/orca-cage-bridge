package main

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestStandaloneCheckNeverSendsPrompt(t *testing.T) {
	// The check uses raw stream-json and thus needs no Node or Orca SDK install.
	for _, ok := range []bool{true, false} {
		s := newSandbox(t)
		script := `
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
