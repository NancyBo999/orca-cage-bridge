# 设计与兼容性

[快速上手](../README.md) · [使用与排查](operations.md) · [安全边界](../SECURITY.md)

## 接入点

独立程序占用 Orca 自带的 Claude Command 这一处配置。不替换 Orca 应用资源，不改 Cage 的启动脚本、网络策略或账号配置。宿主机启动的是固定路径下的 Cage CLI，Claude Code 在虚拟机中运行。一个 Claude 子进程对应一个桥接，没有全局守护进程、额外 TCP 端口或独立的会话数据库。

```mermaid
flowchart LR
  U[用户] --> O[Orca 原生聊天与模型菜单]
  O -->|Claude Command| B[本机桥接]
  B <-->|标准输入输出| C[Cage CLI]
  C <-->|Cage 管理的连接| V[虚拟机内 Claude Code]
  B -->|逐次确认| P[Mac 系统对话框]
  B -->|确认后在同一工作区派发| A[本机 Orca CLI]
  A --> D[Codex 新聊天]
  A --> G[Gemini 新聊天]
  D -->|最终答复| A
  G -->|最终答复| A
  A -->|已核对回执| B
```

Orca 管理模型菜单、历史交接、流式显示、停止和原生工具审批。桥接处理 Claude 的启动及控制协议。侧栏是独立的可选工作区工具，停用不影响模型菜单。模型服务、账号资格和权限仍由原来的软件决定。

## 选用共享项目或纯聊天

1. 从系统用户记录得到主目录。只接受本机 Cage 默认配置与受支持的原生 Chat 参数。对子进程重新构建环境，避免把 Mac 端的代理、模型令牌、SSH agent 或 Orca 启动令牌带入 Cage。
2. 检查 Cage 的本机协议、虚拟机、网络开关、同一轮安全报告、必需的关键检查，以及新增关键检查的结果。核对默认账号。缺少必要的信息便停止，不尝试使用 Mac Claude。
3. 解析目录真实路径，按目录边界与有效共享组匹配，检查 Git 的 `gitdir` 和 `commondir`。以 `cage run --here pwd` 核对虚拟机路径，启动前再次检查。运行中约每 10 秒复核共享状态。这个流程存在检查与实际使用之间的时间窗口。
4. 对未共享但可识别的本机原生会话，只在已经共享的默认工作目录启动受限 Claude。禁用内置文件和命令工具、外部 MCP、项目配置来源、斜杠命令、钩子与记忆，保留受限的桥接协作工具。Git 元数据异常、错误挂载或环境未通过检查时拒绝启动。
5. 目录探测只放行已知的只读控制请求，不转交用户消息。旧 Mac 附件的目录授权被单独拒绝。内联内容仍会随消息发送。Cage 的共享边界由 Cage 执行。

## 思考进度的显示范围

Orca 1.4.329 在[接到可显示的思考文字](https://github.com/stablyai/orca/blob/5295be1d143c49f3fa2756b27820b05b69a9fdff/src/main/claude/structured/journal/claude-streamed-thinking.ts)后开始计时。`system.thinking_tokens` 单独到达时没有文字行。1.2.0 在可验证的本机原生聊天里，使用对应会话的 `message_start` 和空的 `thinking` 内容块作为显示依据，只向 Orca 的输出流追加标有「Cage 桥接」的临时 `thinking_delta`。不创建新内容块、不修改上游原始消息、签名或结果。

同段的 `system.thinking_tokens.estimated_tokens` 是累计量。仅有 `thinking_delta.estimated_tokens` 时按增量累计。两种同时出现时采用累计量，按里程碑显示。Orca 按消息和块序号合并，收到非空的最终摘要后以它为准。停止或没有摘要时，临时信息可能保留在 Orca 记录里。计时由 Orca 自行刷新，桥接没有定时生成状态的后台任务。

只在声明支持部分消息和摘要或标题显示的会话中启用。跳过子任务、已隐藏的思考、目录探测和不匹配的会话。`--no-bridge-progress` 由桥接消费。收到中断时立即清空当前进度，后续请求从新的思考块开始。会话恢复沿用 Orca 和 Claude Code 的原生机制。

## 协作与确认

- 仅本机 Orca 结构化聊天可以注册 `orca_team`。通过 Claude SDK 的标准输入输出复用 MCP 请求，不在虚拟机安装 Orca，不开放通用命令执行、文件浏览、任意收件人或历史读取接口。
- 识别 `worker-start` 的当前会话前导信息后，向本机 Orca 核对任务、委派、发起人、接收方和工作区。在交给 Claude 之前弹出 Mac 确认框。此时 Orca 已持有本机任务，可能仍标记 `pending`。确认后复核绑定关系。直接粘贴的历史和不匹配的会话标识不能获得报告权限。
- 选“拒绝并回报”时，本机桥接接收该条输入并本地结束，报告实际模型轮次为零。仅当原委派仍有效时向原发起方送出固定失败报告。取消、超时或界面不可用时不主动回报，原生工作聊天可能显示已停止。
- `consult` 只接受 `codex` 或 `gemini` 和一段短文本。Gemini 的型号从当前 Antigravity 的目录中选择，只允许 `gemini-` 开头的型号，优先默认项。Codex 使用自己的默认模型。每次发送前由 Mac 展示实际目标、工作区与完整任务，确认后重新核对身份。
- 先创建空的结构化聊天，再验证回执和空记录，最后发送一次任务。额外用户消息、截断记录、待答问题和未知状态都不能作为成功结果。读取最多 100 条记录，最终答复上限 48000 字节，目标等待上限 180 秒。发送结果不明时不自动重试。
- `report` 仅能为同一工作区已验证且处于 `dispatched` 的原任务提交一次 `worker_done`。接收方由 Orca 根据委派决定。它不会自动调用第三个模型。正式回报会唤醒协调者。用户能否得到总结果还取决于智能体是否按要求使用这些工具。

## 上游更新时怎样处理

| 变化 | 预期行为 |
| --- | --- |
| Claude 目录新增模型，或 Gemini 默认型号变化 | 读取当前目录，避免维护固化的模型列表。没有可信 Gemini 选项时停止该项派发 |
| 新增可选的运行时控制请求 | 按请求 ID 返回不支持，继续处理后续消息。拒绝旧附件目录授权不关闭聊天 |
| 新增高权限参数、未知启动参数、混合权限设置或畸形协议 | 停止或拒绝该请求，需审阅含义并补测试再放行 |
| Cage 新增关键检查 | 该检查也必须通过。必需字段消失、网络关闭、共享撤销或默认账号异常时停止 |
| 协作接口或工作区标识变化 | 未获得足够证据时中止派发或回报。普通模型切换不依赖侧栏 |
| Orca 改变委派文本格式 | 可能无法识别为正式委派，导致专项确认或回报不可用。新版本先用无敏感信息的测试任务核对 |
| 更新桥接 | 同目录临时文件、代码签名校验与原子替换。保留上一份不同的程序。运行中的旧会话不会自动重新启动 |

## 验证范围

开发验证环境为 macOS 27.0 Apple Silicon、Orca 1.4.329、Cage 0.2.9、Claude Code 2.1.358 与 Antigravity 1.6.7。这些是验证记录，不是要求锁定的版本。安装包包含 arm64 与 x86_64 两种架构。Intel 只做构建与签名检查，实际运行还取决于上游支持。

| 层次 | 已验证内容 | 限制 |
| --- | --- | --- |
| 离线 Go 测试 | 真实管道和模拟子进程、取消、权限过滤、身份核验、协议、安装和回退 | 不访问在线模型 |
| 原生 SDK 与真实 Cage | 账号、可用模型目录、受限聊天、旧附件授权拒绝后切模型及修改强度 | 无用户消息的控制协议检查 |
| 隔离 Orca Web 与模拟模型 | 带历史附件的同一聊天多次切换，正式 Codex → Claude → Gemini → Claude → Codex 闭环，反向 Claude 咨询 Codex，取消与单次拒绝通知 | 验证真实 Orca 编排，模型回答来自模拟服务 |
| 1.2.0 进度验证 | 展开实时计时和估算、等待摘要替换、停止后用同一会话编号恢复 | 真实 Orca Web 与模拟 Claude Code，没有用在线模型重放用户请求 |
| 受控真实联调 | Claude 提交一次短文本咨询，Gemini 回答，Claude 返回相同短码 | 只验证这一段，未用真实 Codex 付费任务验证整个链路 |

测试没有重放用户的历史消息，也没有把账号、测试聊天或临时配置放进仓库。兼容性无法覆盖所有新版本与第三方插件。

## 接口参考

- [Orca 的原生附件目录授权](https://github.com/stablyai/orca/blob/5295be1d143c49f3fa2756b27820b05b69a9fdff/src/main/claude/structured/permissions/claude-attachment-folder-grant.ts#L22-L73)
- [Orca 会话读取契约](https://github.com/stablyai/orca/blob/5295be1d143c49f3fa2756b27820b05b69a9fdff/src/shared/agent-conversations/agent-conversation-contracts.ts#L45-L71)
- [Orca 工作任务编排](https://orca.dev/docs/cli/orchestration)
- [Cage 主机命令与项目共享](https://github.com/Lee-xeo/Claude-Cage/blob/v0.2.9/internal/workbench/host_cli_project.go)
- [Codex App Server 的测试接口](https://developers.openai.com/codex/app-server/)
