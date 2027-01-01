package main

import (
	"encoding/json"
	"slices"
)

// Native structured sessions always include an ID and the stdio permission
// handler. Discovery, terminal clients and arbitrary callers get no fallback.
func (v invocation) nativeSession() bool {
	return slices.Contains(v.args, "--permission-prompt-tool") && (slices.Contains(v.args, "--session-id") || slices.Contains(v.args, "--resume"))
}

const noFilesPrompt = "You are Claude in an Orca chat. The selected Mac project is NOT mounted in Cage. Use only the conversation and inline content. No local file, command, project, plugin, previous workspace or memory access. Never claim a file was inspected or changed. If asked to work with files, explain that the user can share the project in Cage and open a new Claude chat. You may use the explicitly provided Orca team tools with user approval."

func (v invocation) chatOnly() invocation {
	args := []string{}
	settings := map[string]any{}
	for i := 0; i < len(v.args); i++ {
		switch v.args[i] {
		case "--setting-sources", "--tools", "--system-prompt", "--permission-mode":
			i++
		case "--settings":
			i++
			_ = json.Unmarshal([]byte(v.args[i]), &settings) // parseLaunch already validated this value.
		case "--restricted", "--strict-mcp-config", "--disable-slash-commands":
		default:
			args = append(args, v.args[i])
		}
	}
	settings["disableAllHooks"] = true
	settings["autoMemoryEnabled"] = false
	settings["claudeMdExcludes"] = []string{"**/*"}
	settings["permissions"] = map[string]any{"deny": []string{"Read(//**)", "Edit(//**)", "Write(//**)"}}
	clean, _ := json.Marshal(settings)
	args = append(args, "--tools", "", "--restricted", "--disable-slash-commands", "--strict-mcp-config", "--setting-sources", "", "--permission-mode", "default", "--settings", string(clean), "--system-prompt", noFilesPrompt)
	v.kind, v.args = "chat-only", args
	return v
}
