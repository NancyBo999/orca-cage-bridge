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

const noFilesPrompt = "You are Claude in an Orca chat with file tools disabled. The working directory is only a launch location, not the user's project. Ignore it and any previous directory grants. Use only the conversation and inline content. No local file, command, project, plugin or memory access. Never claim a file was inspected or changed. For file tasks ask the user to click the optional 选择项目 button in the bottom status bar of this chat and choose their Cage-shared folder. If there is no button, they can send 选项目 on its own line instead. If the folder is missing they must share it in Cage first. You may use the explicitly provided Orca team tools with user approval."

func (v invocation) chatOnly() invocation { return v.restrictedMode(false) }

// Never inherit an old project's hooks, settings or external tools. For a
// user-selected project keep the original plan mode and explicit denials.
func (v invocation) restrictedMode(files bool) invocation {
	args := make([]string, 0, len(v.args)+12)
	settings := map[string]any{}
	for i := 0; i < len(v.args); i++ {
		switch v.args[i] {
		case "--setting-sources", "--tools":
			i++
		case "--settings":
			i++
			_ = json.Unmarshal([]byte(v.args[i]), &settings) // validated by parseLaunch
		case "--restricted", "--strict-mcp-config", "--disable-slash-commands":
		case "--system-prompt", "--permission-mode":
			if files {
				args = append(args, v.args[i], v.args[i+1])
			}
			i++
		default:
			args = append(args, v.args[i])
		}
	}
	settings["disableAllHooks"] = true
	settings["autoMemoryEnabled"] = false
	settings["claudeMdExcludes"] = []string{"**/*"}
	tools := "Read,Glob,Grep,Edit,Write"
	v.kind = "selected-files"
	if !files {
		tools, v.kind = "", "chat-only"
		settings["permissions"] = map[string]any{"deny": []string{"Read(//**)", "Edit(//**)", "Write(//**)"}}
		args = append(args, "--permission-mode", "default", "--system-prompt", noFilesPrompt)
	}
	raw, _ := json.Marshal(settings)
	v.args = append(args, "--tools", tools, "--restricted", "--disable-slash-commands", "--strict-mcp-config", "--setting-sources", "", "--settings", string(raw))
	return v
}

func (v invocation) relaunch(files, resume bool) invocation {
	v = v.restrictedMode(files)
	if resume {
		if i := slices.Index(v.args, "--session-id"); i >= 0 {
			v.args[i] = "--resume"
		}
	}
	v.args = append(v.args, "--system-prompt-snapshot", "off")
	return v
}
