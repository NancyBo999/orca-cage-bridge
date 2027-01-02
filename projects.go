package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"time"
)

const orcaCLI = "/Applications/Orca.app/Contents/Resources/bin/orca"

var errOrca = errors.New("无法读取本机 Orca 的工作区列表，请先打开 Orca")

// Read local workspace paths only. Ignore titles, tasks and agent activity.
// The list is advisory: each chat rechecks the current guest mount and account.
func projectMatches(s snapshot, raw []byte) ([]string, bool, error) {
	var r struct {
		OK     bool
		Result struct {
			Truncated bool
			Worktrees []struct {
				Path    string
				Address struct{ Environment, Worktree string }
			}
		}
	}
	if json.Unmarshal(raw, &r) != nil || !r.OK || r.Result.Worktrees == nil {
		return nil, false, errOrca
	}
	var matches []string
	for _, w := range r.Result.Worktrees {
		if w.Address.Environment != "local" || w.Address.Worktree == "" {
			continue
		}
		if p, err := s.fileDirectory(w.Path); err == nil {
			matches = append(matches, p)
		}
	}
	slices.Sort(matches)
	return slices.Compact(matches), r.Result.Truncated, nil
}

// Only this explicit command lists the local desktop's worktrees.
// Discovery and ordinary turns do not need a workspace inventory.
func (b bridge) projects(ctx context.Context, s snapshot) error {
	ctx, cancel := context.WithTimeout(ctx, b.timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, b.orcaPath, "worktree", "ps", "--environment", "local", "--limit", "1000", "--json")
	cmd.Dir = b.home
	cmd.Env = []string{"HOME=" + b.home, "PATH=/usr/bin:/bin:/usr/sbin:/sbin", "LANG=en_US.UTF-8", "SHELL=/bin/zsh"}
	cmd.WaitDelay = time.Second
	raw, err := cmd.Output()
	if err != nil {
		return errOrca
	}
	paths, more, err := projectMatches(s, raw)
	if err != nil {
		return err
	}
	fmt.Fprintf(b.out, "本机 Orca 与 Cage 共同可见的工作目录（%d 个）\n", len(paths))
	for _, p := range paths {
		fmt.Fprintf(b.out, "  %q\n", p)
	}
	if more {
		fmt.Fprintln(b.out, "Orca 返回了部分工作区，未列出的目录可以单独检查。")
	}
	fmt.Fprintln(b.out, "在目标目录运行 ~/.local/bin/orca-cage-claude --doctor 可进一步检查账号与虚拟机挂载。")
	return nil
}
