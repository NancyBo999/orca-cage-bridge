package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"
)

// A replacement guest gets a new initialization and only acknowledged
// preferences. Never replay a user turn, tool choice, grant, or hook.
type chatControls struct {
	mu       sync.Mutex
	pending  map[string]fields
	prefs    map[string]fields
	waiting  string
	ack      chan bool
	busy     bool
	declined map[string]bool
}

// A confirmed refusal releases the picker, but the dispatch must still be
// rejected if replayed after a change of guest. No task content is stored.
func (c *chatControls) rememberDecline(id string) {
	if c == nil || id == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.declined == nil {
		c.declined = make(map[string]bool)
	}
	c.declined[id] = true
}

func (c *chatControls) wasDeclined(id string) bool {
	if c == nil || id == "" {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.declined[id]
}

var errRestore = errors.New("切换后的 Claude 未能恢复对话或设置，任务未发送。请检查 Cage 和 Claude Code 版本")
var restoreOrder = []string{"initialize", "set_model", "set_permission_mode", "set_max_thinking_tokens", "apply_flag_settings", "set_prompt_suggestions_paused"}

func (c *chatControls) track(raw []byte) {
	// Use the same allowlist as the first delivery, before adding any
	// per-directory system prompt or SDK server.
	safe, err := filterLine(raw, false)
	if err != nil {
		return
	}
	var f, req fields
	if json.Unmarshal(safe, &f) != nil || f.text("type") != "control_request" || json.Unmarshal(f["request"], &req) != nil {
		return
	}
	switch req.text("subtype") {
	case "initialize", "set_model", "set_permission_mode", "set_max_thinking_tokens", "apply_flag_settings", "set_prompt_suggestions_paused":
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.pending == nil {
			c.pending = map[string]fields{}
		}
		c.pending[f.text("request_id")] = req
	}
}

// Observe control responses on the output goroutine. Only a response to
// a private bootstrap request is consumed here.
func (c *chatControls) observe(line []byte, sid string) bool {
	if !bytes.Contains(line, []byte(`"control_response"`)) && !bytes.Contains(line, []byte(`"result"`)) {
		return false
	}
	var f struct {
		Type     string
		Session  string `json:"session_id"`
		Response struct {
			ID      string `json:"request_id"`
			Subtype string
		}
	}
	if json.Unmarshal(line, &f) != nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if f.Type == "result" && f.Session == sid {
		c.busy = false
	}
	if f.Type != "control_response" || f.Response.ID == "" {
		return false
	}
	id, ok := f.Response.ID, f.Response.Subtype == "success"
	if id == c.waiting {
		c.ack <- ok
		c.waiting = ""
		return true
	}
	req, found := c.pending[id]
	if !found {
		return false
	}
	delete(c.pending, id)
	if !ok {
		return false
	}
	if c.prefs == nil {
		c.prefs = map[string]fields{}
	}
	key := req.text("subtype")
	if old := c.prefs[key]; key == "apply_flag_settings" && old != nil {
		var settings fields
		_ = json.Unmarshal(old["settings"], &settings)
		_ = json.Unmarshal(req["settings"], &settings)
		req["settings"], _ = json.Marshal(settings)
	}
	c.prefs[key] = req
	return false
}

func (c *chatControls) ready() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return !c.busy && len(c.pending) == 0 && c.prefs["initialize"] != nil
}

func (c *chatControls) submitted() {
	c.mu.Lock()
	c.busy = true
	c.mu.Unlock()
}

// Complete every control handshake before releasing the held user task.
func (c *chatControls) restore(w *sessionWire) error {
	ctx, cancel := context.WithTimeout(w.ctx, 20*time.Second)
	defer cancel()
	for _, key := range restoreOrder {
		c.mu.Lock()
		req := c.prefs[key]
		c.mu.Unlock()
		if req == nil {
			continue
		}
		id := newMessageID()
		if id == "" {
			return errRestore
		}
		ack := make(chan bool, 1)
		c.mu.Lock()
		c.waiting, c.ack = id, ack
		c.mu.Unlock()
		request, _ := json.Marshal(map[string]any{"type": "control_request", "request_id": id, "request": req})
		line, err := filterSessionLine(request, false, w)
		if err != nil || line == nil || w.guest.send(line) != nil {
			return errRestore
		}
		select {
		case ok := <-ack:
			if !ok {
				return errRestore
			}
		case <-ctx.Done():
			return errRestore
		}
	}
	return nil
}
