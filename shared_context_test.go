package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestProjectNotesFollowTheVerifiedDirectoryOnly(t *testing.T) {
	s := newSandbox(t)
	other := addShare(t, s, "second")
	writeFile(t, s.dir+"/ORCA_MEMORY.local", "# Orca 项目记忆\nAlpha-only decision\n")
	writeFile(t, other+"/ORCA_MEMORY.local", "# Orca 项目记忆\nBeta-only decision\n")
	r := openPickerChat(t, s, s.dir, func(_ context.Context, d projectDialog) int { return slices.Index(d.Paths, other) }, native)
	r.send(t, initFixture)
	r.send(t, projectInput("选项目"))
	r.send(t, projectInput("退出项目"))
	r.finish(t)
	_, users, ctl := deliveries(t, s)
	if len(users) != 0 || len(ctl) != 3 {
		t.Fatalf("expected three initializations only, got %d/%d", len(users), len(ctl))
	}
	for i, c := range ctl {
		prompt := c.Req.text("appendSystemPrompt")
		if strings.Contains(prompt, "Alpha-only") != (i == 0) || strings.Contains(prompt, "Beta-only") != (i == 1) {
			t.Errorf("lost or mixed project notes on launch %d", i)
		}
	}
}

func TestNoImplicitImportOfPrivateOrInvalidNotes(t *testing.T) {
	for _, name := range []string{"link", "hardlink", "too-long", "hidden", "unmarked", "unshared", "dir", "manifest-link"} {
		t.Run(name, func(t *testing.T) {
			s := newSandbox(t)
			dir := s.dir
			path := filepath.Join(dir, "ORCA_MEMORY.local")
			marker := "# Orca 项目记忆\nPRIVATE"
			outside := s.home + "/unsuitable"
			writeFile(t, outside, marker)
			switch name {
			case "unshared":
				dir = filepath.Join(s.home, "local-only")
				writeFile(t, dir+"/ORCA_MEMORY.local", marker)
				writeFile(t, path, marker)
				writeFile(t, dir+"/package.json", "{\"name\":\"PRIVATE\"}")
			case "link":
				if err := os.Symlink(outside, path); err != nil {
					t.Fatal(err)
				}
			case "hardlink":
				if err := os.Link(outside, path); err != nil {
					t.Fatal(err)
				}
			case "manifest-link":
				writeFile(t, outside, "{\"name\":\"PRIVATE\"}")
				if err := os.Symlink(outside, dir+"/package.json"); err != nil {
					t.Fatal(err)
				}
			case "too-long":
				writeFile(t, path, marker+strings.Repeat("a", 10000))
			case "hidden":
				writeFile(t, path, marker+"\u202e")
			case "unmarked":
				writeFile(t, path, "PRIVATE")
			case "dir":
				if err := os.Mkdir(path, 0700); err != nil {
					t.Fatal(err)
				}
			}
			r := openPickerChat(t, s, dir, nil, native)
			r.send(t, initFixture)
			r.finish(t)
			starts, _, ctl := deliveries(t, s)
			raw, _ := json.Marshal(ctl)
			if len(starts) != 1 || len(ctl) != 1 || bytes.Contains(raw, []byte("PRIVATE")) || strings.Contains(strings.Join(starts[0].Args, " "), "PRIVATE") {
				t.Error("unapproved context leaked")
			}
		})
	}
}

func TestConsultCombinesOnlyApprovedProjectAndBrief(t *testing.T) {
	s := newSandbox(t)
	root := addShare(t, s, "demo-tree")
	linkedFixture(t, s, root)
	writeFile(t, root+"/package.json", "{\"name\":\"demo-canvas\"}")
	writeFile(t, s.dir+"/ORCA_MEMORY.local", "# Orca 项目记忆\nOTHER_SECRET\n")
	for _, agent := range []string{"codex", "antigravity"} {
		t.Run(agent, func(t *testing.T) {
			link := projectTeam(root)
			origin := link.call
			approved := ""
			sent := ""
			link.confirm = func(_ context.Context, a approval) decision {
				if a.Directory != root || a.Selected || a.Incoming || a.Share {
					t.Error("wrong approval location")
				}
				approved = a.Task
				return permitOnce
			}
			link.call = func(ctx context.Context, stdin string, args ...string) (json.RawMessage, error) {
				switch strings.Join(args[:2], " ") {
				case "agent show":
					if slices.Contains(args, "orca_session_id:"+childID) {
						return json.Marshal(map[string]any{"places": []any{map[string]string{"kind": "chat", "hostId": "local", "agent": agent, "worktreeId": "source", "orcaSessionId": childID}}})
					}
				case "agent launch":
					return json.RawMessage(`{"worktreeId":"source","outcome":{"kind":"structured","sessionId":"` + childID + `"}}`), nil
				case "agent models":
					return json.RawMessage(`{"models":[{"id":"gemini-offline"}]}`), nil
				case "agent send":
					sent = argValue(args, "--text")
					return json.RawMessage(`{"receipt":{"kind":"chat","requestId":"` + reqID + `","orcaSessionId":"` + childID + `"}}`), nil
				case "agent wait":
					return json.RawMessage(`{"status":"done","outcome":"success"}`), nil
				case "agent read":
					entries := []any{}
					if sent != "" {
						entries = []any{map[string]string{"role": "user", "kind": "message", "text": sent}, map[string]string{"role": "assistant", "kind": "message", "text": "OK-" + agent}}
					}
					return json.Marshal(map[string]any{"agent": agent, "kind": "chat", "source": "chat", "state": "done", "limited": false, "orcaSessionId": childID, "entries": entries})
				}
				return origin(ctx, stdin, args...)
			}
			guest := projectGuest[:strings.Index(projectGuest, `        send(type="result"`)] + projectConsultGuest
			guest = strings.Replace(guest, `if isinstance(agent,list): agent=agent[0]["text"]`, `agent="`+agent+`"`, 1)
			guest = strings.Replace(guest, `agent=agent,task="Review demo.txt"`, `agent=agent,task="Review demo.txt",context="仅检查，不改文件。"`, 1)
			guest = strings.Replace(guest, `!=["consult"]`, `!=["consult","report"] or "context" not in defs[0]["inputSchema"]["properties"]`, 1)
			writeFile(t, root+"/ORCA_MEMORY.local", "# Orca 项目记忆\nSTALE_NOTE\n")
			r := openPickerWithTeam(t, s, root, nil, native, link, guest)
			r.send(t, initFixture)
			// Another local model can change or remove the shared notes
			// while the Claude process remains alive.
			if agent == "codex" {
				writeFile(t, root+"/ORCA_MEMORY.local", "# Orca 项目记忆\n本项目使用中文界面。\n")
			} else if err := os.Remove(root + "/ORCA_MEMORY.local"); err != nil {
				t.Fatal(err)
			}
			history := handoffStart + " earlier]\nOTHER_SECRET\n" + handoffEnd + "\n\n"
			if _, err := r.in.Write([]byte(projectInput(history + "请审查项目"))); err != nil {
				t.Fatal(err)
			}
			line, err := r.out.ReadBytes('\n')
			if err != nil || !bytes.Contains(line, []byte("can_use_tool")) {
				t.Fatalf("missing consult permission: %v %s", err, line)
			}
			if _, err := r.in.Write([]byte(`{"type":"control_response","response":{"subtype":"success","request_id":"permission","response":{"behavior":"allow"}}}` + "\n")); err != nil {
				t.Fatal(err)
			}
			line, err = r.out.ReadBytes('\n')
			r.finish(t)
			if err != nil || !bytes.Contains(line, []byte("OK-"+agent)) || sent != approved || strings.Contains(sent, "OTHER_SECRET") {
				t.Fatalf("wrong consultation: %s %q", line, sent)
			}
			if strings.Contains(sent, "STALE_NOTE") || strings.Contains(sent, "本项目使用中文界面。") != (agent == "codex") {
				t.Errorf("outdated project memory %q", sent)
			}
			for _, want := range []string{root, "demo-canvas", "仅检查，不改文件。", "Review demo.txt"} {
				if strings.Count(sent, want) != 1 {
					t.Errorf("missing or duplicated context %s", want)
				}
			}
		})
	}
}
