package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const followCurrent = "使用当前项目"

var (
	errShareCancelled = errors.New("已取消共享，本次任务未发送。可发「使用当前项目」重新确认。")
	errShareUnknown   = errors.New("本次任务未发送。暂时无法核实 Cage 的共享结果，请先在 Cage 查看该目录，再发「使用当前项目」。")
	errShareOrigin    = errors.New("本次任务未发送。无法核实此聊天的项目目录，或目录范围过大。请在 Orca 打开具体的项目目录。")
	errChatOnly       = errors.New("已保留纯聊天，没有新增共享。")
)

// Only a new native user turn is eligible. Never offer a grant for a probe,
// a replay, an attachment/tool callback, a dispatch or a session with a
// caller-imposed tool limit. No path is ever parsed from message text.
func (p *projectSession) firstUse(w *sessionWire, m fields) bool {
	if p.offered || !w.limited || w.detached || w.team == nil || w.team.confirm == nil || w.team.call == nil ||
		!nativeUser(m, w.session) || !p.bridge.shareCandidate() || !p.canRotate(w) {
		return false
	}
	var msg fields
	if json.Unmarshal(m["message"], &msg) != nil || msg.text("role") != "user" {
		return false
	}
	body := msg.text("content")
	if body == "" {
		var parts []fields
		if json.Unmarshal(msg["content"], &parts) != nil {
			return false
		}
		var text strings.Builder
		for _, part := range parts {
			switch part.text("type") {
			case "text":
				text.WriteString(part.text("text"))
			case "image", "document":
			default:
				return false
			}
		}
		body = text.String()
	}
	if strings.HasPrefix(body, handoffStart) {
		k := strings.LastIndex(body, handoffEnd)
		if k < 0 {
			return false
		}
		body = body[k+len(handoffEnd):]
	}
	return strings.TrimSpace(body) != "" && !strings.Contains(body, "You are a dispatched worker.") && !strings.HasPrefix(strings.TrimSpace(body), "──── From:")
}

func (p *projectSession) canRotate(w *sessionWire) bool {
	return p.controls.ready() && w.canChoose() && !slices.Contains(p.base.args, "--fork-session") && !slices.Contains(p.base.args, "--no-session-persistence") && !slices.Contains(p.base.args, "--tools")
}

func (b bridge) shareCandidate() bool {
	return b.team != nil && b.shareable(b.team.dir, b.team.profile, b.team.scratch)
}

func (b bridge) shareable(dir, profile, scratchDir string) bool {
	if !safeTask(dir) || strings.Contains(dir, "\n") || !filepath.IsAbs(dir) || filepath.Clean(dir) != dir ||
		dir == "/" || inside(dir, b.home) || inside(dir, profile) || inside(profile, dir) || inside(dir, scratchDir) {
		return false
	}
	if strings.HasPrefix(dir, b.home+"/.") || inside(filepath.Join(b.home, "Library"), dir) ||
		filepath.Dir(dir) == filepath.Join(b.home, "orca/workspaces") {
		return false
	}
	for _, name := range []string{"Desktop", "Documents", "Downloads", "Developer", "orca", "orca/workspaces", "orca/projects"} {
		if dir == filepath.Join(b.home, name) {
			return false
		}
	}
	for _, part := range strings.Split(dir, "/") {
		if strings.EqualFold(part, ".git") {
			return false
		}
	}
	return true
}

// project.open must be positively acknowledged. On cancellation or an
// uncertain reply never retry the mutation or forward the pending turn.
func (b bridge) addWorkspace(ctx context.Context, dir string) error {
	if !b.agentAction(ctx, "project.open", map[string]any{"workspace": dir, "add": true, "activate": false}) {
		return errShareUnknown
	}
	return nil
}

func (s snapshot) exactProject(dir string) bool {
	if !slices.Contains(s.Projects, dir) {
		return false
	}
	matches := 0
	for _, g := range s.Groups {
		if g.Workspace == dir {
			if len(g.Folders) != 1 || g.Folders[0] != dir {
				return false
			}
			matches++
		}
	}
	return matches == 1
}

func (b bridge) sameWorkspace(ctx context.Context, scope projectScope) bool {
	if ctx.Err() != nil || b.team == nil || b.team.dir != scope.dir || !scope.valid() {
		return false
	}
	origin, ok := b.team.origin(ctx)
	return ok && origin == scope.origin && ctx.Err() == nil && scope.valid()
}

// Recheck both applications on either side of the Mac confirmation. Keep
// the worktree pointer on the host and never offer its common .git as a share.
func (b bridge) followWorkspace(ctx context.Context, withTask bool) (projectScope, error) {
	var none projectScope
	if b.team == nil || b.team.call == nil {
		return none, errShareOrigin
	}
	t := b.team
	who, title, ok := t.chatOrigin(ctx)
	dir := t.dir
	real, valid := realDir(b.dir)
	st, err := os.Lstat(dir)
	if !ok || !valid || real != dir || err != nil || !st.IsDir() || !safeTask(dir) || strings.Contains(dir, "\n") {
		return none, errShareOrigin
	}
	scope := projectScope{dir: dir, info: st, origin: who}
	s, err := b.status(ctx)
	if err != nil {
		return none, errShareUnknown
	}
	if _, err = s.fileDirectory(dir); err == nil {
		if _, e := s.authorized(dir); errors.Is(e, errGit) {
			var ok bool
			if scope.linked, ok = linkedMetadata(dir); !ok {
				return none, errShareOrigin
			}
		}
		return scope, nil
	}
	if !errors.Is(err, errShare) || !b.shareCandidate() || t.confirm == nil || ctx.Err() != nil || !scope.valid() {
		return none, errShareOrigin
	}
	linked, ok := shareShape(dir)
	if !ok || !s.canAdd(dir, linked) {
		return none, errShareOrigin
	}
	scope.linked = linked
	if !visibleText(title, 80) || strings.Contains(title, "\n") {
		title = "Claude"
	}
	label := strings.TrimSpace(title) + " · " + t.id[len(t.id)-6:]
	answer := t.confirm(ctx, approval{Target: label, Directory: dir, Share: true, Restricted: linked != "", WithTask: withTask})
	if ctx.Err() != nil {
		return none, errShareCancelled
	}
	if answer == continueChat && withTask {
		return none, errChatOnly
	}
	if answer != permitOnce {
		return none, errShareCancelled
	}
	if !b.sameWorkspace(ctx, scope) {
		return none, errShareOrigin
	}
	s, err = b.status(ctx)
	if err != nil {
		return none, errShareUnknown
	}
	now, ok := shareShape(dir)
	if !ok || now != linked || !scope.valid() || ctx.Err() != nil {
		return none, errShareOrigin
	}
	if _, err = s.fileDirectory(dir); errors.Is(err, errShare) && s.canAdd(dir, linked) {
		if err = b.addWorkspace(ctx, dir); err != nil {
			return none, err
		}
		s, err = b.status(ctx)
		if err != nil {
			return none, errShareUnknown
		}
	}
	if !s.exactProject(dir) || !b.sameWorkspace(ctx, scope) {
		return none, errShareUnknown
	}
	if _, err = s.fileDirectory(dir); err != nil {
		return none, errShareUnknown
	}
	if now, ok := shareShape(dir); !ok || now != linked {
		return none, errShareUnknown
	}
	return scope, nil
}

func shareShape(dir string) (string, bool) {
	st, err := os.Lstat(filepath.Join(dir, ".git"))
	if errors.Is(err, os.ErrNotExist) || err == nil && st.IsDir() {
		return "", gitOK(dir, dir, []string{dir})
	}
	if err != nil || !st.Mode().IsRegular() {
		return "", false
	}
	return linkedMetadata(dir)
}

func (s snapshot) canAdd(dir, common string) bool {
	if slices.Contains(s.Projects, dir) {
		return false
	}
	for _, g := range s.Groups {
		for _, root := range g.Folders {
			if inside(dir, root) || inside(root, dir) || common != "" && (inside(root, common) || inside(common, root)) {
				return false
			}
		}
	}
	return true
}
