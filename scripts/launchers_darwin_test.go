package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func launcherFixture(t *testing.T, name string) (string, func(...string) (string, error)) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "测试 folder")
	for _, folder := range []string{"bin", "button", "plugin", "home/.local/bin"} {
		if err := os.MkdirAll(filepath.Join(root, folder), 0700); err != nil {
			t.Fatal(err)
		}
	}
	source, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	// Only the stub CLI is used. No live install or permission dialog.
	body := strings.Replace(string(source), "orca=/Applications/Orca.app/Contents/Resources/bin/orca", "orca=\"$PWD/stub\"", 1)
	fixtureFile(t, root, name, body)
	return root, func(args ...string) (string, error) {
		cmd := exec.Command(filepath.Join(root, name), args...)
		cmd.Env = []string{"HOME=" + filepath.Join(root, "home"), "PATH=/usr/bin:/bin:/usr/sbin:/sbin", "ORCA_FIXTURE=PRIVATE"}
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
}

func fixtureFile(t *testing.T, dir, name, data string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0700); err != nil {
		t.Fatal(err)
	}
}

func fixtureSums(t *testing.T, dir string, names ...string) {
	t.Helper()
	var sums strings.Builder
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(data), name)
	}
	fixtureFile(t, dir, "SHA256SUMS", sums.String())
}

func TestInstallPreflightCannotInstall(t *testing.T) {
	root, run := launcherFixture(t, "安装或更新.command")
	const bin = "bin/orca-cage-claude"
	fixtureFile(t, root, bin, "#!/bin/sh\ntouch \"$HOME/ran\"\n")
	fixtureSums(t, root, bin)
	// This is deliberately not a signed universal binary.
	for _, args := range [][]string{{"--check"}, {"--bad"}, nil} {
		if _, err := run(args...); err == nil {
			t.Errorf("accepted invalid package with %v", args)
		}
		if _, err := os.Stat(filepath.Join(root, "home/ran")); !os.IsNotExist(err) {
			t.Fatal("started unchecked program")
		}
	}
}

func TestButtonPreflightChecksContentAndScope(t *testing.T) {
	root, run := launcherFixture(t, "启用选择项目按钮.command")
	hash := strings.Repeat("a", 64)
	fixtureFile(t, root, "button.sha256", hash+"\n")
	fixtureSums(t, root, "button.sha256")
	const record = "{\"ok\":true,\"result\":{\"contentHash\":\"HASH\",\"valid\":true,\"plugin\":{\"version\":\"1.6.0\",\"pluginKey\":\"local.cage-project-button\",\"needsApproval\":true,\"grants\":{\"execution\":\"trusted-worker\",\"capabilities\":[{\"kind\":\"workspace:read\"}],\"contributions\":[{\"kind\":\"commands\",\"name\":\"Claude Cage · 选择项目\"},{\"kind\":\"statusBarItems\",\"name\":\"选择项目\"}]}}}}"
	good := strings.Replace(record, "HASH", hash, 1)
	for i, output := range []string{good, strings.Replace(good, hash, strings.Repeat("b", 64), 1),
		strings.Replace(good, "workspace:read", "workspace:write", 1), strings.Replace(good, "\"valid\":true", "\"valid\":false", 1), "PRIVATE"} {
		fixtureFile(t, root, "stub", "#!/bin/sh\n"+
			"test \"$1 $2 $4 $#\" = 'plugin inspect --json 4' || exit 33\n"+
			"test -z \"$ORCA_FIXTURE\" || exit 34\n"+
			"echo '"+output+"'\n")
		out, err := run("--check")
		if (err == nil) != (i == 0) || strings.Contains(out, "PRIVATE") {
			t.Errorf("case %d failed: err=%v output=%q", i, err, out)
		}
	}
}

func TestSupportLauncherDoesNotListProjects(t *testing.T) {
	for _, name := range []string{"检查连接.command", "诊断报告.command"} {
		root, run := launcherFixture(t, name)
		fixtureFile(t, root, "home/.local/bin/orca-cage-claude", "#!/bin/sh\necho \"$1\"\n")
		want := "--check"
		if name == "诊断报告.command" {
			want = "--support"
		}
		out, err := run()
		if err != nil || !strings.Contains(out, want) || strings.Contains(out, "--projects") {
			t.Errorf("unsafe %s output: %q %v", name, out, err)
		}
	}
}

func TestPanelPreflightChecksContentAndScope(t *testing.T) {
	root, run := launcherFixture(t, "启用选择项目按钮.command")
	hash := strings.Repeat("b", 64)
	fixtureFile(t, root, "plugin.sha256", hash+"\n")
	fixtureSums(t, root, "plugin.sha256")
	const record = `{"ok":true,"result":{"contentHash":"HASH","valid":true,"plugin":{"version":"1.6.0","pluginKey":"local.claude-cage","needsApproval":true,"grants":{"execution":"trusted-worker","capabilities":[{"kind":"workspace:read"},{"kind":"workspace:write"}],"contributions":[{"kind":"panels","name":"Claude Cage"},{"kind":"commands","name":"Claude Cage · 刷新用量"},{"kind":"statusBarItems","name":"Claude 用量"}]}}}}`
	good := strings.Replace(record, "HASH", hash, 1)
	for i, output := range []string{good, strings.Replace(good, hash, strings.Repeat("a", 64), 1), strings.Replace(good, "1.6.0", "1.1.0", 1),
		strings.Replace(good, "workspace:write", "workspace:read", 1), strings.Replace(good, "panels", "commands", 1), strings.Replace(good, "刷新用量", "其他", 1), "PRIVATE"} {
		fixtureFile(t, root, "stub", "#!/bin/sh\n"+
			"test \"$1 $2 $4 $#\" = 'plugin inspect --json 4' || exit 33\n"+
			"test \"$3\" = \"$PWD/plugin\" || exit 34\n"+
			"echo '"+output+"'\n")
		out, err := run("--panel", "--check")
		if (err == nil) != (i == 0) || strings.Contains(out, "PRIVATE") {
			t.Errorf("case %d failed: err=%v output=%q", i, err, out)
		}
	}
}
