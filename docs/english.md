# Orca Cage Bridge for macOS

[中文首页](../README.md) · [macOS ZIP](https://github.com/NancyBo999/orca-cage-bridge/releases/download/v1.4.0/Orca-Cage-Bridge-1.4.0-macOS.zip) · [npm](https://www.npmjs.com/package/orca-cage-bridge) · [Release notes](https://github.com/NancyBo999/orca-cage-bridge/releases/tag/v1.4.0) · [Security](../SECURITY.md)

**Use the Claude Code session inside your Claude Cage VM from Orca’s native chat.**

## What problem does this solve?

Orca normally starts Claude on the Mac. If you signed in only inside Cage, Orca cannot use that login directly. A second issue comes up when a chat starts outside the folders shared with the VM. Claude can discuss the task but cannot reach the files you want to change.

## How it works

Point Orca’s Claude command at `orca-cage-claude`. The bridge starts Claude Code through Cage and sends replies and file approval requests back to Orca. Your login stays in the VM. Choose a shared project in the same chat to edit files without moving your terminal or Git panel. To run tests through Claude, open that shared folder as your Orca workspace and start a new chat.

## Quick start

- Install [Orca](https://github.com/stablyai/orca) at `/Applications/Orca.app` and [Claude Cage](https://github.com/Lee-xeo/Claude-Cage) at `~/Applications/Cage.app`.
- Start Cage, complete the network checks, sign in to Claude in the VM and select a default account. Share at least one trusted folder in Cage. A dedicated empty folder works for text chat.
- The 1.4.0 bridge and 1.0.1 button were tested on Apple Silicon with Orca 1.4.329, Cage 0.2.9 and Claude Code 2.1.358. The Intel build passed architecture and signature checks. It has yet to run on an Intel Mac. This is an independent community project.

For a first edit without touching a repository, create a new folder on the Mac with the command below and share it in Cage. The command stops if the folder already exists.

```sh
mkdir "$HOME/cage-demo" && printf 'console.log("before")\n' > "$HOME/cage-demo/hello.js"
```

## Install on your Mac

Choose one method. Use a normal account without `sudo`. Both prebuilt options contain the same universal binary with an ad hoc signature and no Apple notarization.

### npm

With Node.js 18 or newer, run the following commands in Terminal.

```sh
npm install -g orca-cage-bridge
orca-cage-bridge verify
orca-cage-bridge install
```

The npm package adds a CLI with no install hooks. `verify` checks the embedded ZIP, architecture and signature. `install` runs the enclosed installer and checks the Cage connection. If your registry mirror is behind, specify `--registry=https://registry.npmjs.org/` for this download. A [standalone npm archive](https://github.com/NancyBo999/orca-cage-bridge/releases/download/v1.4.0/orca-cage-bridge-1.4.0.tgz) is also available.

### Finder

Download the [macOS ZIP](https://github.com/NancyBo999/orca-cage-bridge/releases/download/v1.4.0/Orca-Cage-Bridge-1.4.0-macOS.zip) and its [SHA-256 file](https://github.com/NancyBo999/orca-cage-bridge/releases/download/v1.4.0/Orca-Cage-Bridge-1.4.0-macOS.zip.sha256) into the same folder. In that folder, run the check below. Proceed only if it prints `OK`. Extract the entire ZIP, then open **安装或更新.command** (Install or Update). If macOS blocks the launcher, review the source and build locally.

```sh
shasum -a 256 -c Orca-Cage-Bridge-1.4.0-macOS.zip.sha256
```

### Build from source

Install [Go 1.23+](https://go.dev/doc/install), Git and Xcode Command Line Tools. `make install` runs the tests and builds for your current architecture.

```sh
git clone --branch v1.4.0 --depth 1 https://github.com/NancyBo999/orca-cage-bridge.git
cd orca-cage-bridge
make install
"$HOME/.local/bin/orca-cage-claude" --check
```

All methods install the bridge under `~/.local/bin` and preserve one previous version when available. The installer requires user-owned `~/.local` and `~/.local/bin` directories with no symlinks or group or other write access. It creates missing directories. It leaves Orca settings, Cage shares and optional plugins alone.

## Connect Orca and try a project

1. Go to **Settings → Agents → Claude** and select **Chat**. Open Claude details, paste the **absolute path** printed by the installer into **Command** and leave **Arguments** empty. The path ends in `/.local/bin/orca-cage-claude`. The npm command is only an installer. Turn off the host Claude usage check.
2. Start a **new local Claude chat** after setup or any command change. Send `当前项目` alone. Look for **Cage 桥接** in the local receipt. `纯聊天` means text-only mode. The project commands are in Chinese even when Orca uses English.
3. Send `选项目` (choose project). Check the chat and directory in the Mac dialog, click **使用此项目** (use this project), and wait for **已选项目** (selected). For the demo, choose `cage-demo` and ask Claude to change only the string "before" to "after" in `hello.js`. Review any approval prompt. Run `cat "$HOME/cage-demo/hello.js"` on the Mac and look for `console.log("after")`.
4. To add the optional **选择项目** (choose project) button, run `orca-cage-bridge button` in an interactive Mac terminal or open **启用选择项目按钮.command** in the extracted ZIP. Review the local worker’s access before approving. You can keep using text commands without the plugin.

<p align="center"><img src="project-button-dialog.png" width="510" alt="Mac project picker showing the chat name and a fictional shared folder"></p>

For a source install of the button, run `make button-test` and `make button-inspect`, then `/Applications/Orca.app/Contents/Resources/bin/orca plugin install ./button --environment local --json` from the repository root. Review the trusted worker, its `workspace:read` access, the command, the status bar item and the path before using the exact approval command Orca returns.

## Thinking progress and resuming

From 1.2.0, expand the native thinking timer in an Orca chat to check the workspace mode and any estimated thinking tokens. The timer starts when the bridge sees a supported thinking block. Token estimates are cumulative samples within one block. They do not measure completion or exact billing. The final summary replaces the bridge annotation when Claude provides one. Some models return it only after thinking ends. [Progress](thinking-progress.png) and [summary](thinking-summary.png) show one simulated turn in Orca Web.

Use `--no-bridge-progress` in Claude Arguments to disable annotations for new sessions. The adapter sends no extra prompts. Orca may retain annotations when a turn ends without a summary.

Stop ends generation. Continue in the same chat with the same Claude workspace to reuse available session history. Check file changes and tool results first. The timer cannot restore unfinished reasoning.

## Project access

Inside a verified shared workspace, Claude can use the tools and files permitted by Cage. For a recognized local native chat outside those mounts, the adapter uses an already authorized working directory with built-in tools, project settings, hooks and memory disabled. Inline content and conversation history still reach Claude. You can select a shared project in this chat using the steps below. A linked Git worktree may also require its Git metadata. Invalid network, account or mount state stops the provider.

### Choose a project in the current chat

The optional [project button](../button/README.md) adds **选择项目** to the desktop status bar and a command to the palette. Open **启用选择项目按钮.command** in the extracted package and review the permissions. Switch to Claude and click the folder button. It submits just the local picker command in the selected chat. The composer draft stays separate. Starting with 1.3.2, check the chat title and the last six characters of its ID in the [Mac dialog](project-button-dialog.png) before confirming the directory. Wait for the bridge receipt before sending a task.

The button is a separately approved trusted Node worker with workspace read access. It checks the active tab and Claude launch settings in the local profile using read-only SQLite queries and verifies the chat through the local Orca CLI. Version 1.0.1 accepts empty arguments or just `--no-bridge-progress`. It checks the tab on click, after a short delay and immediately before submission. Saved state may lag behind the screen. Stay on the same tab. If you see **请查看聊天**, inspect the queue, dialog and chat before clicking again. The CLI can return the latest reply as part of its status. The plugin ignores it and keeps no transcripts. The shortcut depends on the local profile format and can stop working after an update.

In version 1.3.0 or later, switch to Claude and send `选项目` as a standalone message. Choose a Cage-shared folder in the [Mac dialog](project-picker.png), check its path and click **使用此项目**. Send your editing task in the same chat. Alternatively, put `选项目` on the first line and the task on the next lines. Click **选择并发送** after reviewing the preview. Cancel or a two-minute timeout discards the attached task. Select first and attach files in a separate turn.

From 1.3.1, the task preview preserves leading indentation and tabs, with Windows line endings normalized to LF. Send `退出项目` on its own. If it includes a task on the following line, the bridge declines both actions. Stop during a switch cancels a task that the bridge has not delivered yet. Check the current folder and file changes before retrying.

Send `当前项目` to check the current directory, `选项目` again to switch, or `退出项目` to return to text-only mode. Standalone commands are handled locally. Actual tasks may be billed. This choice lasts for the active Claude connection. Check it again after a stop, reconnection or model switch. Available conversation history stays in context, so avoid mixing confidential projects. If you disconnect before the first model turn, the original handoff may be lost.

The selected mode offers Read, Glob, Grep, Edit and Write under normal tool approval. It disables shell commands, hooks, memory and delegation. The original Orca workspace, terminals, Git panel and other models keep their own directory. Run checks in the intended project. Exit the selection before using collaboration in the original workspace.

## Collaboration

Ask Claude to use `orca_team`'s `consult` tool to request a short independent answer from Gemini or Codex. You may also ask Codex to use Orca's `worker-start` in the current workspace, have Claude consult Gemini and send a single `report` to the original coordinator.

- For a recognized local worker assignment, Orca first creates a task. The bridge checks its owner and workspace before presenting the task to you on the Mac. Only **仅允许这一次** (allow once) forwards it to Claude. **拒绝并回报** sends a fixed refusal to the original coordinator, which may wake it. **取消** cancels without a bridge report. The coordinator may have to close a pending task.
- Each outgoing `consult` from Claude has a separate one-time Mac prompt. Orca may first ask for native tool permission. Check the exact task and target each time. The target opens in a new chat in the same workspace. It retains its own Mac tool and file permissions, even when Claude is in text-only mode. Models may bill usage.
- These controls apply to the recognized Claude worker protocol and this bridge's tools. They cannot govern arbitrary messages from other agents. Keep your normal per-agent permission controls. Do not send secrets. Consult text can appear briefly in local process arguments.
- Uncertain delivery, mixed transcripts or incomplete receipts stop the handoff. Inspect the target chat before retrying. A timeout does not stop an already submitted task.

## Maintenance

Double-click `检查连接.command` to check connectivity or use `可用项目.command` to list matched projects. Run `--check` from a specific folder to test the guest handshake, model list and tool registration without sending prompts. `--doctor` requires the current directory to be mounted. Both `--check` and `--projects` print local paths.

For compatibility reports run `"$HOME/.local/bin/orca-cage-claude" --support` in the relevant directory or open `诊断报告.command`. Review and share just the JSON line. It contains schema and tool versions, architecture, directory mode, model count, status and exit code. No automatic upload takes place. Use [private vulnerability reporting](https://github.com/NancyBo999/orca-cage-bridge/security/advisories/new) for security issues. Leave out tokens, real paths, logs and chat content.

For npm updates, run `npm install -g orca-cage-bridge@latest` followed by `orca-cage-bridge install`. For ZIP updates, use the new installer. Update the optional button separately. To recover a previous build, run `"$HOME/.local/bin/orca-cage-claude" --rollback` or open `恢复上一版.command` and enter Y. New processes use the replacement. Existing ones keep running. If an upstream release changes critical API behavior, inspect the new versions and compatibility notes before retrying. There is no automatic update service.

`npm uninstall -g orca-cage-bridge` removes only the npm CLI. To remove the bridge, finish active work, disable the optional plugins and disable the Claude integration in Orca. Remove only the executable and its sibling `.orca-cage-claude.previous` if present. Keep host login and host usage discovery disabled if your Claude account must stay in Cage. No VM data needs to be deleted.
