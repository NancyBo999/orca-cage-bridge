package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func linkedFixture(t *testing.T, s sandbox, dir string) string {
	t.Helper()
	common := filepath.Join(s.home, "main", ".git")
	meta := filepath.Join(common, "worktrees", "branch-id")
	writeFile(t, filepath.Join(dir, ".git"), "gitdir: "+meta+"\n")
	writeFile(t, filepath.Join(meta, "commondir"), "../..\n")
	writeFile(t, filepath.Join(meta, "gitdir"), filepath.Join(dir, ".git")+"\n")
	return common
}

func TestNativeWorkspaceIdentitySurvivesUnrelatedHistory(t *testing.T) {
	for _, shared := range []bool{false, true} {
		name := "unshared"
		if shared {
			name = "shared"
		}
		t.Run(name, func(t *testing.T) {
			s := newSandbox(t)
			dir := filepath.Join(s.home, "demo-tree")
			if shared {
				dir = addShare(t, s, "demo-tree")
			} else if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			history := handoffStart + " carry over]\n[assistant] Earlier project was OTHER.\n" + handoffEnd + "\n\n"
			r := openPickerChat(t, s, dir, nil, native)
			r.send(t, initFixture)
			receipt := r.send(t, projectInput(history+"当前项目"))
			r.send(t, projectInput("Review this project."))
			r.finish(t)
			_, users, controls := deliveries(t, s)
			if len(users) != 1 || len(controls) != 1 {
				t.Fatal("lost conversation or passed status to model")
			}
			instructions := controls[0].Req.text("appendSystemPrompt")
			status := receipt.text("result")
			if !strings.Contains(instructions, dir) || !strings.Contains(status, dir) || strings.Contains(status, s.dir) || strings.Contains(instructions, s.dir) {
				t.Errorf("wrong current project. status %q prompt %q", status, instructions)
			}
			if !strings.Contains(instructions, "Keep this guidance.") || !strings.Contains(instructions, "consult") {
				t.Error("lost native or collaboration guidance")
			}
			var blocks []fields
			if json.Unmarshal(users[0].Msg["content"], &blocks) != nil || len(blocks) != 1 || blocks[0].text("text") != history+"Review this project." {
				t.Error("lost or duplicated native history")
			}
		})
	}
}

func TestLinkedWorkspaceOpensJustTheMountedFiles(t *testing.T) {
	s := newSandbox(t)
	dir := addShare(t, s, "demo-tree")
	common := linkedFixture(t, s, dir)
	writeFile(t, filepath.Join(dir, "package.json"), "{\"name\":\"demo-canvas\",\"private\":true,\"secret\":\"NEVER_SEND\"}")
	r := openPickerChat(t, s, dir, nil, native)
	r.send(t, initFixture)
	receipt := r.send(t, projectInput("当前项目"))
	r.send(t, projectInput("Read README.md"))
	r.finish(t)
	starts, users, controls := deliveries(t, s)
	if len(starts) != 1 || len(users) != 1 || len(controls) != 1 || starts[0].Cwd != dir || users[0].Cwd != dir {
		t.Fatal("linked checkout did not use the actual Orca directory")
	}
	opts := starts[0].Args
	if argValue(opts, "--tools") != "Read,Glob,Grep,Edit,Write" || !slices.Contains(opts, "--restricted") || argValue(opts, "--setting-sources") != "" || strings.Contains(strings.Join(opts, " "), common) {
		t.Error("unsafe worktree launch", opts)
	}
	var settings struct{ Permissions struct{ Deny []string } }
	if json.Unmarshal([]byte(argValue(opts, "--settings")), &settings) != nil || !slices.Contains(settings.Permissions.Deny, "Edit(./.git)") {
		t.Error("missing Git pointer protection")
	}
	text := receipt.text("result")
	hint := controls[0].Req.text("appendSystemPrompt")
	for _, value := range []string{text, hint} {
		if !strings.Contains(value, dir) || !strings.Contains(value, "demo-canvas") || !strings.Contains(value, "Git") || strings.Contains(value, common) || strings.Contains(value, "NEVER_SEND") {
			t.Errorf("workspace scope missing or leaked metadata %q", value)
		}
	}
	if !strings.Contains(hint, "consult") || !strings.Contains(hint, "report") {
		t.Error("file-only workspace lost worker or consult capability")
	}
	if code, _, _ := s.run(context.Background(), dir, native, prompt); code == 0 {
		t.Error("non-Orca caller gained worktree access")
	}
}

func TestWorktreeChecksCanReportFileAccessWithoutGrantingGit(t *testing.T) {
	s := newSandbox(t)
	dir := addShare(t, s, "demo-tree")
	linkedFixture(t, s, dir)
	writeFile(t, s.bin, strings.Replace(fakeCage, "    cat;;", checkFixture, 1))
	code, out, diag := s.run(context.Background(), dir, []string{"--support"}, prompt)
	if code != 0 || !strings.Contains(out, "\"mode\":\"workspace-files\"") || strings.Contains(out, dir) {
		t.Fatalf("wrong diagnostic %d %q %q", code, out, diag)
	}
	if code, out, diag := s.run(context.Background(), dir, []string{"--doctor"}, ""); code != 0 || !strings.Contains(out, "Git") {
		t.Fatalf("doctor %d %s %s", code, out, diag)
	}
	raw, err := os.ReadFile(filepath.Join(s.home, "check-lines"))
	if err != nil || strings.Contains(string(raw), "only the guest") {
		t.Fatal("check sent a user message")
	}
}

func TestFollowKeepsTheLinkedCheckoutRestricted(t *testing.T) {
	s := newSandbox(t)
	dir := addShare(t, s, "linked")
	linkedFixture(t, s, dir)
	b := bridge{home: s.home, dir: dir, team: projectTeam(dir), timeout: 2 * time.Second}
	scope, err := b.followWorkspace(context.Background(), false)
	if err != nil || !scope.valid() {
		t.Fatal(err)
	}
	if err = os.Rename(dir+"/.git", dir+"/moved"); err != nil {
		t.Fatal(err)
	}
	if b.sameWorkspace(context.Background(), scope) {
		t.Error("a file-only approval could be converted to shell access")
	}
}

func TestMalformedWorktreesStayBlocked(t *testing.T) {
	for _, change := range []string{"wrong root", "wrong common", "symlink", "mixed group", "common accessible", "bad shape"} {
		t.Run(change, func(t *testing.T) {
			s := newSandbox(t)
			dir := addShare(t, s, "worktree")
			common := linkedFixture(t, s, dir)
			b := bridge{home: s.home, dir: dir, timeout: 2 * time.Second}
			status, err := b.status(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			ptr := common + "/worktrees/branch-id/"
			switch change {
			case "wrong root":
				writeFile(t, ptr+"gitdir", s.dir+"/.git\n")
			case "wrong common":
				writeFile(t, ptr+"commondir", "/another\n")
			case "symlink":
				if err := os.Rename(dir+"/.git", dir+"/orig"); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(dir+"/orig", dir+"/.git"); err != nil {
					t.Fatal(err)
				}
			case "mixed group":
				status.Groups[1].Folders = append(status.Groups[1].Folders, s.dir)
			case "common accessible":
				status.Groups[0].Folders = append(status.Groups[0].Folders, filepath.Dir(common))
			case "bad shape":
				writeFile(t, dir+"/.git", "gitdir: "+common+"\n")
			}
			if _, err = status.fileDirectory(dir); err == nil {
				t.Fatal("unsafe worktree accepted")
			}
		})
	}
}

func TestProjectStatusUsesFullPackageID(t *testing.T) {
	w := sessionWire{dir: "/tmp/example", pkg: "@owner/my-package"}
	if !strings.Contains(w.projectStatus(), "@owner/my-package") {
		t.Error("scoped package name was misidentified")
	}
}
