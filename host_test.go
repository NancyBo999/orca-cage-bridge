package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// macOS JXA can return NSInteger as a string. Exercise the real decision
// expression against synthetic values without showing a dialog or invoking Orca.
func TestAppKitSingleUseDecision(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS JavaScript for Automation")
	}
	start := strings.LastIndex(confirmScript, "  const code=")
	if start < 0 {
		t.Fatal("missing approval expression")
	}
	script := `function decide(alert,params) {
` + confirmScript[start:] + `
function run() {
  return [1001,"1001",1000,"1000",0,-1,null,undefined,"1001 ","01001",true,"",1002].map(v=>decide({runModal:v},{Incoming:false})).concat(
    [1000,1001,1002,"1002"].map(v=>decide({runModal:v},{Incoming:true}))).join(" ")
}`
	cmd := exec.Command("/usr/bin/osascript", "-l", "JavaScript", "-e", script)
	cmd.Env = []string{"PATH=/usr/bin:/bin:/usr/sbin:/sbin", "LANG=en_US.UTF-8"}
	got, err := cmd.Output()
	want := "send-once send-once" + strings.Repeat(" cancel", 12) + " send-once reject-and-report reject-and-report\n"
	if err != nil || string(got) != want {
		t.Errorf("AppKit decision %q %v", got, err)
	}
}

func TestOrcaIdentityRemainsOnMac(t *testing.T) {
	s := newSandbox(t)
	vals := map[string]string{"ORCA_CLI_COMMAND": orcaCLI, "ORCA_AGENT_SESSION_ID": selfID, "ORCA_STRUCTURED_SESSION": "1", "ORCA_AGENT_SESSION_SPAWN_TOKEN": "HOST_ONLY", "ORCA_USER_DATA_PATH": s.home, "ANTHROPIC_API_KEY": "SECRET", "ORCA_MCP_TOKEN": "SECRET", "ORCA_ENVIRONMENT": "", "ORCA_PAIRING_CODE": "", "ORCA_REMOTE_PAIRING": ""}
	lookup := func(k string) string { return vals[k] }
	a := localTeam(s.home, s.dir, lookup)
	if a == nil || a.id != selfID || a.dir != s.dir || a.confirm == nil {
		t.Fatal("Orca chat not recognized")
	}
	for name, v := range map[string]string{"ORCA_CLI_COMMAND": "/tmp/orca", "ORCA_AGENT_SESSION_ID": "bad", "ORCA_STRUCTURED_SESSION": "", "ORCA_AGENT_SESSION_SPAWN_TOKEN": "", "ORCA_USER_DATA_PATH": "relative", "ORCA_PAIRING_CODE": "token", "ORCA_ENVIRONMENT": "remote", "ORCA_REMOTE_PAIRING": "true", "ORCA_BOT_TOOLS_TOKEN": "bot"} {
		old := vals[name]
		vals[name] = v
		if localTeam(s.home, s.dir, lookup) != nil {
			t.Fatalf("unexpected %s", name)
		}
		vals[name] = old
	}
	// Stub only the local executable for the host adapter. It must receive
	// the session identity but no user credentials or unrelated Orca secrets.
	fake := filepath.Join(s.home, "cli")
	writeFile(t, fake, `#!/bin/sh
[ "$ORCA_AGENT_SESSION_SPAWN_TOKEN" = HOST_ONLY ] || exit 9
[ "$4" = "--environment" ] && [ "$5" = local ] && [ "$6" = --json ] || exit 10
env | grep SECRET >/dev/null && exit 11
printf '%s\n' '{"ok":true,"result":{"mock":true}}'
`)
	call := hostCall(s.home, s.dir, fake, lookup)
	t.Setenv("ANTHROPIC_API_KEY", "SECRET")
	raw, err := call(context.Background(), "", "agent", "show", "fixture")
	if err != nil || !json.Valid(raw) || !strings.Contains(string(raw), "mock") {
		t.Fatal("wrong host environment", err)
	}
	writeFile(t, fake, "#!/bin/sh\necho PRIVATE >&2; echo '{}'; exit 0\n")
	if _, err = call(context.Background(), "", "bad"); err == nil || strings.Contains(err.Error(), "PRIVATE") {
		t.Fatal("invalid CLI output")
	}
	if _, err = os.Stat(fake); err != nil {
		t.Fatal(err)
	}
}

// Build the actual NSAlert with synthetic data. Remove activation and
// replace the modal presentation before running any test script.
func TestAppKitFirstUseChoices(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS JavaScript for Automation")
	}
	for _, c := range []struct {
		button   string
		withTask bool
		want     string
	}{
		{"1000", true, "cancel"},
		{"1001", true, "share-folder"},
		{"1002", true, "chat-only"},
		{"1002", false, "cancel"},
		{"1001", false, "share-folder"},
	} {
		script := strings.ReplaceAll(confirmScript, "app.activateIgnoringOtherApps(true)", "")
		script = strings.ReplaceAll(script, "alert.runModal", c.button)
		if strings.Contains(script, "runModal") || strings.Contains(script, "activateIgnoringOtherApps") {
			t.Fatal("unexpected dialog code")
		}
		data, _ := json.Marshal(approval{Directory: "/example/项目 demo-tree", Target: "synthetic", Share: true, Restricted: true, WithTask: c.withTask})
		cmd := exec.Command("/usr/bin/osascript", "-l", "JavaScript", "-e", script)
		cmd.Env = []string{"PATH=/usr/bin:/bin:/usr/sbin:/sbin", "LANG=en_US.UTF-8"}
		cmd.Stdin = strings.NewReader(string(data))
		out, err := cmd.Output()
		if err != nil || string(out) != c.want+"\n" {
			t.Fatalf("AppKit share decision %q %v", out, err)
		}
	}
}
