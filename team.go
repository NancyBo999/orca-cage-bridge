package main

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Only the host knows about the Orca identity. Never give the guest a raw
// CLI, an environment, a worktree/session selector or a transcript reader.
type team struct {
	id, dir          string
	profile, scratch string
	call             func(context.Context, string, ...string) (json.RawMessage, error)
	confirm          func(context.Context, approval) decision
}
type decision uint8

const (
	cancelTask decision = iota
	permitOnce
	declineWithNotice
	continueChat
)

type approval struct {
	Target, Directory, Task     string
	Incoming, Limited           bool
	Selected                    bool
	Share, Restricted, WithTask bool
}

var (
	errOrigin        = errors.New("Orca 无法核对当前本机 Claude 聊天和工作区，已取消")
	errDecline       = errors.New("本次派发未获用户确认，未向其他模型发送任务。请勿自动重试")
	errTarget        = errors.New("目标或任务无效。仅支持 Codex 和反重力（Antigravity / Gemini），任务限 1600 字且不能包含隐藏控制字符")
	errProjectTarget = errors.New("未能在 Orca 中核对与所选目录完全匹配的本机工作区，任务未发送。请在 Orca 中添加或打开所选目录，再由用户决定是否重试。不会改发到原工作区")
	errLaunch        = errors.New("无法核对新建的目标聊天，未发送任务。请检查 Orca 的模型与聊天设置")
	errTurn          = errors.New("未能核对本次任务的完成回执。请在 Orca 查看新聊天，可能仍在运行，请勿自动重发")
)

func safeTask(s string) bool {
	return visibleText(s, 1600)
}
func visibleText(s string, limit int) bool {
	if !utf8.ValidString(s) || strings.TrimSpace(s) == "" || utf8.RuneCountInString(s) > limit {
		return false
	}
	for _, c := range s {
		if c != '\n' && (unicode.IsControl(c) || unicode.In(c, unicode.Cf, unicode.Zl, unicode.Zp)) {
			return false
		}
	}
	return true
}
func (t *team) query(ctx context.Context, dst any, args ...string) bool {
	if ctx.Err() != nil || t.call == nil {
		return false
	}
	raw, err := t.call(ctx, "", args...)
	return err == nil && json.Unmarshal(raw, dst) == nil
}
func (t *team) origin(ctx context.Context) (string, bool) {
	workspace, _, ok := t.chatOrigin(ctx)
	return workspace, ok
}

// The title is untrusted display text. It never participates in routing.
func (t *team) chatPlace(ctx context.Context, id string, agents ...string) (workspace, title string, ok bool) {
	var session struct {
		Places []struct{ Kind, Agent, HostId, WorktreeId, OrcaSessionId, Title string }
	}
	if !sessionID.MatchString(id) || !t.query(ctx, &session, "agent", "show", "orca_session_id:"+id) || len(session.Places) != 1 {
		return "", "", false
	}
	p := session.Places[0]
	if p.Kind != "chat" || !slices.Contains(agents, p.Agent) || p.HostId != "local" || p.OrcaSessionId != id || p.WorktreeId == "" {
		return "", "", false
	}
	return p.WorktreeId, p.Title, true
}

type destination struct{ id, selector, dir string }

// A path lookup can match an enclosing workspace. Require an exact local root
// and an address issued by Orca. Never accept a path or selector from the VM.
func (t *team) workspaceAt(ctx context.Context, selector, dir string) (destination, bool) {
	var result struct {
		Worktree struct {
			ID, HostId, Path string
			Address          struct{ Environment, Worktree string }
			Identity         struct{ Key, ExecutionHostId, InstanceId string }
		}
	}
	if !t.query(ctx, &result, "worktree", "show", "--worktree", selector) {
		return destination{}, false
	}
	w := result.Worktree
	path, ok := realDir(w.Path)
	// Orca can resolve the same local workspace by id but return its stable identity.
	i := w.Identity
	stable := i.ExecutionHostId == "local" && sessionID.MatchString(i.InstanceId) &&
		i.Key == "wt2:local:"+i.InstanceId && w.Address.Worktree == "identity:"+i.Key
	if !ok || path != dir || w.HostId != "local" || w.ID == "" || w.Address.Environment != "local" ||
		(w.Address.Worktree != "id:"+w.ID && !stable) {
		return destination{}, false
	}
	return destination{w.ID, w.Address.Worktree, path}, true
}

func (t *team) sourceWorkspace(ctx context.Context) (destination, string, bool) {
	id, title, ok := t.chatPlace(ctx, t.id, "claude")
	if !ok {
		return destination{}, "", false
	}
	w, ok := t.workspaceAt(ctx, "id:"+id, t.dir)
	return w, title, ok && w.id == id
}

func (t *team) chatOrigin(ctx context.Context) (workspace, title string, ok bool) {
	w, title, ok := t.sourceWorkspace(ctx)
	return w.id, title, ok
}

// A picker choice authorizes file access independently of whether Orca has a
// corresponding workspace. Never retarget a consultation to the old workspace.
func (b bridge) selectedDestination(ctx context.Context, scope projectScope) (destination, error) {
	if err := b.confirmScope(ctx, scope); err != nil {
		return destination{}, err
	}
	w, ok := b.team.workspaceAt(ctx, "path:"+scope.dir, scope.dir)
	if !ok || (w.id == scope.origin) != (w.dir == b.team.dir) {
		return destination{}, errProjectTarget
	}
	return w, nil
}

func (l *sessionWire) consultTarget(ctx context.Context) (destination, error) {
	if l.contextRoot != nil && !l.contextRoot.valid() || l.checkShared != nil && l.checkShared(ctx) != nil {
		return destination{}, errPickChanged
	}
	if l.selected {
		if l.selectedTarget == nil {
			return destination{}, errPickChanged
		}
		return l.selectedTarget(ctx)
	}
	w, _, ok := l.team.sourceWorkspace(ctx)
	if !ok || !safeTask(w.dir) {
		return destination{}, errOrigin
	}
	return w, nil
}

type transcript struct {
	OrcaSessionId, Agent, Kind, State, Source string
	Limited                                   *bool
	Entries                                   []struct {
		Kind, Role, Text, State string
		Shortened               bool
		Pending                 *bool
	}
}

func (t *team) readNew(ctx context.Context, id, agent string) (transcript, bool) {
	var tr transcript
	ok := t.query(ctx, &tr, "agent", "read", "orca_session_id:"+id, "--limit", "100")
	return tr, ok && tr.OrcaSessionId == id && tr.Agent == agent && tr.Kind == "chat" && tr.Source == "chat" && tr.Limited != nil && !*tr.Limited && tr.Entries != nil
}

var geminiID = regexp.MustCompile(`^gemini-[a-zA-Z0-9][a-zA-Z0-9_.-]{0,99}$`)

// Antigravity can also list Claude models. Explicitly pin a Gemini model
// from the current catalog. Show the exact ID before the single-use approval.
func (t *team) gemini(ctx context.Context, selector string) string {
	var catalog struct {
		Models []struct {
			ID        string
			IsDefault bool
		}
	}
	if !t.query(ctx, &catalog, "agent", "models", "--agent", "antigravity", "--worktree", selector) {
		return ""
	}
	first := ""
	for _, m := range catalog.Models {
		if !geminiID.MatchString(m.ID) {
			continue
		}
		if m.IsDefault {
			return m.ID
		}
		if first == "" {
			first = m.ID
		}
	}
	return first
}

func consultAgent(target string) string {
	switch target {
	case "gemini", "antigravity", "反重力":
		return "antigravity"
	case "codex":
		return "codex"
	}
	return ""
}

func (l *sessionWire) consult(ctx context.Context, target, task, brief string) (string, error) {
	t := l.team
	agent := consultAgent(target)
	if agent == "" || !safeTask(task) || brief != "" && !visibleText(brief, 1000) {
		return "", errTarget
	}
	dst, err := l.consultTarget(ctx)
	if err != nil {
		return "", err
	}
	if dir := l.currentDir(); dir != "" && dir != dst.dir {
		return "", errOrigin
	}
	if !safeTask(dst.dir) || strings.Contains(dst.dir, "\n") {
		return "", errOrigin
	}
	task = l.collaborationText(dst.dir, task, brief)
	label, model := "Codex · Orca 默认模型", ""
	if agent == "antigravity" {
		model = t.gemini(ctx, dst.selector)
		if model == "" {
			return "", errors.New("当前工作区的 Antigravity 没有返回可用的 Gemini 型号，未发送任务")
		}
		label = "反重力 (Antigravity) · " + model
	}
	// Approval is single use. No chat has been created at this point.
	if ctx.Err() != nil || t.confirm == nil || t.confirm(ctx, approval{Target: label, Directory: dst.dir, Task: task, Selected: l.selected}) != permitOnce || ctx.Err() != nil {
		return "", errDecline
	}
	if current, err := l.consultTarget(ctx); err != nil || current != dst {
		return "", errOrigin
	}
	args := []string{"agent", "launch", "--agent", agent, "--worktree", dst.selector, "--surface", "chat"}
	if agent == "antigravity" {
		args = append(args, "--model", model)
	}
	var start struct {
		WorktreeId string
		Outcome    struct{ Kind, SessionId string }
	}
	// Never put a prompt in launch. A fallback terminal must receive no data.
	if !t.query(ctx, &start, args...) || start.Outcome.Kind != "structured" || start.WorktreeId != dst.id {
		return "", errLaunch
	}
	id := start.Outcome.SessionId
	if !sessionID.MatchString(id) || id == t.id {
		return "", errLaunch
	}
	// Before the first message, Orca's agent show returns places:[].
	// Check the launch receipt, a fresh directory binding and empty chat
	// instead. Only after the turn is there a place to check.
	if current, err := l.consultTarget(ctx); err != nil || current != dst {
		return "", errLaunch
	}
	if tr, ok := t.readNew(ctx, id, agent); !ok || len(tr.Entries) != 0 {
		return "", errLaunch
	}
	var sent struct {
		Receipt struct{ Kind, RequestId, OrcaSessionId string }
	}
	if !t.query(ctx, &sent, "agent", "send", "orca_session_id:"+id, "--text", task) || sent.Receipt.Kind != "chat" || sent.Receipt.OrcaSessionId != id || !sessionID.MatchString(sent.Receipt.RequestId) {
		return "", errTurn
	}
	var wait struct{ Status, Outcome string }
	if !t.query(ctx, &wait, "agent", "wait", sent.Receipt.RequestId, "--timeout", "180") || wait.Status != "done" || wait.Outcome != "success" {
		return "", errTurn
	}
	if current, err := l.consultTarget(ctx); err != nil || current != dst {
		return "", errTurn
	}
	if where, _, ok := t.chatPlace(ctx, id, agent); !ok || where != dst.id {
		return "", errTurn
	}
	tr, ok := t.readNew(ctx, id, agent)
	if !ok {
		return "", errTurn
	}
	return tr.answer(task)
}

func (tr transcript) answer(task string) (string, error) {
	if tr.Limited == nil || *tr.Limited || tr.State != "done" || len(tr.Entries) < 2 {
		return "", errTurn
	}
	first := tr.Entries[0]
	if first.Kind != "message" || first.Role != "user" || first.Shortened || first.Text != strings.TrimSpace(task) {
		return "", errTurn
	}
	// Ignore settled tool UI, but never pass its text to the caller. Fail on
	// user interleaving, questions, unknown records or incomplete evidence.
	last := ""
	for _, e := range tr.Entries[1:] {
		if e.Shortened {
			return "", errTurn
		}
		settledTool := e.Kind == "tool" && (e.State == "completed" || e.State == "failed")
		settledApproval := e.Kind == "approval" && e.Pending != nil && !*e.Pending
		if settledTool || settledApproval {
			last = ""
			continue
		}
		if e.Kind != "message" || e.Role != "assistant" {
			return "", errTurn
		}
		last = e.Text
	}
	if strings.TrimSpace(last) == "" || len(last) > 48000 {
		return "", errTurn
	}
	return last, nil
}
