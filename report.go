package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
)

// Text is only a hint. Resolve the owner and worktree on the local host
// before approving the handoff, after the dialog and before the final report.
type dispatch struct {
	task, id string
	sender   sender
}
type sender struct{ id, agent, workspace string }

var dispatchPair = regexp.MustCompile(`--task-id (task_[a-zA-Z0-9_-]{6,80}) --dispatch-id (ctx_[a-zA-Z0-9_-]{6,80})`)
var errReportRefused = errors.New("未能验证同一工作区内的有效 Orca 委派，无法提交报告。请直接在聊天中说明结果，不要自动重试")
var errInbound = errors.New("这次 Orca 委派未获单次确认或无法核验，任务没有交给 Claude。请在 Orca 查看任务状态")

func (l *sessionWire) admitWorker(raw json.RawMessage, stopped func() bool) error {
	if l.team == nil || l.team.id == "" || !bytes.Contains(raw, []byte("dispatched worker")) {
		return nil
	}
	var m fields
	if json.Unmarshal(raw, &m) != nil || m.text("role") != "user" {
		return nil
	}
	text := m.text("content")
	hasOther := false
	if text == "" {
		var blocks []fields
		if json.Unmarshal(m["content"], &blocks) != nil {
			return nil
		}
		var b strings.Builder
		for _, f := range blocks {
			if f.text("type") != "text" {
				hasOther = true
				continue
			}
			b.WriteString(f.text("text"))
			b.WriteByte('\n')
		}
		text = b.String()
	}
	intro, spec, ok := strings.Cut(text, "=== TASK ===")
	if !ok || !strings.Contains(intro, "You are a dispatched worker.") ||
		!strings.Contains(intro, "Your Orca session ID is: orca_session_id:"+l.team.id) {
		return nil // ordinary conversation, including handoff history from another session
	}
	if l.selected {
		return errInbound
	}
	spec = strings.Trim(spec, "\n")
	pairs := dispatchPair.FindAllStringSubmatch(intro, -1)
	if len(pairs) == 0 || hasOther || !visibleText(spec, 32000) || !safeTask(l.team.dir) || strings.Contains(l.team.dir, "\n") {
		return errInbound
	}
	d := dispatch{task: pairs[0][1], id: pairs[0][2]}
	if l.controls.wasDeclined(d.id) {
		return errInbound
	}
	for _, p := range pairs[1:] {
		if p[1] != d.task || p[2] != d.id {
			return errInbound
		}
	}
	l.mu.Lock()
	used := l.pending.id != "" || l.settled == d.id
	l.mu.Unlock()
	if used || l.team.confirm == nil || l.ctx.Err() != nil || (stopped != nil && stopped()) {
		return errInbound
	}
	who, ok := l.team.dispatchOwner(l.ctx, d, true)
	if !ok {
		return errInbound
	}
	label := map[string]string{"codex": "Codex", "antigravity": "Antigravity", "claude": "Claude"}[who.agent]
	if label == "" || (stopped != nil && stopped()) {
		return errInbound
	}
	ask := approval{Target: label, Directory: l.team.dir, Task: spec, Incoming: true, Limited: l.limited}
	review := l.team.confirm(l.ctx, ask)
	if l.ctx.Err() != nil {
		return errInbound
	}
	verified, ok := l.team.dispatchOwner(l.ctx, d, true)
	if !ok || verified != who || l.ctx.Err() != nil {
		return errInbound
	}
	d.sender = who
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.pending.id != "" || l.settled == d.id {
		return errInbound
	}
	if stopped != nil && stopped() {
		// A late dialog result must neither release the task nor send a notice.
		review = cancelTask
	}
	if review != permitOnce {
		l.settled = d.id
		return &workerRefusal{d, review == declineWithNotice}
	}
	l.pending = d
	return nil
}

func (t *team) dispatchOwner(ctx context.Context, d dispatch, receiving bool) (sender, bool) {
	var meta struct {
		Dispatch struct {
			ID, Status string
			Task       string `json:"task_id"`
			Worker     string `json:"assignee_orca_session_id"`
			Owner      string `json:"creator_orca_session_id"`
			Scope      string `json:"host_scope"`
		}
	}
	if !t.query(ctx, &meta, "orchestration", "dispatch-show", "--task", d.task) {
		return sender{}, false
	}
	a := meta.Dispatch
	var scope struct{ Kind, HostId string }
	// The host is waiting for the first Claude input acknowledgement.
	// It can still be pending here, but never when delivering worker_done.
	active := a.Status == "dispatched" || (receiving && a.Status == "pending")
	if a.ID != d.id || a.Task != d.task || a.Worker != t.id || !sessionID.MatchString(a.Owner) || a.Owner == t.id || !active ||
		json.Unmarshal([]byte(a.Scope), &scope) != nil || scope.Kind != "local" || scope.HostId != "local" {
		return sender{}, false
	}
	workspace, ok := t.origin(ctx)
	var from struct {
		Places []struct{ Kind, Agent, HostId, WorktreeId, OrcaSessionId string }
	}
	if !ok || !t.query(ctx, &from, "agent", "show", "orca_session_id:"+a.Owner) || len(from.Places) != 1 {
		return sender{}, false
	}
	p := from.Places[0]
	if p.OrcaSessionId != a.Owner || p.Kind != "chat" || p.HostId != "local" || p.WorktreeId != workspace {
		return sender{}, false
	}
	return sender{id: a.Owner, agent: p.Agent, workspace: workspace}, true
}

func (l *sessionWire) report(ctx context.Context, outcome, summary string) (string, error) {
	if (outcome != "succeeded" && outcome != "failed") || !safeTask(summary) {
		return "", errReportRefused
	}
	l.mu.Lock()
	d := l.pending
	l.mu.Unlock()
	t := l.team
	if d.id == "" || t == nil {
		return "", errReportRefused
	}
	who, ok := t.dispatchOwner(ctx, d, false)
	if !ok || d.sender != who {
		return "", errReportRefused
	}
	// Consume before sending. An unknown receipt is not a reason to repeat a
	// terminal worker_done, even if the provider retries the tool call.
	l.mu.Lock()
	if l.pending != d || l.settled == d.id {
		l.mu.Unlock()
		return "", errReportRefused
	}
	l.pending = dispatch{}
	l.settled = d.id
	l.mu.Unlock()
	return t.finishWorker(ctx, d, outcome, summary, "Claude")
}

func (t *team) finishWorker(ctx context.Context, d dispatch, outcome, summary, author string) (string, error) {
	if _, err := t.call(ctx, summary, "orchestration", "send", "--type", "worker_done", "--subject", author+" · "+outcome,
		"--task-id", d.task, "--dispatch-id", d.id, "--outcome", outcome, "--body-file", "-"); err != nil {
		return "", errors.New("汇报回执不确定，请在 Orca 检查任务，勿重复发送")
	}
	return "Orca 已接收报告，任务结束。", nil
}
