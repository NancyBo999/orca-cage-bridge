package main

import (
	"slices"
	"strings"
	"testing"
)

var native = []string{"--output-format", "stream-json", "--verbose", "--input-format", "stream-json",
	"--permission-prompt-tool=stdio", "--setting-sources=user,project,local", "--include-partial-messages",
	"--add-dir=/tmp/orca/chat-scratch/0123456789abcdef0123456789abcdef", "--plugin-dir=/app/native-chat-visuals",
	"--session-id=00000000-0000-4000-8000-000000000001", "--thinking-display", "summarized",
	"--replay-user-messages", "--dangerously-skip-permissions", "--settings", `{"fastMode":false,"precomputeCompactionEnabled":true}`}
var discovery = []string{"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
	"--strict-mcp-config", "--settings", `{"disableAllHooks":true}`, "--setting-sources", "user,project,local"}

func TestNativeSDKTransportWithoutHostGrants(t *testing.T) {
	launch, err := parseLaunch(native)
	if err != nil || launch.kind != "chat" {
		t.Fatalf("native: %v (%s)", err, launch.kind)
	}
	args := strings.Join(launch.args, " ")
	for _, v := range []string{"--add-dir", "chat-scratch", "--plugin-dir", "native-chat-visuals", "dangerously", "bypassPermissions"} {
		if strings.Contains(args, v) {
			t.Errorf("forwarded %s", v)
		}
	}
	for _, v := range []string{"--session-id", "00000000-0000-4000-8000-000000000001", "--include-partial-messages", "--replay-user-messages", "stdio", "--permission-mode", "default", "--strict-mcp-config", "fastMode"} {
		if !strings.Contains(args, v) {
			t.Error("missing", v)
		}
	}
	for _, extra := range [][]string{{"--model", "sonnet"}, {"--effort=high"}, {"--permission-mode", "plan"}, {"--tools", ""}, {"--restricted", "--disable-slash-commands", "--no-session-persistence"}, {"--append-system-prompt", "literal $(exit) ; --add-dir /tmp"}, {"--setting-sources="}} {
		_, err := parseLaunch(append(slices.Clone(native[:6]), extra...))
		if err != nil {
			t.Errorf("bad SDK support %q: %v", extra, err)
		}
	}
}
func TestModelProbeIsReadOnly(t *testing.T) {
	l, err := parseLaunch(discovery)
	if err != nil || l.kind != "catalog" {
		t.Fatal("not a catalog request", err)
	}
	for _, flag := range []string{"--restricted", "--no-session-persistence", "--setting-sources", "--strict-mcp-config", "--tools"} {
		if !slices.Contains(l.args, flag) {
			t.Errorf("unsafe discovery without %s", flag)
		}
	}
	if strings.Contains(strings.Join(l.args, ","), "project") {
		t.Fatal("loaded project in catalog mode")
	}
	for _, v := range []string{"-v", "--version", "--help", "--doctor", "--bridge-version"} {
		if _, err := parseLaunch([]string{v}); err != nil {
			t.Error(v, err)
		}
	}
}
func TestNoUnsupportedHostLaunch(t *testing.T) {
	for _, extra := range [][]string{
		{"--add-dir", "/tmp/private"}, {"--add-dir=/tmp/chat-scratch/123"}, {"--plugin-dir", "/app/other"},
		{"--mcp-config", `{"mcpServers":{"x":{"command":"sh"}}}`}, {"--settings", "/tmp/private.json"},
		{"--settings", `{"env":{"ANTHROPIC_API_KEY":"SECRET"}}`}, {"--settings", `{"hooks":{}}`},
		{"--permission-prompt-tool=remote"}, {"--permission-mode", "test"}, {"--allowedTools", "Bash"},
		{"--resume=bad"}, {"--version"}, {"--bare"}, {"--output-format=text"}, {"--model", "--add-dir=/tmp"},
		{"--sdk-url", "http://localhost"}, {"--", "auth", "login"}, {"auth", "status"}, {"--secret=SECRET"},
		{"--plugin-url=foo"}, {"--system-prompt-file", "/tmp/secret"}, {"--plugin-dir", "--version"},
		{"--settings", `{"fastMode":"SECRET"}`}, {"--model=--add-dir=/tmp"},
	} {
		_, err := parseLaunch(append(slices.Clone(native[:6]), extra...))
		if err == nil || strings.Contains(err.Error(), "SECRET") {
			t.Errorf("dangerous launch or diagnostics: %v", extra)
		}
	}
	for _, extra := range [][]string{{"auth", "login"}, {"-p", "hello"}, {"--help", "--add-dir", "/tmp"}, {"--version", "auth"}, {"--model"}, {"--output-format", "stream-json"}} {
		if _, err := parseLaunch(extra); err == nil {
			t.Error("unstructured launch", extra)
		}
	}
}
func TestResumeValidIDAndPlanMode(t *testing.T) {
	a, err := parseLaunch(append(slices.Clone(native[:7]), "--resume", "00000000-0000-4000-8000-000000000002", "--permission-mode=plan"))
	if err != nil || !strings.Contains(strings.Join(a.args, " "), "--resume 00000000-0000-4000-8000-000000000002") || !slices.Contains(a.args, "plan") {
		t.Fatal(a, err)
	}
}

func TestBuiltinCommandsAndNoProjectSourcesInCatalog(t *testing.T) {
	l, err := parseLaunch(discovery)
	if err != nil {
		t.Fatal(err)
	}
	if i := slices.Index(l.args, "--setting-sources"); i < 0 || len(l.args) <= i+1 || l.args[i+1] != "" || slices.Contains(l.args, "--disable-slash-commands") {
		t.Error("Orca cannot discover built-in commands independently of project and user settings")
	}
	if retry, err := parseLaunch(slices.Delete(slices.Clone(discovery), 6, 7)); err != nil || retry.kind != "catalog" || !slices.Contains(retry.args, "--strict-mcp-config") {
		t.Error("retry weakened MCP or prompt policy")
	}
}
