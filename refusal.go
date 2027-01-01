package main

import (
	"context"
	"encoding/json"
	"time"
)

// Refusal never exposes a pending worker to the guest. Only an explicit
// "decline and report" permits accepting the input for a local failure report.
type workerRefusal struct {
	dispatch dispatch
	notify   bool
}

func (*workerRefusal) Error() string { return errInbound.Error() }
func (*workerRefusal) Unwrap() error { return errInbound }

const refusalSummary = "Orca Cage Bridge 未获本次委派许可。未将任务交给 Claude，请勿自动重试。"

func (l *sessionWire) localRefusal(line []byte, r *workerRefusal) error {
	var m fields
	if json.Unmarshal(line, &m) != nil || m.text("type") != "user" {
		return errInbound
	}
	reason := "本次委派未获允许，任务没有交给 Claude。未回报发起方，原任务可能需要由发起方手动结束。"
	if r.notify {
		m["isReplay"] = json.RawMessage("true")
		receipt, err := json.Marshal(m)
		if err != nil {
			return errInbound
		}
		if err := l.sdk.send(receipt); err != nil {
			return err
		}
		reason = "已拒绝本次委派，未交给 Claude。无法确认回报结果，请检查 Orca 的任务状态。"
		if l.notifyRefusal(r.dispatch) {
			l.controls.rememberDecline(r.dispatch.id)
			reason = "已拒绝本次委派，未交给 Claude。Orca 已接收发给原发起方的拒绝通知。"
		}
	}
	reply, err := json.Marshal(map[string]any{
		"type": "result", "subtype": "error_during_execution", "is_error": true,
		"session_id": m.text("session_id"), "num_turns": 0, "total_cost_usd": 0, "duration_ms": 0, "duration_api_ms": 0,
		"usage":      map[string]int{"input_tokens": 0, "output_tokens": 0},
		"modelUsage": struct{}{}, "permission_denials": []any{}, "errors": []string{reason},
	})
	if err != nil {
		return errInbound
	}
	if err := l.sdk.send(reply); err != nil {
		return err
	}
	// A silent cancellation must not acknowledge the worker request. Doing
	// so can cause the host to escalate a stopped worker to the coordinator.
	if !r.notify {
		return errInbound
	}
	return nil
}

// Opt-in only. The host advances pending to dispatched once the local input
// receipt reaches its journal. Only poll ownership, never repeat a send.
func (l *sessionWire) notifyRefusal(d dispatch) bool {
	ctx, cancel := context.WithTimeout(l.ctx, 6*time.Second)
	defer cancel()
	for i := 0; i < 4; i++ {
		if who, ok := l.team.dispatchOwner(ctx, d, false); ok {
			if who != d.sender || ctx.Err() != nil {
				return false
			}
			_, err := l.team.finishWorker(ctx, d, "failed", refusalSummary, "Orca Cage Bridge")
			return err == nil
		}
		select {
		case <-time.After(120 * time.Millisecond):
		case <-ctx.Done():
			return false
		}
	}
	return false
}
