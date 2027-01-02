package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Intentionally enumerate the distribution. In particular, do not copy
// drafts from docs/ or newly dropped modules from the trusted worker.
// Orca also hashes each plugin’s tests and tracked dotfiles.
var releaseFiles = []string{
	"README.md", "LICENSE", "SECURITY.md", "CONTRIBUTING.md", "CHANGELOG.md",
	"docs/快速开始.txt", "docs/install.md", "docs/design.md", "docs/english.md", "docs/operations.md",
	"docs/interface.svg", "docs/model-picker.png", "docs/project-picker.png", "docs/project-button-dialog.png",
	"docs/thinking-progress.png", "docs/thinking-summary.png",
	"button/README.md", "button/orca-plugin.json", "button/.gitignore", "button/.gitattributes",
	"button/src/local.mjs", "button/src/worker.mjs", "button/src/focus.test.mjs", "button/src/worker.test.mjs",
	"plugin/README.md", "plugin/orca-plugin.json", "plugin/.gitignore", "plugin/.gitattributes", "plugin/tsconfig.json",
	"plugin/src/adapter.test.ts", "plugin/src/local.d.mts", "plugin/src/local.mjs", "plugin/src/panel.check.ts",
	"plugin/src/panel.test.tsx", "plugin/src/panel.tsx", "plugin/src/protocol.ts", "plugin/src/usage.ts",
	"plugin/src/worker.test.ts", "plugin/src/worker.ts",
	"scripts/启用Claude侧栏.command", "scripts/安装或更新.command", "scripts/启用选择项目按钮.command", "scripts/恢复上一版.command",
	"scripts/检查连接.command", "scripts/可用项目.command", "scripts/诊断报告.command",
}

func releaseInput(src, name string) ([]byte, error) {
	p := src
	for _, part := range strings.Split(name, "/") {
		p = filepath.Join(p, part)
		info, err := os.Lstat(p)
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 || (!info.IsDir() && !info.Mode().IsRegular()) {
			return nil, fmt.Errorf("unsafe release input %q", name)
		}
	}
	return os.ReadFile(p)
}

func prepare(src, dst, buttonHash, panelHash string) error {
	validHash := regexp.MustCompile("^[0-9a-f]{64}$")
	if !validHash.MatchString(buttonHash) || !validHash.MatchString(panelHash) {
		return fmt.Errorf("invalid Orca plugin content hash")
	}
	const bin = "bin/orca-cage-claude"
	executable, err := releaseInput(dst, bin)
	if err != nil {
		return err
	}
	checks := []string{fmt.Sprintf("%x  %s\n", sha256.Sum256(executable), bin)}
	write := func(name string, data []byte) error {
		p := filepath.Join(dst, name)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			return err
		}
		mode := os.FileMode(0600)
		if strings.HasSuffix(name, ".command") {
			mode = 0700
		}
		if err := os.WriteFile(p, data, mode); err != nil {
			return err
		}
		checks = append(checks, fmt.Sprintf("%x  %s\n", sha256.Sum256(data), name))
		return nil
	}
	for _, name := range releaseFiles {
		data, err := releaseInput(src, name)
		if err != nil {
			return err
		}
		target := name
		if strings.HasPrefix(name, "scripts/") || name == "docs/快速开始.txt" {
			target = filepath.Base(name)
		}
		if err := write(target, data); err != nil {
			return err
		}
	}
	if err := write("button.sha256", []byte(buttonHash+"\n")); err != nil {
		return err
	}
	if err := write("plugin.sha256", []byte(panelHash+"\n")); err != nil {
		return err
	}
	sort.Strings(checks)
	return os.WriteFile(filepath.Join(dst, "SHA256SUMS"), []byte(strings.Join(checks, "")), 0600)
}
