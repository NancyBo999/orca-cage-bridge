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
	resume   bool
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
}

var errRotate = errors.New("切换 Claude 工作目录")

func (b bridge) projectChat(parent context.Context, dir string, launch, base invocation, marks chatMarkers) (int, error) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	input := make(chan incomingFrame, 1)
	p := &projectSession{bridge: b, base: base, marks: marks, in: input, resume: slices.Contains(base.args, "--resume")}
	// A single scanner owns buffered data for the full lifetime of the SDK.
	go func() {
		defer close(input)
		err := scanInput(b.in, func(raw []byte) error {
			// Observe Stop even while a target is being verified or started.
			if interrupted(raw) {
				p.stops.Add(1)
			}
			frame := incomingFrame{slices.Clone(raw), p.stops.Load()}
			select {
			case input <- frame:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
		if errors.Is(err, errFrame) {
			select {
			case input <- incomingFrame{}:
			case <-ctx.Done():
			}
		}
	}()
	for {
		code, err := b.relayOnce(ctx, dir, launch, p)
		if !errors.Is(err, errRotate) {
			return code, err
		}
		if ctx.Err() != nil {
			return 130, nil
		}
		if p.marks.detached != "" && !p.marks.detached.set() {
			return 77, errPickChanged
		}
		p.selected = p.change.scope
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
	if p.selected != nil {
		if err := p.bridge.confirmScope(w.ctx, *p.selected); err != nil {
			return err
		}
	}
	if epoch != p.stops.Load() {
		return localProjectReply(w.sdk, m, "已停止，本次任务未发送。"+w.projectStatus())
	}
	if p.history != "" {
		line, err := userWithContext(m, p.history, "")
		if err != nil {
			return err
		}
		raw = line
		p.history = ""
	}
	if !p.resume && p.marks.local.exists() {
		if err := os.Remove(string(p.marks.local)); err != nil {
			return errRestore
		}
	}
	p.controls.submitted()
	if err := w.forward(raw, false); err != nil {
		return err
	}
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
	if next.task == "" {
		return localProjectReply(w.sdk, next.message, w.projectStatus())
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
	return w.active == "" && w.pending.id == "" && w.settled == ""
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
			if result.err == nil && p.stops.Load() != pending.epoch {
				result.err = errPickCancelled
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
			raw := user.line
			if !more {
				return nil
			}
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
			if !ok && !cmd.blocked {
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
			if cmd.blocked {
				if err := localProjectReply(w.sdk, m, "附件与任务均未发送。先单独发送「选项目」，选定后再附上文件。"); err != nil {
					return err
				}
				continue
			}
			if cmd.action == "当前项目" || cmd.action == "退出项目" && w.limited {
				if err := localProjectReply(w.sdk, m, w.projectStatus()); err != nil {
					return err
				}
				continue
			}
			if !p.controls.ready() || !w.canChoose() || slices.Contains(p.base.args, "--fork-session") || slices.Contains(p.base.args, "--no-session-persistence") || slices.Contains(p.base.args, "--tools") {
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
