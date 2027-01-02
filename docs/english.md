# Orca Cage Bridge for macOS

[中文首页](../README.md) · [Build 1.6.0](#build-160-from-source) · [Published 1.4.0 packages](#install-140) · [Security](../SECURITY.md)

Use the Claude Code login inside your [Claude Cage](https://github.com/Lee-xeo/Claude-Cage) VM from an [Orca](https://github.com/stablyai/orca) chat. Point Orca at the bridge on your Mac. It starts Claude Code inside Cage and returns replies and file approval requests to the same chat. You can leave Claude signed out on the Mac.

## A tour of the interface

[![Orca and Claude Cage with a sample unshared folder, Claude model menu, project receipt, usage and project picker](interface.svg)](interface.svg)

The illustration uses sample data and the two optional desktop plugins from **1.6.0**. The 1.4.0 downloads below include the older project picker. Build from main or use a 1.6.0 bundle for the sidebar sharing button and quota display.

| Where to look | What to do |
| --- | --- |
| ① **共享此目录** | Review the full path and click once to share the current folder, including hidden files. **已共享** means it is shared. Revoke access in Cage. |
| ② Model menu | Choose a Claude model in the current chat. |
| ③ `当前项目` | Send these four characters on their own. The **Cage 桥接** receipt shows Claude’s actual directory. If it still says **纯聊天** (text only), send `使用当前项目` after sharing. |
| ④ **Claude 已用** | Check the percentages used in the five-hour and seven-day windows. Click for a fresh reading. The panel shows reset times. |
| ⑤ **选择项目** | Temporarily work in a different shared folder without moving Orca’s workspace or terminal. Send `使用当前项目` to return. |

## Quick start

1. Install Orca at `/Applications/Orca.app` and Claude Cage at `~/Applications/Cage.app`. Complete the VM network checks, sign in to Claude in Cage and select a default account.
2. Share at least one trusted folder in Cage. An empty folder works for text chat. Share only folders you are comfortable exposing to the VM.
3. Choose one installation method below. Use your regular Mac account without `sudo`. The macOS binaries use ad hoc signatures and have no Apple notarization.
4. [Configure the Claude command and verify the connection](#connect-orca-and-try-a-project).

### Build 1.6.0 from source

Use Git, [Go 1.23+](https://go.dev/doc/install), Node.js 18+, Xcode Command Line Tools and the Orca desktop app. Run these commands in Terminal.

```sh
git clone --depth 1 https://github.com/NancyBo999/orca-cage-bridge.git &&
  cd orca-cage-bridge &&
  make package &&
  open -R dist/Orca-Cage-Bridge-1.6.0-macOS.zip
```

Extract the full ZIP and open **安装或更新.command** (Install or Update). Enter `y` at the plugin prompt to include both optional plugins. Review each permission request. Copy the printed executable path. To install just the bridge for your current CPU, use `make install` in the repository root. That path does not require Node.js.

The trusted Node workers run as your Mac user. Both request `workspace:read`. The sidebar also requests `workspace:write` to open a selected workspace. You can disable either plugin in Orca. Reinstall just the sidebar using **启用Claude侧栏.command** or the picker with **启用选择项目按钮.command**.

## Install 1.4.0

Choose one of these prebuilt options for basic chat and the older picker. Use Cage itself to share folders with this version.

### npm

With Node.js 18 or newer, run the following commands in Terminal.

```sh
npm install -g orca-cage-bridge@1.4.0
orca-cage-bridge verify
orca-cage-bridge install
```

The npm package adds a CLI with no install hooks. `verify` checks the embedded ZIP, architecture and signature. `install` runs the enclosed installer and checks the Cage connection. If your registry mirror is behind, specify `--registry=https://registry.npmjs.org/` for this download. A [standalone npm archive](https://github.com/NancyBo999/orca-cage-bridge/releases/download/v1.4.0/orca-cage-bridge-1.4.0.tgz) is also available.

### Finder

Download the [macOS ZIP](https://github.com/NancyBo999/orca-cage-bridge/releases/download/v1.4.0/Orca-Cage-Bridge-1.4.0-macOS.zip) and its [SHA-256 file](https://github.com/NancyBo999/orca-cage-bridge/releases/download/v1.4.0/Orca-Cage-Bridge-1.4.0-macOS.zip.sha256) into the same folder. In that folder, run the check below. Proceed only if it prints `OK`. Extract the entire ZIP, then open **安装或更新.command** (Install or Update). If macOS blocks the launcher, review the source and build locally.

```sh
shasum -a 256 -c Orca-Cage-Bridge-1.4.0-macOS.zip.sha256
```

## Connect Orca and try a project

1. Open **Settings → Agents → Claude**. Select **Chat**, paste the absolute path from the installer into **Command** and leave **Arguments** empty. Keep Orca’s host Claude usage check off. The 1.6.0 panel reads the Cage default account.
2. Start a new local Claude chat. Send `当前项目` by itself. The bridge handles its project commands locally in Chinese, even when Orca uses English.
3. On 1.6.0, use the current workspace. Click **共享此目录** after reviewing the path, or send `使用当前项目` and check the first-use prompt. On 1.4.0, share the folder in Cage, send `选项目`, check the Mac dialog and click **使用此项目**.
4. Verify the path before asking Claude to edit anything. Standard model tasks may use paid quota.

To try an isolated edit, create a small project on the Mac. This command stops if the folder exists.

```sh
mkdir "$HOME/cage-demo" &&
  printf 'console.log("before")\n' > "$HOME/cage-demo/hello.js"
```

Open and share that folder as described above. Ask Claude to change only the string "before" to "after" in `hello.js`. Review the file approval. Run `cat "$HOME/cage-demo/hello.js"` and look for `console.log("after")`. Revoke the share in Cage when finished.

In a verified linked Git worktree you can share only the checkout. Claude gets file tools while the shared Git history and shell commands stay on the Mac. Temporary project selection also uses file tools only. Send `退出项目` for text-only mode. This leaves existing shares in place.

An optional `ORCA_MEMORY.local` in the project root can hold short cross-chat notes. Start it with `# Orca 项目记忆` and keep the body at most 1,600 characters. Exclude it from Git, and leave out secrets, permissions and transcripts. The installer leaves global agent instructions unchanged. See the [project memory guide](operations.md#同一项目的记忆).

<p align="center"><img src="project-button-dialog.png" width="490" alt="Mac project picker showing the chat name and a fictional shared folder"></p>

## Thinking progress and resuming

From 1.2.0, expand the native thinking timer in an Orca chat to check the workspace mode and any estimated thinking tokens. The timer starts when the bridge sees a supported thinking block. Token estimates are cumulative samples within one block. They do not measure completion or exact billing. The final summary replaces the bridge annotation when Claude provides one. Some models return it only after thinking ends. [Progress](thinking-progress.png) and [summary](thinking-summary.png) show one simulated turn in Orca Web.

Use `--no-bridge-progress` in Claude Arguments to disable annotations for new sessions. The adapter sends no extra prompts. Orca may retain annotations when a turn ends without a summary.

Stop ends generation. Continue in the same chat with the same Claude workspace to reuse available session history. Check file changes and tool results first. The timer cannot restore unfinished reasoning.

## Project access

Inside a verified shared workspace, Claude can use the tools and files permitted by Cage. For a recognized local native chat outside those mounts, the adapter uses an already authorized working directory with built-in tools, project settings, hooks and memory disabled. Inline content and conversation history still reach Claude. You can select a shared project in this chat using the steps below. For a separately shared linked Git worktree, keep Git operations on your Mac. Invalid network, account or mount state stops the provider.

### Choose a project in the current chat

The optional [project button](../button/README.md) adds **选择项目** to the desktop status bar and a command to the palette. Open **启用选择项目按钮.command** in the extracted package and review the permissions. Switch to Claude and click the folder button. It submits just the local picker command in the selected chat. The composer draft stays separate. Starting with 1.3.2, check the chat title and the last six characters of its ID in the [Mac dialog](project-button-dialog.png) before confirming the directory. Wait for the bridge receipt before sending a task.

The button is a separately approved trusted Node worker with workspace read access. It checks the active tab and Claude launch settings in the local profile using read-only SQLite queries and verifies the chat through the local Orca CLI. The 1.6.0 picker checks the current chat provider and pending model selection. It accepts empty arguments or just `--no-bridge-progress`. It checks the tab on click, after a short delay and immediately before submission. Saved state may lag behind the screen. Stay on the same tab. If you see **请查看聊天**, inspect the queue, dialog and chat before clicking again. The CLI can return the latest reply as part of its status. The plugin ignores it and keeps no transcripts. The shortcut depends on the local profile format and can stop working after an update.

In version 1.3.0 or later, switch to Claude and send `选项目` as a standalone message. Choose a Cage-shared folder in the [Mac dialog](project-picker.png), check its path and click **使用此项目**. Send your editing task in the same chat. Alternatively, put `选项目` on the first line and the task on the next lines. Click **选择并发送** after reviewing the preview. Cancel or a two-minute timeout discards the attached task. Select first and attach files in a separate turn.

From 1.3.1, the task preview preserves leading indentation and tabs, with Windows line endings normalized to LF. Send `退出项目` on its own. If it includes a task on the following line, the bridge declines both actions. Stop during a switch cancels a task that the bridge has not delivered yet. Check the current folder and file changes before retrying.

Send `当前项目` to check the current directory, `选项目` again to switch, or `退出项目` to return to text-only mode. Standalone commands are handled locally. Actual tasks may be billed. This choice lasts for the active Claude connection. Check it again after a stop, reconnection or model switch. Available conversation history stays in context, so avoid mixing confidential projects. If you disconnect before the first model turn, the original handoff may be lost.

The selected mode offers Read, Glob, Grep, Edit and Write under normal tool approval. It disables shell commands, hooks and Claude's automatic memory. The original Orca workspace, terminals, Git panel and existing chats keep their own directory. Run checks in the intended project.

## Collaboration

Starting with bridge **1.4.1**, keep the selected project and send `当前项目`. Check the version, directory and **已匹配 Orca 工作区** (matching workspace). Then ask Claude directly.

> Please have Codex check the installation commands in README.md, then ask Antigravity to point out any confusing steps for a first-time user. Have both review without editing and summarize their answers.

Each `orca_team` consultation starts a new local chat in the exact selected project. If the receipt says **尚未匹配协作工作区**, file editing remains available. Open that same folder in Orca, return to the Claude chat and check again. The bridge never redirects the request to a different folder. With no project selected it uses the original Orca workspace.

Antigravity (反重力) uses Gemini. Each request carries up to 1,600 characters. Refer to files by project-relative paths. The bridge does not automatically attach files or chat history. A separate workflow lets Codex use Orca's `worker-start` in the current workspace, have Claude consult Gemini and send a single `report` to the original coordinator. A selected project exposes only `consult`.

- For a recognized local worker assignment, Orca first creates a task. The bridge checks its owner and workspace before presenting the task to you on the Mac. Only **仅允许这一次** (allow once) forwards it to Claude. **拒绝并回报** sends a fixed refusal to the original coordinator, which may wake it. **取消** cancels without a bridge report. The coordinator may have to close a pending task.
- Each outgoing `consult` from Claude has a separate one-time Mac prompt. Orca may first ask for native tool permission. Check the task, agent and destination directory each time. The target retains its own Mac tool and file permissions, even when Claude is in text-only mode. Models may bill usage.
- These controls apply to the recognized Claude worker protocol and this bridge's tools. They cannot govern arbitrary messages from other agents. Keep your normal per-agent permission controls. Do not send secrets. Consult text can appear briefly in local process arguments.
- Uncertain delivery, mixed transcripts or incomplete receipts stop the handoff. Inspect the target chat before retrying. A timeout does not stop an already submitted task.

## Maintenance

Double-click `检查连接.command` to check connectivity or use `可用项目.command` to list matched projects. Run `--check` from a specific folder to test the guest handshake, model list and tool registration without sending prompts. `--doctor` requires the current directory to be mounted. Both `--check` and `--projects` print local paths.

For compatibility reports run `"$HOME/.local/bin/orca-cage-claude" --support` in the relevant directory or open `诊断报告.command`. Review and share just the JSON line. It contains schema and tool versions, architecture, directory mode, model count, status and exit code. No automatic upload takes place. Use [private vulnerability reporting](https://github.com/NancyBo999/orca-cage-bridge/security/advisories/new) for security issues. Leave out tokens, real paths, logs and chat content.

Check `npm view orca-cage-bridge version` before installing an npm update to avoid downgrading a source build. For ZIP updates, run the new installer and select your preferred plugins. To recover a previous build, run `"$HOME/.local/bin/orca-cage-claude" --rollback` or open `恢复上一版.command` and enter Y. New processes use the replacement. Existing ones keep running. If an upstream release changes critical API behavior, inspect the new versions and compatibility notes before retrying. There is no automatic update service.

`npm uninstall -g orca-cage-bridge` removes only the npm CLI. To remove the bridge, finish active work, disable the optional plugins and disable the Claude integration in Orca. Remove only the executable and its sibling `.orca-cage-claude.previous` if present. Keep host login and host usage discovery disabled if your Claude account must stay in Cage. No VM data needs to be deleted.
