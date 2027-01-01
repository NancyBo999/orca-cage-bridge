package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func signFixture(path string) error {
	if runtime.GOOS == "darwin" {
		return exec.Command("/usr/bin/codesign", "--sign", "-", "--force", path).Run()
	}
	return nil
}
func TestInstallUpdateAndRollback(t *testing.T) {
	if testing.Short() {
		t.Skip("builds two local binaries")
	}
	home := t.TempDir()
	var dest string
	for index, v := range []string{"1.0.0", "1.1.0"} {
		source := filepath.Join(home, "build-"+v)
		cmd := exec.Command("go", "build", "-trimpath", "-buildvcs=false", "-ldflags", "-X main.version="+v, "-o", source, ".")
		if data, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("fixture build %v %s", err, data)
		}
		if err := signFixture(source); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			path, err := installBinary(home, source, false)
			if err != nil {
				t.Fatal(err)
			}
			dest = path
		}
		checkBuild(t, dest, v)
		if index == 0 {
			if _, err := installBinary(home, "", true); err == nil {
				t.Fatal("missing backup accepted")
			}
		}
	}
	if _, err := installBinary(home, "", true); err != nil {
		t.Fatal(err)
	}
	checkBuild(t, dest, "1.0.0")
	if _, err := installBinary(home, "", true); err != nil {
		t.Fatal(err)
	}
	checkBuild(t, dest, "1.1.0")
	wrong := filepath.Join(home, "unrelated")
	writeFile(t, wrong, "PRIVATE")
	if _, err := installBinary(home, wrong, false); err == nil {
		t.Fatal("accepted unrelated file")
	}
	checkBuild(t, dest, "1.1.0")
	if err := os.Remove(dest); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(wrong, dest); err != nil {
		t.Fatal(err)
	}
	if _, err := installBinary(home, filepath.Join(home, "build-1.1.0"), false); err == nil {
		t.Fatal("accepted symlink")
	}
	if data, _ := os.ReadFile(wrong); string(data) != "PRIVATE" {
		t.Fatal("overwrote unrelated binary")
	}
}
func checkBuild(t *testing.T, dest, v string) {
	t.Helper()
	info, err := os.Stat(dest)
	if err != nil || info.Mode().Perm() != 0700 {
		t.Fatal("permissions", err)
	}
	out, err := exec.Command(dest, "--bridge-version").Output()
	if err != nil || !bytes.Contains(out, []byte(v)) {
		t.Fatalf("wrong build %q %v", out, err)
	}
}
