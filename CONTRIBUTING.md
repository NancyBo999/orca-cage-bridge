# 开发与验证

主程序用 Go 标准库实现。安装的程序不依赖 Node。可选侧栏和 SDK 验证脚本各自独立。请把真实任务、私有环境、个人路径、账号与访问令牌留在仓库之外。

## 本地检查

在 macOS 源码目录中运行以下命令。

```sh
make test
make build
./bin/orca-cage-claude --bridge-version
make release-check
```

- `make test` 运行 `go vet` 与 `go test -race -count=1`。测试启动隔离的模拟进程，覆盖流式传输、权限、委派校验、无效回执、安装与回退。需要 macOS、Go 1.23+ 和 Xcode 命令行工具。使用系统的 `/usr/bin/python3`、`/usr/bin/sqlite3`、`/usr/bin/osascript`、`lipo` 与 `codesign`。安装主程序无需 Node 和插件。
- `make build` 生成当前架构的可执行文件。`make package` 运行 Go、按钮和侧栏测试，在 `dist/` 生成双架构 macOS 压缩包及 SHA-256 文件，不会安装、提交或上传。需要 Orca CLI 和可供插件测试使用的 Node。
- `make plugin-test` 用已安装的 Orca 检查按钮和侧栏，执行两个插件的验证、测试与界面检查。`plugin/.orca` 是生成目录。`make button-test` 可单独检查按钮，`make button-inspect` 显示内容摘要与授权范围。使用临时 SQLite 数据和模拟宿主，避免把测试命令发到日常聊天。开发检查可用 `ORCA_BIN="/absolute/path/to/orca" make plugin-test`。运行时的应用路径仍按标准安装位置核对。
- `make release-check` 合并两个插件的验证、主程序打包和 npm 包检查。需 Node.js 18+ 和 npm。macOS 打包器只取 `scripts/release.go` 列出的文件。插件测试与隐藏元数据文件计入内容摘要，开发用的 `.orca` 和 `node_modules` 目录不入包。打包完成后用系统解压工具复核文件、所有架构的签名、源码和成品的两个插件摘要，以及临时目录中的安装、升级与回退。不要用修改 `HOME` 的方式测试真实安装，程序会从系统账号获取主目录。
- `make npm-test` 用模拟安装脚本验证参数、退出码、交互终端、损坏包和中断清理。`make npm-package` 先构建并验证 macOS 包，再在隔离目录里执行 `npm pack`。只打入命令行、清单、说明、许可证、ZIP 和摘要。脚本从文件清单检查到空目录离线安装，再执行 `verify`，不会向任何仓库发布。`npm/package.json` 在源码中保留 `private: true`，只在临时打包目录去掉。发布时核对 `dist/` 的成品和摘要，避免从源码目录直接发布。
- `make source` 从当前 Git 提交生成单独的源码包和 SHA-256 文件。它拒绝已跟踪文件的未提交改动，忽略未跟踪文件。源码包需要在 Git 仓库里制作，下载者直接使用解压的源码即可构建。
- `make smoke PROJECT="/path/to/already-shared-project"` 需要本机 Node、Orca 捆绑的 Claude SDK 和已启动的 Cage。它检查已有挂载、账号、模型目录、模拟历史附件授权的拒绝、切换模型及调整强度，不提交用户消息。若 SDK 打包位置发生变化，先检查 `scripts/check-sdk.mjs`。

## 发布前检查

1. 检查准备公开的全部 Git 历史、提交邮箱、许可证和素材来源。确认截图来自无敏感内容的示例环境。检查文档、文件名、示例中的路径、账号和密钥。已经暴露的凭据需要先撤销。
2. 在干净副本执行 `make release-check`，必要时用另一个受支持的 Go 版本重跑测试。保持同一工具链与源码内容，比较两次构建的程序和压缩包。检查主程序、两个插件、npm 工具和安装器核对的版本一致。
3. 核对源码和安装包的文件清单、哈希、命令权限和双架构。记录哪些架构实际运行过。临时签名和同包摘要不能证明发布者身份。公开分发前单独确定签名、公证与可信校验值的发布方式。
4. 按[安全说明](SECURITY.md)确认合适的私下报告渠道。维护者另行决定公开范围、时间和发布方式。这些命令只生成本地文件。

## 验收一个新的上游版本

1. 记录桥接、Orca、Cage、Claude Code 的版本及架构。跑离线测试，用 `--check` 检查新的协议。不要为适配新参数直接放宽权限过滤。
2. 在隔离的 Orca 测试配置中使用模拟模型。先在 Gemini 聊天附上无敏感信息的示例文本，在同一聊天切至 Claude，再切回 Gemini 和另一个 Claude 型号。确认回复、历史上下文和模型菜单依然工作，Mac 附件目录没有被加入 Cage。
3. 让模拟 Codex 通过本机 `worker-start` 发起同工作区委派，模拟 Claude 请求咨询 Gemini 并提交 `worker_done`。逐项检查第一步拒绝、第二步拒绝、确认期间工作区或任务变化、等待超时和重复报告。检查普通切换不触发正式委派确认。
4. 在已共享与未共享目录分别检查文件工具的可见性。测试使用模拟数据。没有明确许可时不要调用真实模型、改变共享或安装到日常配置中。
5. 从干净副本重新打包，检查归档文件清单和摘要，核对签名与架构。在临时路径验证损坏包会被拒绝、旧程序保留及回退生效。审阅 Git 暂存区，确保不含测试日志、私有截图或编译产物。

## 代码入口

| 模块 | 职责 |
| --- | --- |
| `main.go`、`bridge.go`、`policy.go` | 本机入口、子进程、Cage 状态与挂载校验 |
| `args.go`、`chatmode.go`、`stream.go`、`frames.go` | 启动参数、受限模式、控制消息和完整帧的并发传输 |
| `project_chat.go`、`project_picker.go`、`project_permission.go` | 本机命令、目录确认、文件审批路径核对 |
| `project_session.go`、`project_controls.go`、`project_resume.go` | 同一聊天内更换子进程、握手、停止及重连 |
| `progress.go`、`progress_test.go` | 将真实思考事件映射到 Orca 原生计时行，检查中断、摘要合并和不同估计来源 |
| `host.go`、`team.go`、`wire.go` | 用户确认、目标聊天、回执和 SDK MCP |
| `report.go`、`refusal.go` | 识别正式委派、授权、拒绝与单次汇报 |
| `check.go`、`projects.go`、`install.go` | 自检、项目交集、安装与回退 |
| `npm/`、`scripts/package-npm.mjs`、`scripts/npm-cli.test.cjs` | npm 命令行、打包与隔离测试 |
| `follow.go`、`workspace.go`、`panel.go`、`usage.go` | 工作区共享、项目记忆、侧栏预览和用量检查 |
| `plugin/` | 可选的 Orca 侧栏、共享按钮与用量显示 |
| `button/` | 可选的桌面状态栏项目选择按钮，包含只读标签核对与命令测试 |

如发现安全问题，请按[安全说明](SECURITY.md)私下报告。新增功能请附带失败和拒绝用例。上游产品名称与商标归各自权利人所有。
