# Orca Cage Bridge

在 Orca 原生聊天中使用 Claude Cage 虚拟机里的 Claude Code。1.6.0 默认跟随本机聊天所在的目录。临时换目录时再用 **选择项目**。

Install the macOS bridge for Orca and Claude Cage. Your Claude login stays in the VM. [English instructions](https://github.com/NancyBo999/orca-cage-bridge/blob/main/docs/english.md) · [GitHub](https://github.com/NancyBo999/orca-cage-bridge) · [图文安装指南](https://github.com/NancyBo999/orca-cage-bridge/blob/main/docs/install.md)

[查看界面导览](https://github.com/NancyBo999/orca-cage-bridge#界面导览) · [第一次试改文件](https://github.com/NancyBo999/orca-cage-bridge/blob/main/docs/operations.md#试改一个独立文件)

## 安装前准备

- Mac 和 Node.js 18+。已在 Apple Silicon 实机验证，Intel 版完成了构建和签名检查。
- 安装 [Orca](https://github.com/stablyai/orca) 到 `/Applications/Orca.app`，[Claude Cage](https://github.com/Lee-xeo/Claude-Cage) 到 `~/Applications/Cage.app`。
- 在 Cage 内登录 Claude，选好默认账号，检查虚拟机网络，至少共享一个可信目录。只想聊天时可以先共享一个专用空目录。

## 安装

在 **Mac 终端** 使用日常账号执行，无需 `sudo`。

```sh
npm install -g orca-cage-bridge
orca-cage-bridge --version
orca-cage-bridge verify
orca-cage-bridge install
```

请先核对 `--version` 的输出。下文的侧栏共享与用量需要 1.6.0，若 npm 仍提供 1.4.0，请[从源码构建新版](https://github.com/NancyBo999/orca-cage-bridge/blob/main/docs/install.md#从源码安装)。

npm 只安装命令行工具，没有安装钩子。`verify` 核对包内 ZIP、程序架构和签名。`install` 才会安装主程序到 `~/.local/bin/orca-cage-claude`，并通过 Cage 检查连接。自检不发送用户消息。

npm 包内含双架构 macOS 安装包，无需另行下载二进制文件或安装 Go。程序使用临时签名，未经 Apple 公证。完整性检查无法单独证明发布者身份，请核对来源。也可使用 [GitHub Release](https://github.com/NancyBo999/orca-cage-bridge/releases/tag/v1.4.0) 的 1.4.0 ZIP，或审阅源码后构建。

## 设置 Orca

1. 复制安装器最后显示的绝对路径，末尾应为 `/.local/bin/orca-cage-claude`。
2. 打开 **设置 → 智能体 → Claude**，打开方式选择 **聊天（Chat）**。在 Claude 详情里将路径粘贴到「命令」。参数留空，关闭 **检查 Claude 用量**。
3. 新开本机 Claude 聊天，单独发送 `当前项目`。看到 **Cage 桥接** 回执即已接通。旧连接可能仍沿用原来的命令。

## 在当前聊天修改项目

直接发任务即可。首次使用未共享目录时，在 Mac 检查路径后决定是否共享。链接工作树可只共享当前文件夹，Git 和命令留在 Mac。可用 `ORCA_MEMORY.local` 共享项目约定，不要写密钥或聊天原文。安装器不修改全局模型说明。

运行 `orca-cage-bridge panel` 可选装 Claude Cage 侧栏和用量显示，权限为 `workspace:read` 与 `workspace:write`。侧栏显示实际路径。点「共享此目录」即持续共享该目录及隐藏文件，可在 Cage 撤销。底部 Claude 显示默认账号的 5 小时和 7 天用量，点击可刷新。两项插件均以当前用户权限运行。

临时切换到其他共享目录时单独发 `选项目`，发 `使用当前项目` 返回。也可在交互式终端执行以下命令安装可选按钮。

```sh
orca-cage-bridge button
```

检查权限再确认。插件以当前用户权限运行受信任的 Node 进程，申请 `workspace:read`。切到空闲的 Claude 聊天，点窗口底部的 **选择项目**。停留在该标签，按钮会发送 `选项目`，保留输入框草稿。

在 Mac 弹窗核对聊天标题与共享目录，点 **使用此项目**。看到 **已选项目** 后，再说「请阅读 README，先解释准备改哪些文件」。需要实际修改时，逐次核对文件与审批提示。普通任务可能消耗模型额度。

- `当前项目` 查看目录。`退出项目` 返回纯聊天。重连或切换模型后请重新核对。
- 选中项目后支持文件读写和搜索。运行测试请在相应项目的终端操作，或直接在 Orca 打开同一共享工作区，新建 Claude 聊天。
- 选择仅影响当前 Claude 连接。已有聊天、终端和 Git 面板继续使用原工作区。切换项目不会清空历史，切换模型可能把对话交给另一个服务商。

## 请 Codex 或反重力复核

桥接 1.4.1 起，选项目后发 `当前项目`，确认显示 **已匹配 Orca 工作区**。若尚未匹配，在 Orca 打开相同目录，再回到原聊天核对。直接对 Claude 说「请先让 Codex 检查 README 的命令，再请反重力从新用户角度复核。都只读，最后由你汇总」。

每次请核对 Mac 弹窗中的模型、目录和完整任务。确认后在所选项目新开聊天。未选项目时使用原 Orca 工作区。反重力使用 Antigravity 的 Gemini 模型。接收任务的智能体沿用自身 Mac 权限。

## 检查与更新

| 命令 | 用途 |
| --- | --- |
| `orca-cage-bridge --version` | npm 安装工具版本 |
| `orca-cage-bridge help` | 查看安装工具用法 |
| `"$HOME/.local/bin/orca-cage-claude" --bridge-version` | 检查已安装的桥接版本 |
| `"$HOME/.local/bin/orca-cage-claude" --check` | 核对当前目录模式、登录和连接 |
| `"$HOME/.local/bin/orca-cage-claude" --rollback` | 备份可用时恢复上一版主程序 |

更新时依次运行 `npm install -g orca-cage-bridge@latest` 和 `orca-cage-bridge install`，再新开 Claude 聊天。按需分别运行 `orca-cage-bridge button` 和 `orca-cage-bridge panel` 更新插件。

`npm uninstall -g orca-cage-bridge` 只移除 npm 工具。要全部移除，请先在 Orca 插件设置停用侧栏和按钮，再停用 Claude 或移除自定义命令。见[停用与卸载](https://github.com/NancyBo999/orca-cage-bridge/blob/main/docs/operations.md#停用与卸载)。

## 常见问题

- **命令找不到**　运行 `npm prefix -g`，确认输出目录下的 `bin` 已加入 `PATH`。
- **没有全局写入权限或镜像没同步**　参考[本地目录安装和指定官方仓库的方法](https://github.com/NancyBo999/orca-cage-bridge/blob/main/docs/install.md#通过-npm-安装)。
- **校验未通过**　停止使用该包，核对来源并重新下载。报障前阅读[安全说明](https://github.com/NancyBo999/orca-cage-bridge/blob/main/SECURITY.md)，避免公开本机路径和聊天记录。

[MIT](https://github.com/NancyBo999/orca-cage-bridge/blob/main/LICENSE) · 独立维护的社区项目。
