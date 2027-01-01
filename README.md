# Orca Cage Bridge

**在 Orca 里选项目，让虚拟机里的 Claude 直接改代码。** 在原聊天切换 Codex、Claude 和 Gemini，Claude Code 与登录凭据都留在 [Claude Cage](https://github.com/Lee-xeo/Claude-Cage) 里。无需在 Mac 上再登录 Claude。

[**安装与配置**](docs/install.md) · [**下载 macOS 版**](https://github.com/NancyBo999/orca-cage-bridge/releases/download/v1.4.0/Orca-Cage-Bridge-1.4.0-macOS.zip) · [English](docs/english.md) · [更新记录](CHANGELOG.md) · [排查问题](docs/operations.md#故障排查)

<p align="center">
  <img src="docs/project-button-dialog.png" width="540" alt="在当前 Claude 聊天中核对聊天标题、编号和 Cage 共享的示例目录，然后点击使用此项目">
  <br>
  <sub>在「选择项目」弹窗确认共享目录。示例使用虚构的聊天和路径。</sub>
</p>

## 开始使用

仅支持 macOS。先安装 [Orca](https://github.com/stablyai/orca) 和 [Claude Cage](https://github.com/Lee-xeo/Claude-Cage)。在 Cage 内完成网络检查、登录 Claude，至少共享一个可信目录。只想聊天时可以共享一个专用空文件夹。

**用 npm 安装**　先用 npm 下载[安装工具](https://www.npmjs.com/package/orca-cage-bridge)，再运行它安装桥接。需要 Node.js 18 或更高版本。

```sh
npm install -g orca-cage-bridge
orca-cage-bridge install
```

**不用 npm**　解压 [macOS 安装包](https://github.com/NancyBo999/orca-cage-bridge/releases/download/v1.4.0/Orca-Cage-Bridge-1.4.0-macOS.zip)，双击 **安装或更新.command**。两种方式使用相同的双架构程序，均为临时签名，未经 Apple 公证。可在 [发布页](https://github.com/NancyBo999/orca-cage-bridge/releases/tag/v1.4.0) 下载校验值，或[从源码构建](docs/install.md#从源码安装)。

1. 在 Orca 的 **设置 → 智能体 → Claude** 中，打开方式选 **聊天**。展开 Claude 详情，将安装器打印的**完整路径**粘贴到「命令」，参数留空。关闭「检查 Claude 用量」。
2. 新开一条本机 Claude 聊天，单独发送 `当前项目`。看到 **Cage 桥接** 回执说明已接通。显示「纯聊天」时，继续下一步即可。
3. 单独发送 `选项目`。核对聊天和目录，点 **使用此项目**。看到 **已选项目** 后，直接说「请先阅读 README，告诉我从哪里开始修改」。实际任务可能产生模型费用。

**想直接点按钮？** 在终端运行 `orca-cage-bridge button`，或双击安装包里的 **启用选择项目按钮.command**。核对[插件权限](button/README.md)并批准后，切到 Claude，点窗口底部的 **选择项目**。按钮只发送固定命令，保留输入框草稿。

## Claude 能做什么

| 场景 | 可用能力 | 如何进入 |
| --- | --- | --- |
| 纯聊天 | 讨论问题，处理已发到聊天中的内容 | 在未共享的工作区聊天，或单独发 `退出项目` |
| 在原聊天选择项目 | 读取、搜索、编辑所选项目的文件，按提示审批。命令行和协作关闭 | 点 **选择项目**，或单独发 `选项目` |
| 共享工作区 | 在 Cage 授权范围内操作文件、运行工具和测试 | 在 Orca 打开已共享且挂载检查通过的目录，新开 Claude 聊天 |

选项目只影响当前 Claude 连接。Orca 终端、Git 面板和其他模型仍使用原工作区。重连、停止或切换模型后，先发 `当前项目` 核对。查看[选择项目与任务预览](docs/operations.md#原聊天里选项目)。

> **保护项目内容**　切换项目不会清空对话。切换模型时，Orca 可能把历史、文件内容、命令输出和路径交给另一家服务商。不同保密范围的项目请分开聊天。桥接不会自动增加 Cage 共享。

## 常用操作

- **切换模型**　等回复结束，在输入框下方的[原生菜单](docs/model-picker.png)里切换模型。超长历史或只能在 Mac 访问的附件可能无法带入。
- **查看进度**　展开「已思考 … 秒」查看共享状态和可用的 token 估算。Claude 提供摘要后会显示在同一处。停止后可接着已有记录工作，未完成的推理无法原地续算。[进度示例](docs/thinking-progress.png)与[摘要示例](docs/thinking-summary.png)使用模拟数据。
- **请其他模型复核**　退出项目选择后，可让 Claude 通过 `orca_team` 咨询 Codex 或 Gemini。每次派发在 Mac 单独确认。目标模型有自己的工具权限和用量。[查看协作示例](docs/operations.md#两种常见的协作方式)
- **检查连接**　运行 `"$HOME/.local/bin/orca-cage-claude" --check`。检查不发送用户消息。报障请先审阅 `--support` 的单行 JSON，避免公开路径、日志或聊天记录。

## 项目与支持

在 Apple Silicon 实机验证过通过按钮选择项目、授权编辑文件和退出项目。Intel 版仅验证构建与签名。[查看测试环境和限制](docs/design.md#验证范围)

[安装、升级与回退](docs/install.md) · [兼容性问题](https://github.com/NancyBo999/orca-cage-bridge/issues/new/choose) · [安全问题私下报告](SECURITY.md#报告问题) · [参与开发](CONTRIBUTING.md) · [MIT 许可证](LICENSE)

本项目由社区独立维护。感谢 [Orca](https://github.com/stablyai/orca) 和 [Claude Cage](https://github.com/Lee-xeo/Claude-Cage) 提供的原生聊天与虚拟机能力。
