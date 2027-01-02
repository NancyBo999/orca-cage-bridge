package main

import (
	"encoding/json"
	"fmt"
	"sync"
)

// The input reader can close an open block on Stop or a display change.
// No lock is held across a pipe write. No prompts or summaries are saved.
type thinkingProgress struct {
	session         string
	limited         bool
	worktree        bool
	project         string
	mu              sync.Mutex
	stopped, hidden bool
	message         bool
	user            string
	open            bool
	index           int
	last            int
	fromSystem      bool
	partial         int
}

func (p *thinkingProgress) submitted() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stopped = false
}

func (p *thinkingProgress) control(req fields) {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch req.text("subtype") {
	case "interrupt":
		p.stopped = true
	case "set_max_thinking_tokens":
		if _, ok := req["thinking_display"]; !ok {
			return
		}
		display := req.text("thinking_display")
		p.hidden = display != "summarized" && display != "highlights"
	default:
		return
	}
	p.message, p.open = false, false
}

// A progress delta targets an existing, empty thinking block in the native
// display only. Orca starts its own clock, coalesces deltas by block and
// reconciles the row with the original signed summary. Never create an
// assistant message, change the signed block, or write to the guest.
func (p *thinkingProgress) note(text string) []byte {
	uuid := newMessageID()
	if uuid == "" {
		return nil
	}
	data, _ := json.Marshal(map[string]any{
		"type": "stream_event", "session_id": p.session, "uuid": uuid, "parent_tool_use_id": nil,
		"event": map[string]any{"type": "content_block_delta", "index": p.index,
			"delta": map[string]string{"type": "thinking_delta", "thinking": text}},
	})
	return data
}

type progressFrame struct {
	Type, Subtype string
	Session       string          `json:"session_id"`
	Parent        json.RawMessage `json:"parent_tool_use_id"`
	User          string          `json:"user_message_uuid"`
	Tokens        int             `json:"estimated_tokens"`
	Event         struct {
		Type    string
		Message struct{ ID string }
		Index   *int
		Block   struct {
			Type     string
			Thinking *string
		} `json:"content_block"`
		Delta struct {
			Type, Thinking string
			Tokens         int `json:"estimated_tokens"`
		}
	}
}

// The bool orders a separator *before* the first real summary chunk. All
// other display updates follow the corresponding event, with no timers.
func (p *thinkingProgress) observe(line []byte) ([]byte, bool) {
	var f progressFrame
	// Large results, unsupported frames and incomplete streams must not
	// hold up transport or keep a stale progress block alive.
	if len(line) > 64<<10 || json.Unmarshal(line, &f) != nil {
		p.mu.Lock()
		p.message, p.open = false, false
		p.mu.Unlock()
		return nil, false
	}
	if f.Session != p.session || (len(f.Parent) > 0 && string(f.Parent) != "null") {
		return nil, false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.stopped || p.hidden {
		return nil, false
	}
	e := f.Event
	switch f.Type {
	case "result":
		p.message, p.open = false, false
	case "assistant":
		p.open = false
	case "system":
		switch f.Subtype {
		case "api_retry", "init", "compact_boundary":
			p.message, p.open = false, false
		case "thinking_tokens":
			// Claude Code's estimated_tokens is cumulative within a block.
			// Do not also add the partial stream's estimated_tokens deltas.
			if !p.open || f.User != p.user || f.Tokens <= 0 || f.Tokens > maxEstimate {
				break
			}
			p.fromSystem = true
			return p.milestone(f.Tokens), false
		}
	case "stream_event":
		switch e.Type {
		case "message_start":
			p.message, p.user, p.open = e.Message.ID != "", f.User, false
		case "message_stop":
			p.message, p.open = false, false
		case "content_block_start":
			p.open = false
			if !p.message || e.Index == nil || *e.Index < 0 || e.Block.Type != "thinking" || e.Block.Thinking == nil || *e.Block.Thinking != "" {
				break
			}
			p.open, p.index, p.last = true, *e.Index, 0
			p.fromSystem, p.partial = false, 0
			scope := "共享项目"
			if p.limited {
				scope = "纯聊天，发「使用当前项目」可连接本目录，「选择项目」可临时换目录"
			} else if p.worktree {
				scope = "当前项目 " + projectName(p.project) + " · Git 和命令留在 Mac"
			} else if p.project != "" {
				scope = "已选项目 " + projectName(p.project)
			}
			return p.note("**Cage 桥接** · Claude 已开始思考 · " + scope + "\n\n"), false
		case "content_block_delta":
			if !p.open || e.Index == nil || *e.Index != p.index {
				break
			}
			if e.Delta.Type != "thinking_delta" {
				p.open = false
				break
			}
			if e.Delta.Thinking != "" {
				p.open = false
				if p.last > 0 {
					return p.note("\n\n"), true
				}
			} else if !p.fromSystem && e.Delta.Tokens > 0 && e.Delta.Tokens <= maxEstimate-p.partial {
				// When there is no running total, raw deltas are increments.
				p.partial += e.Delta.Tokens
				return p.milestone(p.partial), false
			}
		case "content_block_stop":
			p.open = false
		}
	}
	return nil, false
}

const maxEstimate = 10_000_000

// Limit growth in long turns. Samples are milestones, not billed usage.
func (p *thinkingProgress) milestone(total int) []byte {
	if p.last > 0 && total-p.last < max(512, p.last/2) {
		return nil
	}
	prefix := " → "
	if p.last == 0 {
		prefix = "本段思考量（估算 token）　"
	}
	p.last = total
	return p.note(fmt.Sprintf("%s%d", prefix, total))
}
