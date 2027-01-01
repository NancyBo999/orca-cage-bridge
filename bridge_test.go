package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Only the local Cage executable is a fixture. Start real processes with real
// pipes, the user's normal command shapes, cancellation and exit codes.
const fakeCage = `#!/bin/sh
set -eu
test "$PATH" = '/usr/bin:/bin:/usr/sbin:/sbin' || exit 40
if /usr/bin/env | /usr/bin/grep -qE '^(ORCA_|CLAUDE_|ANTHROPIC_|HTTP_PROXY|HTTPS_PROXY|SSH_|AWS_|NODE_|DYLD_)'; then exit 41; fi
case "$1" in
  agent)
    test "$2" = call && test "$4" = --scope && test "$5" = local && test "$6" = --config && test "$7" = "$HOME/.claude-cage/config.json" || exit 45
    if test -f "$HOME/slow"; then exec /bin/sleep 15; fi
    if test -f "$HOME/fail"; then echo 'PRIVATE' >&2; exit 24; fi
    if test "$3" = status; then
        if test -f "$HOME/locked"; then cat "$HOME/denied"; else cat "$HOME/ready"; fi
    elif test "$3" = claude-accounts.get; then cat "$HOME/roster"; else exit 46; fi;;
  run)
    test "$2" = --here && test "$3" = pwd || exit 48
    if test -f "$HOME/revoke"; then touch "$HOME/locked"; fi
    if test -f "$HOME/mismatch"; then echo /another; else pwd -P; fi;;
  claude)
    printf '%s\n' "$PWD" > "$HOME/started"
    if test "$2" = --version; then echo '2.1.358 (Claude Code)'; exit 0; fi
    if test -f "$HOME/revoke-during"; then touch "$HOME/locked"; exec /bin/sleep 15; fi
    if test -f "$HOME/hold"; then exec /bin/sleep 15; fi
    if test -f "$HOME/error"; then echo "PRIVATE" >&2; exit 23; fi
    cat;;
  *) exit 49;;
esac
`

type sandbox struct{ home, dir, bin string }

func writeFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0700); err != nil {
		t.Fatal(err)
	}
}
func newSandbox(t *testing.T) sandbox {
	home, _ := filepath.EvalSymlinks(t.TempDir())
	s := sandbox{home, filepath.Join(home, "project with spaces"), filepath.Join(home, "Applications/Cage.app/Contents/Resources/cage")}
	if err := os.Mkdir(s.dir, 0700); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(home, ".claude-cage/config.json")
	writeFile(t, cfg, "{}")
	ready := strings.NewReplacer("/c/config.json", cfg, "/work", s.dir).Replace(good)
	writeFile(t, home+"/ready", ready)
	writeFile(t, home+"/denied", strings.Replace(ready, `"network_paused":false`, `"network_paused":true`, 1))
	writeFile(t, home+"/roster", strings.ReplaceAll(roster, "/c/config.json", cfg))
	writeFile(t, s.bin, fakeCage)
	return s
}
func (s sandbox) run(ctx context.Context, dir string, args []string, input string) (int, string, string) {
	var out, diagnostic bytes.Buffer
	b := bridge{home: s.home, dir: dir, in: strings.NewReader(input), out: &out, diagnostic: &diagnostic, timeout: time.Second, poll: 40 * time.Millisecond}
	code := b.run(ctx, args)
	return code, out.String(), diagnostic.String()
}
func (s sandbox) started() string {
	p, _ := os.ReadFile(s.home + "/started")
	return strings.TrimSpace(string(p))
}

const prompt = `{"type":"user","message":{"role":"user","content":"only the guest may see this"}}` + "\n"

func TestRealPipesAndNoHostCredentials(t *testing.T) {
	s := newSandbox(t)
	for _, name := range []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CONFIG_DIR", "CLAUDE_CODE_OAUTH_TOKEN", "ORCA_PAIRING_CODE", "HTTP_PROXY", "AWS_SECRET_ACCESS_KEY", "SSH_AUTH_SOCK", "NODE_OPTIONS"} {
		t.Setenv(name, "PRIVATE")
	}
	writeFile(t, s.home+"/fake/claude", "#!/bin/sh\ntouch '"+s.home+"/unexpected'\nexit 1\n")
	t.Setenv("PATH", s.home+"/fake:"+os.Getenv("PATH"))
	t.Setenv("HOME", s.home+"/fake")
	code, out, diag := s.run(context.Background(), s.dir, native, prompt)
	if code != 0 || out != prompt || diag != "" || s.started() != s.dir {
		t.Errorf("transport: code=%v out=%q err=%q", code, out, diag)
	}
	if err := os.Remove(s.bin); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := s.run(context.Background(), s.dir, native, prompt); code == 0 {
		t.Error("missing Cage succeeded")
	}
	if _, err := os.Stat(s.home + "/unexpected"); !os.IsNotExist(err) {
		t.Error("ran a host claude")
	}
}

func TestRefuseBeforeGuestLaunch(t *testing.T) {
	for _, mode := range []string{"fail", "locked", "mismatch", "revoke", "outside", "noaccount", "wrongconfig", "missingconfig", "invalidargs"} {
		t.Run(mode, func(t *testing.T) {
			s := newSandbox(t)
			args, dir := native, s.dir
			switch mode {
			case "outside":
				dir = s.home
			case "noaccount":
				writeFile(t, s.home+"/roster", `{"status":"failed","error":"PRIVATE"}`)
			case "wrongconfig":
				writeFile(t, s.home+"/ready", good)
			case "missingconfig":
				if err := os.Remove(s.home + "/.claude-cage/config.json"); err != nil {
					t.Fatal(err)
				}
			case "invalidargs":
				args = []string{"auth", "login"}
			default:
				writeFile(t, s.home+"/"+mode, "")
			}
			code, out, diag := s.run(context.Background(), dir, args, prompt)
			if code == 0 || s.started() != "" || out != "" || diag == "" || strings.Contains(diag, "PRIVATE") || strings.Contains(diag, "guest may see") {
				t.Error("expected safe refusal", code, out, diag)
			}
		})
	}
}
func TestInfoDoctorAndCatalog(t *testing.T) {
	s := newSandbox(t)
	for _, tc := range []struct {
		args          []string
		dir, in, want string
	}{
		{[]string{"--doctor"}, s.dir, "", "Cage"},
		{[]string{"--version"}, s.home, "", "2.1.358"},
		{discovery, s.home, `{"type":"control_request","request_id":"orca-model-discovery","request":{"subtype":"list_models"}}` + "\n", "list_models"},
	} {
		code, out, diag := s.run(context.Background(), tc.dir, tc.args, tc.in)
		if code != 0 || !strings.Contains(out, tc.want) || diag != "" {
			t.Errorf("%v: code %d, %q %q", tc.args, code, out, diag)
		}
		if tc.want == "2.1.358" && s.started() != s.dir {
			t.Error("version probe must not depend on Cage skipping auto-sharing the home directory")
		}
	}
	if s.started() != s.dir {
		t.Error("model probe ran somewhere else", s.started())
	}
	code, out, _ := s.run(context.Background(), s.home, discovery, prompt)
	if code == 0 || strings.Contains(out, "user") {
		t.Error("probe permitted prompt")
	}
}
func TestFailuresKeepExitStatusButNoSensitiveStderr(t *testing.T) {
	s := newSandbox(t)
	writeFile(t, s.home+"/error", "")
	code, out, diag := s.run(context.Background(), s.dir, native, prompt)
	if code != 23 || out != "" || diag == "" || strings.Contains(diag, "PRIVATE") {
		t.Error(code, out, diag)
	}
}
func TestCancelTimeoutAndRuntimeLock(t *testing.T) {
	for _, mode := range []string{"hold", "slow", "revoke-during"} {
		t.Run(mode, func(t *testing.T) {
			s := newSandbox(t)
			writeFile(t, s.home+"/"+mode, "")
			start := time.Now()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if mode == "hold" {
				go func() {
					for ctx.Err() == nil && s.started() == "" {
						time.Sleep(10 * time.Millisecond)
					}
					cancel()
				}()
			}
			code, _, diag := s.run(ctx, s.dir, native, prompt)
			if code == 0 || time.Since(start) > 2*time.Second {
				t.Errorf("child was not stopped promptly: %d %q", code, diag)
			}
			if (mode == "slow") != (s.started() == "") {
				t.Error("wrong launch behavior", mode)
			}
			if mode == "revoke-during" && !strings.Contains(diag, "Cage") {
				t.Error("missing status")
			}
		})
	}
}
