package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"sync/atomic"
)

// The SDK, Orca tab and Claude session ID stay fixed. Only a completed,
// idle guest is replaceable. Commands and handoff text live in memory.
type projectSession struct {
	bridge   bridge
	base     invocation
	controls chatControls
	in       <-chan incomingFrame
	stops    atomic.Uint64
	queued   atomic.Int64
	resume   bool
	detached bool
	offered  bool
	bound    *projectScope
	marks    chatMarkers
	history  string
	selected *projectScope
	change   *projectChange
}

type incomingFrame struct {
	line  []byte
	epoch uint64
}

func interrupted(raw []byte) bool {
	if !bytes.Contains(raw, []byte(`"interrupt"`)) {
		return false
	}
	var cmd struct {
		Type    string
		Request struct{ Subtype string }
	}
	return json.Unmarshal(raw, &cmd) == nil && cmd.Type == "control_request" && cmd.Request.Subtype == "interrupt"
}

type projectChange struct {
	epoch   uint64
	message fields
	task    string
	scope   *projectScope // nil means detach
	follow  bool
	raw     []byte // exact held turn for first-use attachment
}

var errRotate = errors.New("切换 Claude 工作目录")
var errBacklog = errors.New("待处理的聊天消息过多，已停止这次连接。请核对项目和任务状态，确认是否需要重发")

const maxPendingFrames = 256

func (b bridge) projectChat(parent context.Context, dir string, launch, base invocation, marks chatMarkers) (int, error) {
	ctx, cancel := context.WithCancelCause(parent)
	defer cancel(nil)
	input := make(chan incomingFrame, maxPendingFrames)
	p := &projectSession{bridge: b, base: base, marks: marks, in: input, resume: slices.Contains(base.args, "--resume")}
	p.detached = launch.kind == "chat-only" && marks.detached.exists()
	// A single scanner owns buffered data for the full lifetime of the SDK.
	go func() {
		defer close(input)
		err := scanInput(b.in, func(raw []byte) error {
			// Do not stall behind heartbeats while a new guest is booting:
			// Stop can be the next frame. Bound both bytes and count. If we
			// cannot keep up, fail closed before releasing a pending task.
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if interrupted(raw) {
				p.stops.Add(1)
			}
			if p.queued.Add(int64(len(raw))) > maxFrame {
				return errBacklog
			}
			select {
			case input <- incomingFrame{slices.Clone(raw), p.stops.Load()}:
				return nil
			default:
				return errBacklog
			}
		})
		if err == errFrame || err == errBacklog {
			p.stops.Add(1)
			cancel(err)
		}
	}()
	for {
		code, err := b.relayOnce(ctx, dir, launch, p)
		if cause := context.Cause(ctx); cause == errFrame || cause == errBacklog {
			return 65, cause
		}
		if !errors.Is(err, errRotate) {
			return code, err
		}
		if ctx.Err() != nil {
			return 130, nil
		}
		if p.change.follow {
			// Relaunch the original workspace only after a successful local
			// verification. Never use the old project as a fallback.
			scope := p.change.scope
			if scope == nil || !b.sameWorkspace(ctx, *scope) {
				return 77, errPickChanged
			}
			s, err := b.status(ctx)
			if err != nil {
				return 77, err
			}
			// Losing the Git pointer while rotating must never enable a shell.
			b.fileView = scope.linked != ""
			if _, err = s.authorized(scope.dir); b.fileView != errors.Is(err, errGit) {
				return 77, errPickChanged
			}
			dir, err = b.verify(ctx, s, false)
			if err != nil || dir != scope.dir || !b.sameWorkspace(ctx, *scope) {
				return 77, errPickChanged
			}
			launch = base.resumeInWorkspace(p.resume, b.fileView)
			if p.marks.detached.exists() {
				if err := os.Remove(string(p.marks.detached)); err != nil {
					return 77, errPickChanged
				}
			}
			p.selected, p.detached, p.bound, p.bridge = nil, false, scope, b
			continue
		}
		// A temporary picker choice expires on reconnect. Only an explicit
		// detach should suppress following the native chat on the next launch.
		if p.change.scope == nil && p.marks.detached != "" && !p.marks.detached.set() {
			return 77, errPickChanged
		}
		p.selected = p.change.scope
		p.bound = nil
		p.detached = p.selected == nil
		b.fileView = p.selected != nil
		p.bridge = b
		launch = base.relaunch(p.selected != nil, p.resume)
		if p.selected != nil {
			if err := b.confirmScope(ctx, *p.selected); err != nil {
				return 77, err
			}
			dir = p.selected.dir
		} else {
			s, err := b.status(ctx)
			if err != nil {
				return 77, err
			}
			dir, err = b.verify(ctx, s, true)
			if err != nil {
				return 77, err
			}
		}
	}
}

func (p *projectSession) forward(w *sessionWire, raw []byte, m fields, epoch uint64) error {
	if m.text("type") != "user" {
		return w.forward(raw, false)
	}
	stopped := func() bool { return epoch != p.stops.Load() }
	// An already stopped task is refused below without rechecking its project.
	if w.contextRoot != nil && !stopped() && !w.contextRoot.valid() {
		return errPickChanged
	}
	if p.selected != nil && !stopped() {
		if err := p.bridge.confirmScope(w.ctx, *p.selected); err != nil {
			return err
		}
	}
	if p.bound != nil && !stopped() && !p.bridge.sameWorkspace(w.ctx, *p.bound) {
		return errPickChanged
	}
	if (w.worktree || p.bound != nil) && !stopped() {
		if err := p.bridge.stillShared(w.ctx, w.dir); err != nil {
			return errPickChanged
		}
	}
	if p.history != "" && !stopped() {
		line, err := userWithContext(m, p.history, "")
		if err != nil {
			return err
		}
		raw = line
	}
	if stopped() {
		if !p.resume {
			p.marks.local.set()
		}
		return localProjectReply(w.sdk, m, "已停止，本次任务未发送。"+w.projectStatus())
	}
	// A local refusal completes in the SDK without reaching Claude. Only
	// mark a task busy and consume its handoff after the admission check.
	if err := w.admitUser(m, stopped); err != nil {
		if !p.resume && errors.Is(err, errInbound) {
			p.marks.local.set()
		}
		return w.inputError(raw, err)
	}
	if !p.resume && p.marks.local.exists() {
		if err := os.Remove(string(p.marks.local)); err != nil {
			return errRestore
		}
	}
	p.controls.submitted()
	if err := w.guest.send(raw); err != nil {
		return err
	}
	p.history = ""
	p.resume = true
	return nil
}

func userWithContext(m fields, history, task string) ([]byte, error) {
	var msg fields
	if json.Unmarshal(m["message"], &msg) != nil || msg.text("role") != "user" {
		return nil, errFrame
	}
	if task != "" {
		msg["content"], _ = json.Marshal([]map[string]string{{"type": "text", "text": history + task}})
	} else if text := msg.text("content"); text != "" {
		msg["content"], _ = json.Marshal(history + text)
	} else {
		var parts []fields
		if json.Unmarshal(msg["content"], &parts) != nil || len(parts) == 0 {
			return nil, errFrame
		}
		first, _ := json.Marshal(history)
		if parts[0].text("type") == "text" {
			parts[0]["text"], _ = json.Marshal(history + parts[0].text("text"))
		} else {
			parts = append([]fields{{"type": json.RawMessage(`"text"`), "text": first}}, parts...)
		}
		msg["content"], _ = json.Marshal(parts)
	}
	m["message"], _ = json.Marshal(msg)
	out, err := json.Marshal(m)
	if err != nil || len(out) > maxFrame {
		return nil, errFrame
	}
	return out, nil
}

func (p *projectSession) resumeGuest(w *sessionWire) error {
	next := p.change
	p.change = nil
	if err := p.controls.restore(w); err != nil {
		return err
	}
	if next.raw != nil {
		return p.forward(w, next.raw, next.message, next.epoch)
	}
	if next.task == "" {
		return localProjectReply(w.sdk, next.message, w.projectReceipt())
	}
	line, err := userWithContext(next.message, "", next.task)
	if err != nil {
		return err
	}
	return p.forward(w, line, next.message, next.epoch)
}

func (w *sessionWire) canChoose() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.active == "" && w.pending.id == "" && (w.settled == "" || w.controls.wasDeclined(w.settled))
}

func (p *projectSession) stream(w *sessionWire) error {
	if p.change != nil {
		if err := p.resumeGuest(w); err != nil {
			return err
		}
	}
	type selection struct {
		scope projectScope
		err   error
	}
	var answer <-chan selection
	var pending *projectChange
	var stop context.CancelFunc
	defer func() {
		if stop != nil {
			stop()
		}
	}()
	for {
		select {
		case <-w.ctx.Done():
			return w.ctx.Err()
		case result := <-answer:
			stop()
			answer = nil
			if p.stops.Load() != pending.epoch {
				result.err = errPickCancelled
			}
			if result.err == errChatOnly && pending.raw != nil && w.limited {
				if err := p.forward(w, pending.raw, pending.message, pending.epoch); err != nil {
					return err
				}
				pending = nil
				continue
			}
			if result.err != nil || !p.controls.ready() || !w.canChoose() {
				if result.err == nil {
					result.err = errPickChanged
				}
				if err := localProjectReply(w.sdk, pending.message, result.err.Error()); err != nil {
					return err
				}
				pending = nil
				continue
			}
			pending.scope = &result.scope
			p.change = pending
			return errRotate
		case user, more := <-p.in:
			if !more {
				return nil
			}
			raw := user.line
			p.queued.Add(-int64(len(raw)))
			var m fields
			if raw == nil || json.Unmarshal(raw, &m) != nil {
				return errFrame
			}
			if pending != nil {
				if m.text("type") == "user" {
					return errPickChanged
				}
				if interrupted(raw) {
					stop()
					answer = nil
					if err := localProjectReply(w.sdk, pending.message, errPickCancelled.Error()); err != nil {
						return err
					}
					pending = nil
				}
			}
			cmd, ok := chatCommand(m, w.session)
			auto := !ok && cmd.refusal == "" && p.firstUse(w, m)
			if !ok && cmd.refusal == "" && !auto {
				if err := p.forward(w, raw, m, user.epoch); err != nil {
					return err
				}
				continue
			}
			if !p.resume {
				p.marks.local.set()
			}
			if cmd.history != "" {
				p.history = cmd.history
			}
			if cmd.refusal != "" {
				if err := localProjectReply(w.sdk, m, cmd.refusal); err != nil {
					return err
				}
				continue
			}
			if cmd.action == "当前项目" || cmd.action == "退出项目" && w.limited || cmd.action == followCurrent && !w.limited && !w.selected {
				if cmd.action == "退出项目" {
					p.offered = true
				}
				if err := localProjectReply(w.sdk, m, w.projectReceipt()); err != nil {
					return err
				}
				continue
			}
			if !p.canRotate(w) {
				if err := localProjectReply(w.sdk, m, "当前聊天尚未就绪、仍有任务或工具受限。本次任务未发送。请等待当前回复结束再选项目。"); err != nil {
					return err
				}
				continue
			}
			if cmd.action == "退出项目" {
				p.change = &projectChange{message: m}
				return errRotate
			}
			pending = &projectChange{message: m, task: cmd.task, epoch: user.epoch}
			replies := make(chan selection, 1)
			answer = replies
			ctx, cancel := context.WithCancel(w.ctx)
			stop = cancel
			if auto || cmd.action == followCurrent {
				p.offered = true
				pending.follow = true
				if auto {
					pending.raw = raw
				}
				if user.epoch != p.stops.Load() {
					cancel()
				}
				go func() {
					scope, err := p.bridge.followWorkspace(ctx, auto)
					replies <- selection{scope, err}
				}()
				continue
			}
			current := w.dir
			if w.limited {
				current = ""
			}
			go func() {
				scope, err := p.bridge.chooseProject(ctx, current, cmd.task)
				replies <- selection{scope, err}
			}()
		}
	}
}
