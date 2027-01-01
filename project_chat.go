package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
)

// Only the current user text can invoke a local action. Ignore earlier turns,
// tool results, replay frames, inline uploads and partial/mismatched sessions.
type projectCommand struct {
	action  string
	task    string
	history string
	blocked bool
}

const handoffStart = "[Conversation context carried over from an earlier agent in this chat."
const handoffEnd = "[End of prior conversation context. Respond to the user’s message below.]"

func chatCommand(frame fields, session string) (projectCommand, bool) {
	if session == "" || frame.text("type") != "user" || frame.text("session_id") != session || !sessionID.MatchString(frame.text("uuid")) ||
		frame["isReplay"] != nil && string(frame["isReplay"]) != "false" ||
		frame["parent_tool_use_id"] != nil && string(frame["parent_tool_use_id"]) != "null" {
		return projectCommand{}, false
	}
	var m fields
	if json.Unmarshal(frame["message"], &m) != nil || m.text("role") != "user" {
		return projectCommand{}, false
	}
	if body := m.text("content"); body != "" {
		return projectText(body)
	}
	var parts []fields
	if json.Unmarshal(m["content"], &parts) != nil {
		return projectCommand{}, false
	}
	for _, part := range parts {
		if part.text("type") != "text" {
			continue
		}
		if cmd, ok := projectText(part.text("text")); ok {
			// No hidden blocks behind the preview, and no accidental delivery
			// of a combined task to the previous project.
			cmd.blocked = len(parts) != 1
			return cmd, !cmd.blocked
		}
	}
	return projectCommand{}, false
}

func projectText(body string) (projectCommand, bool) {
	cmd := projectCommand{}
	if strings.HasPrefix(body, handoffStart) {
		k := strings.LastIndex(body, handoffEnd)
		if k < 0 {
			return projectCommand{}, false
		}
		k += len(handoffEnd)
		cmd.history, body = body[:k]+"\n\n", body[k:]
	}
	head, task, _ := strings.Cut(strings.TrimSpace(body), "\n")
	switch strings.TrimSpace(head) {
	case "当前项目", "退出项目":
		if task != "" {
			return projectCommand{}, false
		}
		cmd.action = strings.TrimSpace(head)
	case "选项目", "选择项目", "切换项目":
		cmd.action = "选项目"
		cmd.task = strings.TrimSpace(task)
	default:
		return projectCommand{}, false
	}
	return cmd, true
}

func (w *sessionWire) projectStatus() string {
	if w.limited {
		return "当前为纯聊天，Claude 没有文件工具。发送「选项目」可在这里选择 Cage 已共享的目录。"
	}
	scope := "当前工作区"
	if w.selected {
		scope = "已选项目"
	}
	return scope + " " + projectName(w.dir) + "\n\n" + literalFence(w.dir, 3) + "\n" + w.dir + "\n" + literalFence(w.dir, 3) + "\n\n发送「选项目」切换，发送「退出项目」回到纯聊天。断开后请重新核对项目。"
}

// Keep paths literal, including names containing Markdown punctuation.
func literalFence(value string, size int) string {
	marker := strings.Repeat("`", size)
	for strings.Contains(value, marker) {
		marker += "`"
	}
	return marker
}
func projectName(dir string) string {
	name := filepath.Base(dir)
	fence := literalFence(name, 1)
	return fence + " " + name + " " + fence
}

// Finish a bridge-only command in the local SDK. Nothing is sent to Claude.
func localProjectReply(w *frameWriter, m fields, message string) error {
	id := m.text("session_id")
	m["isReplay"] = json.RawMessage("true")
	text := "**Cage 桥接** · " + message
	usage := map[string]int{"input_tokens": 0, "output_tokens": 0, "cache_read_input_tokens": 0, "cache_creation_input_tokens": 0}
	assistant := map[string]any{
		"type": "assistant", "uuid": newMessageID(), "session_id": id, "parent_tool_use_id": nil,
		"message": map[string]any{"id": "msg_" + newMessageID(), "type": "message", "role": "assistant", "model": "orca-cage-bridge",
			"content": []map[string]string{{"type": "text", "text": text}}, "stop_reason": "end_turn", "stop_sequence": nil, "usage": usage},
	}
	end := map[string]any{"type": "result", "uuid": newMessageID(), "session_id": id, "subtype": "success", "is_error": false, "result": text, "num_turns": 0, "total_cost_usd": 0, "duration_ms": 0, "duration_api_ms": 0, "usage": usage, "modelUsage": struct{}{}, "permission_denials": []any{}, "stop_reason": "end_turn"}
	for _, event := range []any{m, assistant, end} {
		line, err := json.Marshal(event)
		if err != nil {
			return errFrame
		}
		if err := w.send(line); err != nil {
			return err
		}
	}
	return nil
}
