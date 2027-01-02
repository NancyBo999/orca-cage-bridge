package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// A panel preview is read-only. The stamp detects a moved directory or a
// change in Git scope between rendering and clicking. It is not a credential.
type panelProject struct {
	State string `json:"state"`
	Path  string `json:"path,omitempty"`
	Mode  string `json:"mode,omitempty"`
	Stamp string `json:"stamp,omitempty"`
}

func (b bridge) panelStatus(s snapshot) panelProject {
	denied := panelProject{State: "blocked"}
	dir := b.dir
	profile := filepath.Join(b.home, "Library/Application Support/orca")
	if !b.shareable(dir, profile, "") || filepath.Dir(dir) == "/" || filepath.Dir(dir) == "/Volumes" ||
		filepath.Dir(dir) == "/Users" || strings.TrimSpace(dir) != dir {
		return denied
	}
	st, err := os.Lstat(dir)
	if err != nil || !st.IsDir() || !ownEntry(st) {
		return denied
	}
	if real, ok := realDir(dir); !ok || real != dir {
		return denied
	}
	common, ok := shareShape(dir)
	if !ok {
		return denied
	}
	mode, git := "normal", "absent"
	if common != "" {
		mode = "files"
		git, ok = metadataFile(filepath.Join(dir, ".git"))
		if !ok {
			return denied
		}
	} else if info, e := os.Lstat(filepath.Join(dir, ".git")); e == nil && info.IsDir() {
		git = "repository"
	}
	state := "ready"
	if _, err := s.fileDirectory(dir); err == nil {
		state = "shared"
	} else if !errors.Is(err, errShare) || !s.canAdd(dir, common) {
		return denied
	}
	stat := st.Sys().(*syscall.Stat_t)
	key := fmt.Sprintf("%s\x00%d/%d\x00%s\x00%s", dir, stat.Dev, stat.Ino, mode, git)
	return panelProject{State: state, Path: dir, Mode: mode, Stamp: fmt.Sprintf("%x", sha256.Sum256([]byte(key)))}
}

// The worker sends the preview receipt via stdin. No path
// argument, chat frame, text, or SDK flag can select a target. The worker
// verifies focus and the bridge independently resolves the exact workspace.
func (b bridge) sharePanelProject(ctx context.Context, before panelProject) panelProject {
	stale, unknown := panelProject{State: "stale"}, panelProject{State: "unknown"}
	if b.team != nil || b.in == nil || b.orcaPath == "" || before.Stamp == "" || ctx.Err() != nil {
		return stale
	}
	raw, err := io.ReadAll(io.LimitReader(b.in, 8193))
	var input map[string]string
	if err != nil || len(raw) > 8192 || json.Unmarshal(raw, &input) != nil || len(input) != 2 ||
		input["stamp"] != before.Stamp || !safeTask(input["workspaceId"]) || strings.Contains(input["workspaceId"], "\n") {
		return stale
	}
	id := input["workspaceId"]
	selector := "id:" + id
	if strings.HasPrefix(id, "identity:") {
		if !strings.HasPrefix(id, "identity:wt2:local:") || !sessionID.MatchString(strings.TrimPrefix(id, "identity:wt2:local:")) {
			return stale
		}
		selector = id
	}
	host := team{call: hostCall(b.home, b.home, b.orcaPath, func(string) string { return "" })}
	workspace, ok := host.workspaceAt(ctx, selector, b.dir)
	if !ok || (workspace.id != id && workspace.selector != id) {
		return stale
	}
	s, err := b.status(ctx)
	if err != nil || b.panelStatus(s) != before || ctx.Err() != nil {
		return stale
	}
	if before.State == "ready" {
		if b.addWorkspace(ctx, b.dir) != nil {
			return unknown
		}
		s, err = b.status(ctx)
		if err != nil {
			return unknown
		}
	}
	after := b.panelStatus(s)
	if after.State != "shared" || after.Stamp != before.Stamp || !s.exactProject(b.dir) {
		return unknown
	}
	b.fileView = true
	if dir, err := b.verify(ctx, s, false); err != nil || dir != b.dir || b.panelStatus(s) != after || ctx.Err() != nil {
		return unknown
	}
	return after
}

func (b bridge) panelCommand(ctx context.Context, s snapshot, share bool) (int, error) {
	result := b.panelStatus(s)
	if share {
		result = b.sharePanelProject(ctx, result)
	}
	if json.NewEncoder(b.out).Encode(result) != nil {
		return 74, errGuest
	}
	return 0, nil
}
