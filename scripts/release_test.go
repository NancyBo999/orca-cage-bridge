package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func bundleFixture(t *testing.T) (string, string) {
	t.Helper()
	src, dst := t.TempDir(), t.TempDir()
	put := func(dir, name string) {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range releaseFiles {
		put(src, name)
	}
	for _, name := range []string{"docs/private.md", "button/src/extra.mjs", "scripts/draft.command", ".env"} {
		put(src, name)
	}
	put(dst, "bin/orca-cage-claude")
	return src, dst
}

func TestReleaseManifest(t *testing.T) {
	src, dst := bundleFixture(t)
	if err := prepare(src, dst, strings.Repeat("a", 64)); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"docs/private.md", "button/src/extra.mjs", "draft.command", ".env"} {
		if _, err := os.Lstat(filepath.Join(dst, path)); !os.IsNotExist(err) {
			t.Errorf("unexpected %s", path)
		}
	}
	lines, err := os.ReadFile(filepath.Join(dst, "SHA256SUMS"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"bin/orca-cage-claude", "README.md", "LICENSE", "SECURITY.md", "快速开始.txt", "安装或更新.command", "诊断报告.command",
		"button.sha256", "button/.gitignore", "button/.gitattributes", "button/src/worker.test.mjs", "docs/project-button-dialog.png", "docs/install.md"} {
		data, err := os.ReadFile(filepath.Join(dst, path))
		if err != nil {
			t.Fatal(err)
		}
		want := fmt.Sprintf("%x  %s\n", sha256.Sum256(data), path)
		if !strings.Contains(string(lines), want) {
			t.Errorf("missing checksum for %s", path)
		}
	}
	if bytes := strings.Count(string(lines), "\n"); bytes != len(releaseFiles)+2 {
		t.Errorf("incomplete manifest (%d)", bytes)
	}
}

func TestReleaseRejectsRedirectedInput(t *testing.T) {
	for _, path := range []string{"docs", "button/src", "button/src/worker.mjs", "README.md"} {
		src, dst := bundleFixture(t)
		p := filepath.Join(src, path)
		if err := os.Rename(p, p+".other"); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(p+".other", p); err != nil {
			t.Fatal(err)
		}
		if prepare(src, dst, strings.Repeat("a", 64)) == nil {
			t.Errorf("accepted redirected input %s", path)
		}
	}
	src, dst := bundleFixture(t)
	if prepare(src, dst, "bad\nhash") == nil {
		t.Error("accepted an invalid plugin hash")
	}
}
