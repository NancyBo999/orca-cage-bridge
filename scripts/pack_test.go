package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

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
}
