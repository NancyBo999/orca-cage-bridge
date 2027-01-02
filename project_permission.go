package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Screen the permission requests that Claude Code sends to Orca. This is
// extra protection against a stale absolute path in the conversation. Cage
// and Claude Code still govern filesystem access, including automatic reads.
func currentFileRequest(root, tool string, raw json.RawMessage) bool {
	var input fields
	if json.Unmarshal(raw, &input) != nil || input == nil {
		return false
	}
	var name string
	switch tool {
	case "Read", "Edit", "Write":
		name = input.text("file_path")
	case "Grep", "Glob":
		name = input.text("path")
		if input["path"] == nil {
			name = "."
		}
		if tool == "Glob" {
			pattern := input.text("pattern")
			if filepath.IsAbs(pattern) || parentComponent(pattern) {
				return false
			}
		}
	default:
		return false
	}
	if name == "" || strings.HasPrefix(name, "~") || parentComponent(name) || strings.ContainsAny(name, "\x00\n\r") {
		return false
	}
	if !filepath.IsAbs(name) {
		name = filepath.Join(root, name)
	}
	name = filepath.Clean(name)
	if !inside(root, name) {
		return false
	}
	// A new file can have missing parents. Only inspect components inside
	// the selected root. Require a direct path for symlinks.
	dir := root
	for _, part := range strings.Split(strings.TrimPrefix(name, root), "/") {
		if part == "" {
			continue
		}
		if strings.EqualFold(part, ".git") {
			return false
		}
		dir = filepath.Join(dir, part)
		st, err := os.Lstat(dir)
		if errors.Is(err, os.ErrNotExist) {
			return true
		}
		if err != nil || st.Mode()&os.ModeSymlink != 0 {
			return false
		}
	}
	return true
}

func parentComponent(name string) bool {
	return strings.Contains("/"+name+"/", "/../")
}

func (w *sessionWire) refuseProjectTool(id string) error {
	response := map[string]string{"behavior": "deny", "message": "当前选择仅可操作所选项目中的直接文件路径。请核对实际项目，不要重试旧路径。"}
	raw, err := json.Marshal(map[string]any{"type": "control_response", "response": map[string]any{"subtype": "success", "request_id": id, "response": response}})
	if err != nil {
		return errFrame
	}
	return w.guest.send(raw)
}
