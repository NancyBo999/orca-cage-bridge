package main

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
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
)

type approval struct {
	Target, Directory, Task string
	Incoming, Limited       bool
}

var (
	errOrigin  = errors.New("Orca 无法核对当前本机 Claude 聊天和工作区，已取消")
	errDecline = errors.New("本次派发未获用户确认，未向其他模型发送任务。请勿自动重试")
	errTarget  = errors.New("目标或任务无效。仅支持 codex 和 gemini，任务限 1600 字且不能包含隐藏控制字符")
	errLaunch  = errors.New("无法核对新建的目标聊天，未发送任务。请检查 Orca 的模型与聊天设置")
	errTurn    = errors.New("未能核对本次任务的完成回执。请在 Orca 查看新聊天，可能仍在运行，请勿自动重发")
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
	if ctx.Err() != nil {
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
func (t *team) chatOrigin(ctx context.Context) (workspace, title string, ok bool) {
	var session struct {
		Places []struct{ Kind, Agent, HostId, WorktreeId, OrcaSessionId, Title string }
	}
	if !sessionID.MatchString(t.id) || !t.query(ctx, &session, "agent", "show", "orca_session_id:"+t.id) || len(session.Places) != 1 {
		return "", "", false
	}
	p := session.Places[0]
	if p.Kind != "chat" || p.Agent != "claude" || p.HostId != "local" || p.OrcaSessionId != t.id || p.WorktreeId == "" {
		return "", "", false
	}
	var result struct {
		Worktree struct {
			ID, HostId, Path string
			Address          struct{ Environment, Worktree string }
			Identity         struct{ Key, ExecutionHostId, InstanceId string }
		}
	}
	key := "id:" + p.WorktreeId
	if !t.query(ctx, &result, "worktree", "show", "--worktree", key) {
		return "", "", false
	}
	w := result.Worktree
	path, ok := realDir(w.Path)
	// Orca can resolve the same local workspace by id but return its stable identity.
	i := w.Identity
	stable := i.ExecutionHostId == "local" && sessionID.MatchString(i.InstanceId) &&
		i.Key == "wt2:local:"+i.InstanceId && w.Address.Worktree == "identity:"+i.Key
	return w.ID, p.Title, ok && path == t.dir && w.HostId == "local" && w.ID == p.WorktreeId && w.Address.Environment == "local" && (w.Address.Worktree == key || stable)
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
func (t *team) gemini(ctx context.Context, workspace string) string {
	var catalog struct {
		Models []struct {
			ID        string
			IsDefault bool
		}
	}
	if !t.query(ctx, &catalog, "agent", "models", "--agent", "antigravity", "--worktree", "id:"+workspace) {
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

func (t *team) consult(ctx context.Context, target, task string) (string, error) {
	if !safeTask(task) {
		return "", errTarget
	}
	var label, agent, model string
	switch target {
	case "gemini":
		agent = "antigravity"
	case "codex":
		label, agent = "Codex · Orca 默认模型", "codex"
	default:
		return "", errTarget
	}
	workspace, ok := t.origin(ctx)
	if !ok || !safeTask(t.dir) || strings.Contains(t.dir, "\n") {
		return "", errOrigin
	}
	if target == "gemini" {
		model = t.gemini(ctx, workspace)
		if model == "" {
			return "", errors.New("当前工作区的 Antigravity 没有返回可用的 Gemini 型号，未发送任务")
		}
		label = "Gemini · " + model + " (Antigravity)"
	}
	// Approval is single use. No chat has been created at this point.
	if t.confirm == nil || t.confirm(ctx, approval{Target: label, Directory: t.dir, Task: task}) != permitOnce || ctx.Err() != nil {
		return "", errDecline
	}
	if current, ok := t.origin(ctx); !ok || current != workspace {
		return "", errOrigin
	}
	args := []string{"agent", "launch", "--agent", agent, "--worktree", "id:" + workspace, "--surface", "chat"}
	if target == "gemini" {
		args = append(args, "--model", model)
	}
	var start struct {
		WorktreeId string
		Outcome    struct{ Kind, SessionId string }
	}
	// Never put a prompt in launch. A fallback terminal must receive no data.
	if !t.query(ctx, &start, args...) || start.Outcome.Kind != "structured" || start.WorktreeId != workspace {
		return "", errLaunch
	}
	id := start.Outcome.SessionId
	if !sessionID.MatchString(id) || id == t.id {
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
