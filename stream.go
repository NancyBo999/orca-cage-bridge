package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
)

var errFrame = errors.New("收到不支持或不安全的 Claude 控制消息，已停止转发")
var catalogRequests = map[string]string{
	"orca-model-discovery":   "list_models",
	"orca-model-settings":    "get_settings",
	"orca-signin-discovery":  "initialize",
	"orca-command-discovery": "initialize",
}

type fields map[string]json.RawMessage

// Orca sends this optional request even on text-only turns when switching a
// chat with previous uploads. A rejected request is recoverable for Orca.
// Nothing from this settings object is applied or relayed to the guest.
type requestDenied struct{ id, reason string }

func (e *requestDenied) Error() string { return e.reason }

func directoryGrantOnly(raw json.RawMessage) bool {
	var settings, permissions fields
	return json.Unmarshal(raw, &settings) == nil && len(settings) == 1 &&
		json.Unmarshal(settings["permissions"], &permissions) == nil && len(permissions) == 2 &&
		permissions["additionalDirectories"] != nil && permissions["allow"] != nil
}

func (f fields) text(key string) string {
	var value string
	if json.Unmarshal(f[key], &value) != nil {
		return ""
	}
	return value
}

// Keep chat text, tool decisions and interrupts byte-for-byte. Rebuild only
// messages that can attach host services or alter the permission boundary.
func filterLine(line []byte, probe bool) ([]byte, error) {
	return filterSessionLine(line, probe, nil)
}
func filterSessionLine(line []byte, probe bool, wire *sessionWire) ([]byte, error) {
	var msg fields
	if json.Unmarshal(line, &msg) != nil {
		return nil, errFrame
	}
	kind := msg.text("type")
	if !probe {
		switch kind {
		case "user":
			if wire != nil {
				if err := wire.admitWorker(msg["message"]); err != nil {
					return nil, err
				}
				if wire.progress != nil {
					wire.progress.submitted()
				}
			}
			return line, nil
		case "control_response", "keep_alive", "control_cancel_request":
			return line, nil
		}
	}
	var req fields
	id := msg.text("request_id")
	if kind != "control_request" || id == "" || json.Unmarshal(msg["request"], &req) != nil {
		return nil, errFrame
	}
	subtype := req.text("subtype")
	if probe {
		// Orca can append host MCP servers after listing slash commands.
		// Never let that optional second frame cross the VM boundary.
		if id == "orca-user-prompts" && subtype == "mcp_set_servers" {
			return nil, nil
		}
		if subtype == "" || catalogRequests[id] != subtype {
			return nil, errFrame
		}
		req = fields{"subtype": req["subtype"]}
	} else {
		if wire != nil && wire.limited && (subtype == "rewind_files" || subtype == "seed_read_state") {
			return nil, &requestDenied{id, "纯聊天模式没有项目文件权限"}
		}
		if wire != nil && wire.progress != nil {
			wire.progress.control(req)
		}
		if wire != nil && subtype == "interrupt" {
			wire.interrupt("")
		}
		switch subtype {
		case "initialize":
			// The SDK's host callbacks and local MCP live outside Cage.
			for _, k := range []string{"hooks", "sdkMcpServers", "sdkMcpServerConfigs", "sdkMcpServerManifests", "mcpServers", "agents"} {
				delete(req, k)
			}
			if wire != nil && wire.team != nil {
				wire.initialize(req)
			}
		case "apply_flag_settings":
			if directoryGrantOnly(req["settings"]) {
				return nil, &requestDenied{id, "Cage 未授权读取 Mac 附件目录，聊天可继续"}
			}
			clean, err := safeSettings(string(req["settings"]))
			if err != nil || clean == "{}" {
				return nil, errFrame
			}
			req = fields{"subtype": req["subtype"], "settings": json.RawMessage(clean)}
		case "set_permission_mode":
			mode, ok := permissionMode(req.text("mode"))
			if !ok {
				return nil, errFrame
			}
			b, _ := json.Marshal(mode)
			req = fields{"subtype": req["subtype"], "mode": b}
		case "interrupt", "set_model", "set_max_thinking_tokens", "get_settings", "get_context_usage", "list_models", "stop_task",
			"set_prompt_suggestions_paused", "rewind_files", "seed_read_state", "mcp_status", "get_session_info", "get_commands",
			"cancel_async_message", "background_tasks", "rename_session":
			return line, nil
		default:
			// Reject newer optional RPCs by ID without interpreting their
			// payload or tearing down unrelated turns.
			if subtype == "" {
				return nil, errFrame
			}
			return nil, &requestDenied{id, "当前桥接不支持此控制请求，未转发给 Cage"}
		}
	}
	return json.Marshal(map[string]any{"type": "control_request", "request_id": id, "request": req})
}
func pump(src io.Reader, dst io.Writer, probe bool) error {
	return forwardInput(src, probe, &sessionWire{guest: &frameWriter{dst: dst}})
}
func forwardInput(src io.Reader, probe bool, wire *sessionWire) error {
	scanner := bufio.NewScanner(src)
	// Orca can send an image and the text in one frame. Bound allocation
	// without the default 64 KiB scanner limit.
	scanner.Buffer(make([]byte, 64*1024), maxFrame)
	for scanner.Scan() {
		if len(scanner.Bytes()) == 0 {
			continue
		}
		line, err := filterSessionLine(scanner.Bytes(), probe, wire)
		if err != nil {
			var refused *workerRefusal
			if wire.sdk != nil && errors.As(err, &refused) {
				if err := wire.localRefusal(scanner.Bytes(), refused); err != nil {
					return err
				}
				continue
			}
			var denied *requestDenied
			if wire.sdk != nil && errors.As(err, &denied) {
				if err := wire.sdk.reply(denied.id, denied.Error()); err != nil {
					return err
				}
				continue
			}
			return err
		}
		if line == nil {
			continue
		}
		if err := wire.guest.send(line); err != nil {
			return err
		}
	}
	if scanner.Err() != nil {
		return errFrame
	}
	return nil
}
