package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Orca's content hash covers these two files too. No other hidden entry
// belongs in the distribution, even inside the optional plugin directory.
func TestPluginMetadataOnly(t *testing.T) {
	for _, tc := range []struct {
		name    string
		allowed bool
	}{{"button/.gitattributes", true}, {"button/.gitignore", true}, {"button/.env", false},
		{"plugin/.gitattributes", true}, {"plugin/.gitignore", true}, {"plugin/.orca/hidden", false}, {"plugin/.env", false},
		{"button/src/.gitignore", false}, {".gitignore", false}, {"button/.gitignore/private", false}} {
		root := filepath.Join(t.TempDir(), "Orca-Cage-Bridge-test-macOS")
		path := filepath.Join(root, tc.name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := pack(root); (err == nil) != tc.allowed {
			t.Errorf("%s: unexpected pack result %v", tc.name, err)
		}
	}
}

func TestLauncherArchive(t *testing.T) {
	// pack uses a relative input. Keep the archive and fixtures out of the repository.
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(cwd)
	const root = "Orca-Cage-Bridge-test-macOS"
	const file = "安装或更新.command"
	if err = os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(root, file), []byte("#!/bin/zsh\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if err = pack(root); err != nil {
		t.Fatal(err)
	}
	if pack(root) == nil {
		t.Fatal("overwrote an existing archive")
	}
	z, err := zip.OpenReader(root + ".zip")
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	if len(z.File) != 1 || z.File[0].Name != root+"/"+file || z.File[0].Flags&0x800 == 0 || z.File[0].Mode()&0100 == 0 {
		t.Fatal("localized executable lost its UTF-8 flag or permissions")
	}
	const guarded = "Orca-Cage-Bridge-guard-macOS"
	if err = os.Mkdir(guarded, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink("../"+root+"/"+file, filepath.Join(guarded, "redirect")); err != nil {
		t.Fatal(err)
	}
	if pack(guarded) == nil {
		t.Fatal("followed a symlink in the prepared package")
	}
	if _, err := os.Lstat(guarded + ".zip"); !os.IsNotExist(err) {
		t.Fatal("left a partial ZIP behind")
	}
}

func TestIdenticalBundlesHaveIdenticalBytes(t *testing.T) {
	const root = "Orca-Cage-Bridge-1.4.0-macOS"
	var first []byte
	for i := 0; i < 2; i++ {
		dir := filepath.Join(t.TempDir(), root)
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(dir, "README.md")
		if err := os.WriteFile(file, []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
		stamp := time.Date(2020+i, 7, 10, 0, 0, 0, 0, time.UTC)
		if err := os.Chtimes(file, stamp, stamp); err != nil {
			t.Fatal(err)
		}
		if err := pack(dir); err != nil {
			t.Fatal(err)
		}
		z, err := zip.OpenReader(dir + ".zip")
		if err != nil {
			t.Fatal(err)
		}
		if len(z.File) != 1 || z.File[0].Name != root+"/README.md" {
			t.Error("archive exposes its build directory")
		}
		z.Close()
		data, err := os.ReadFile(dir + ".zip")
		if err != nil {
			t.Fatal(err)
		}
		if first != nil && !bytes.Equal(first, data) {
			t.Error("source mtimes changed the archive")
		}
		first = data
	}
}
