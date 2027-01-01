# Orca Cage Bridge

**在 Orca 的原生聊天里，用 Claude Cage 虚拟机中已登录的 Claude Code 改代码。**

[快速上手](#快速上手) · [下载 macOS 版](https://github.com/NancyBo999/orca-cage-bridge/releases/tag/v1.4.0) · [npm](https://www.npmjs.com/package/orca-cage-bridge) · [完整安装指南](docs/install.md) · [English](docs/english.md)

## 解决什么问题？

在 [Claude Cage](https://github.com/Lee-xeo/Claude-Cage) 里能正常用 Claude Code，回到 [Orca](https://github.com/stablyai/orca) 却可能遇到两个问题。

- **切到 Claude，还要在 Mac 上登录。** Orca 默认从 Mac 启动 Claude，无法直接使用虚拟机里的登录状态。
- **能聊天，改不了代码。** 当前 Orca 工作区没有共享给 Cage。即使目标项目已经共享，Claude 也需要知道你想改哪个目录。

## 怎么解决？

把 Orca 的 Claude 启动命令指向桥接程序。桥接通过 Cage 启动虚拟机里已登录的 Claude Code，把回复和文件审批请求送回 Orca。**Mac 无需再登录 Claude。**

`Orca 原生聊天` → `Mac 上的 orca-cage-claude` → `Cage 内的 Claude Code` → `你共享的项目`

你可以先和 Codex 讨论方案，再在同一聊天里切到 Claude，点 **选择项目** 或发 `选项目`，让它改已共享的代码。Orca 的工作区、终端和 Git 面板都保持原样。

## 快速上手

仅支持 macOS。先安装 Orca 和 Claude Cage，在 Cage 内完成网络检查、登录并选好默认 Claude 账号。下面用一个独立文件验证桥接。已有共享项目可以跳到第 2 步，最后用自己的任务验证。

### 1. 准备一个共享目录

在 **Mac 终端** 运行下面的命令，然后在 **Cage** 里共享新建的 `cage-demo` 文件夹。若目录已存在，命令会停止，保留原文件。

```sh
mkdir "$HOME/cage-demo" && printf 'console.log("before")\n' > "$HOME/cage-demo/hello.js"
```

### 2. 安装桥接

使用 npm 需要 Node.js 18+。第一行下载命令行工具，第二行把桥接装到当前用户目录。

```sh
npm install -g orca-cage-bridge
orca-cage-bridge install
```

也可直接[下载 macOS 安装包](https://github.com/NancyBo999/orca-cage-bridge/releases/download/v1.4.0/Orca-Cage-Bridge-1.4.0-macOS.zip)，解压后双击 **安装或更新.command**。两种方式提供同一份程序，采用临时签名，未经 Apple 公证。[校验下载、指定 npm 官方源或从源码构建](docs/install.md)

### 3. 让 Orca 连接 Cage

打开 **Orca → 设置 → 智能体 → Claude**，完成一次配置。

| 设置项 | 填什么 |
| --- | --- |
| 打开方式 | **聊天（Chat）** |
| Claude 详情 → 命令 | 粘贴安装器打印的**完整绝对路径**，末尾为 `/.local/bin/orca-cage-claude` |
| 参数 | 留空 |
| 检查 Claude 用量 | 关闭 |

新开一条本机 Claude 聊天，单独发 `当前项目`。收到 **Cage 桥接** 回执，说明 Orca 已经在使用桥接。显示「纯聊天」时，下一步选目录就能用文件工具。

### 4. 在当前聊天改一行代码

单独发送 `选项目`，在 Mac 弹窗里核对聊天和目录，选择 `cage-demo`，点 **使用此项目**。看到 **已选项目** 后，发给 Claude 这句话。

> 请读取 hello.js，只把字符串 "before" 改成 "after"，其他内容保持不变。

若 Orca 弹出审批，核对目标文件和差异后再允许。在 Mac 终端运行下面的命令，看到 `console.log("after")` 就验证了从聊天到本机文件的完整流程。

```sh
cat "$HOME/cage-demo/hello.js"
```

**还要让 Claude 跑测试？** 弹窗选项目仅支持读写和搜索文件。要执行命令，请在 Orca 里直接打开已共享的项目目录，新建 Claude 聊天。Claude 可以在 Cage 授权范围内运行测试与构建。

试完后，单独发 `退出项目` 回到纯聊天。若不再需要示例目录，可在 Cage 里撤销它的共享。

## 每次都要输入「选项目」吗？

装一次可选按钮，以后切到 Claude，点窗口底部的 **选择项目** 即可。

```sh
orca-cage-bridge button
```

ZIP 用户双击 **启用选择项目按钮.command**。这是单独授权的本机插件，以当前 Mac 用户权限运行，申请 `workspace:read`。它只代发 `选项目`，保留输入框草稿。请停留在当前标签，核对弹窗里的聊天和路径。[查看按钮权限](button/README.md)

<p align="center">
  <img src="docs/project-button-dialog.png" width="505" alt="项目选择框会显示当前聊天、编号末六位和 Cage 共享目录的完整路径">
  <br>
  <sub>项目选择框示例。列表只显示 Cage 已共享且通过检查的目录。</sub>
</p>

## 日常使用

| 你想做什么 | 在哪里操作 |
| --- | --- |
| 确认 Claude 正在改哪个目录 | 在 Claude 聊天单独发 `当前项目`。重连或切换模型后建议再查一次 |
| 换一个项目，或回到纯聊天 | 再点 **选择项目** 或发 `选项目`。单独发 `退出项目` 关闭文件工具 |
| 查看 Claude 的工作进度 | 展开「已思考 … 秒」查看共享状态和可用的 token 估算。[看示例和取消后的恢复说明](docs/operations.md#看懂思考进度) |
| 让其他模型复核方案 | 先退出项目选择，再请 Claude 通过 `orca_team` 咨询 Codex 或 Gemini，逐次核对授权。[协作示例](docs/operations.md#两种常见的协作方式) |
| 排查连接 | 在项目终端运行 `"$HOME/.local/bin/orca-cage-claude" --check`。检查不发送用户消息。[常见问题](docs/operations.md#故障排查) |

**请留意共享范围。** 桥接不会替你新增共享。切换项目会保留对话，切换模型可能把历史、路径和文件内容交给其他服务商。不同保密范围请另开聊天。实际模型任务可能消耗额度。

---

在 Apple Silicon 上实测过选项目、审批和文件修改。Intel 版仅检查了构建与签名。项目由社区独立维护，采用 [MIT 许可证](LICENSE)。

[升级与卸载](docs/install.md#检查更新与卸载) · [兼容性与验证范围](docs/design.md#验证范围) · [更新记录](CHANGELOG.md) · [报告问题](https://github.com/NancyBo999/orca-cage-bridge/issues/new/choose) · [安全问题私下报告](SECURITY.md#报告问题) · [参与开发](CONTRIBUTING.md)
