package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
)

func fixtureCommand(t *testing.T, arch, name string, args ...string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	if arch != "" {
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=darwin", "GOARCH="+arch)
	}
	if data, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s %v: %v %s", name, args, err, data)
	}
}

func readBinary(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// The distribution build supplies its actual unpacked binary. The regular
// test suite builds a fixture. Never invoke --install with HOME overridden:
// the CLI deliberately resolves the real OS account instead.
func TestUniversalInstallation(t *testing.T) {
	if testing.Short() {
		t.Skip("builds universal Mach-O fixtures")
	}
	dir := t.TempDir()
	universal := os.Getenv("ORCA_CAGE_TEST_BUNDLE")
	if universal == "" {
		universal = filepath.Join(dir, "universal")
		for _, arch := range []string{"amd64", "arm64"} {
			fixtureCommand(t, arch, "go", "build", "-trimpath", "-buildvcs=false", "-o", filepath.Join(dir, arch), ".")
		}
		fixtureCommand(t, "", "/usr/bin/lipo", "-create", "-output", universal, filepath.Join(dir, "amd64"), filepath.Join(dir, "arm64"))
		if err := signFixture(universal); err != nil {
			t.Fatal(err)
		}
	}
	fixtureCommand(t, "", "/usr/bin/lipo", universal, "-verify_arch", "x86_64", "arm64")
	thin := filepath.Join(dir, "thin")
	arch := map[string]string{"amd64": "x86_64", "arm64": "arm64"}[runtime.GOARCH]
	fixtureCommand(t, "", "/usr/bin/lipo", universal, "-thin", arch, "-output", thin)
	if err := signFixture(thin); err != nil {
		t.Fatal(err)
	}

	t.Run("install_upgrade_rollback", func(t *testing.T) {
		home := t.TempDir()
		dest, err := installBinary(home, thin, false)
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			rollback bool
			expected string
		}{{false, universal}, {false, universal}, {true, thin}, {true, universal}} {
			if _, err := installBinary(home, universal, tc.rollback); err != nil {
				t.Fatal(err)
			}
			checkBuild(t, dest, version)
			if !bytes.Equal(readBinary(t, dest), readBinary(t, tc.expected)) {
				t.Fatal("unexpected bytes after upgrade or rollback")
			}
		}
	})

	t.Run("unrelated_second_slice", func(t *testing.T) {
		x86, other, mixed := filepath.Join(dir, "x86"), filepath.Join(dir, "other"), filepath.Join(dir, "mixed")
		fixtureCommand(t, "", "/usr/bin/lipo", universal, "-thin", "x86_64", "-output", x86)
		fixtureCommand(t, "arm64", "go", "build", "-trimpath", "-buildvcs=false", "-o", other, "./scripts")
		fixtureCommand(t, "", "/usr/bin/lipo", "-create", "-output", mixed, x86, other)
		if err := signFixture(mixed); err != nil {
			t.Fatal(err)
		}
		fixtureCommand(t, "", "/usr/bin/codesign", "--verify", "--strict", "--all-architectures", mixed)
		if _, err := bridgeBytes(mixed); err == nil {
			t.Fatal("accepted a signed unrelated arm64 slice after a valid x86_64 slice")
		}
	})

	t.Run("unsafe_destination", func(t *testing.T) {
		for _, part := range []string{".local", ".local/bin"} {
			for _, link := range []bool{true, false} {
				home, outside := t.TempDir(), t.TempDir()
				target := filepath.Join(home, part)
				if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
					t.Fatal(err)
				}
				if link {
					if err := os.Symlink(outside, target); err != nil {
						t.Fatal(err)
					}
				} else {
					if err := os.Mkdir(target, 0700); err != nil {
						t.Fatal(err)
					}
					if err := os.Chmod(target, 0777); err != nil {
						t.Fatal(err)
					}
				}
				if _, err := installBinary(home, thin, false); err == nil {
					t.Errorf("accepted %s (symlink=%v)", part, link)
				}
				if contents, err := os.ReadDir(outside); err != nil || len(contents) != 0 {
					t.Error("wrote through a symlink")
				}
			}
		}
	})

	t.Run("concurrent_install", func(t *testing.T) {
		home := t.TempDir()
		dest, err := installBinary(home, thin, false)
		if err != nil {
			t.Fatal(err)
		}
		f, err := os.Open(filepath.Dir(dest))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			t.Fatal(err)
		}
		if _, err := installBinary(home, universal, false); err == nil || !bytes.Equal(readBinary(t, dest), readBinary(t, thin)) {
			t.Fatal("concurrent install replaced a locked binary")
		}
	})
}
