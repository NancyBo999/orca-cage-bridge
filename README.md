# Orca Cage Bridge

在 **Orca 原生聊天**里用 Claude，账号和 Claude Code 留在 **Claude Cage 虚拟机**里。在原聊天里切换 Codex、Claude 和 Gemini。切到 Claude 后，可用窗口底部的 **选择项目** 按钮选择要改的代码目录。

[English](docs/english.md) · [更新与故障排查](docs/operations.md) · [设计与兼容性](docs/design.md) · [安全边界](SECURITY.md)

![Orca 输入框的原生模型菜单，已选中 Claude](docs/model-picker.png)

*隔离测试环境中的 Orca 菜单。示例模型由模拟服务提供，实际列表来自你的账号。*

## 先准备好这三项

- Mac 上已安装 [Orca](https://github.com/stablyai/orca) 和 [Claude Cage](https://github.com/Lee-xeo/Claude-Cage)。本版使用 `/Applications/Orca.app` 与 `~/Applications/Cage.app` 的内置命令。
- 打开 Cage，完成虚拟机初始化和网络检查，在里面登录并选好默认 Claude 账号。**Mac 端无需登录 Claude。**
- 在 Cage 里共享至少一个可信的项目目录。也可以先共享一个专用空文件夹。桥接只使用 Cage 已有的挂载，不会替你添加项目。

## 安装

### 拿到 macOS 安装包

1. 解压来自可信来源的 `Orca-Cage-Bridge-…-macOS.zip`，双击 **安装或更新.command**。安装器校验包内程序，安装到当前用户目录并运行连接检查。无需管理员权限。
2. 复制窗口最后显示的 **完整命令路径**。如果 macOS 阻止运行或你想先审阅代码，可以按下面的源码方式安装。预编译程序使用本机临时签名，未做 Apple 公证。
3. 打开 Orca，按下表只设置一次 Claude。已有用户更新时路径保持不变。

### 从源码安装

需要 Go 1.23 或更高版本、Xcode 命令行工具。进入仓库根目录后执行以下命令。安装会先运行测试。

```sh
make install
"$HOME/.local/bin/orca-cage-claude" --check
```

### 只配置 Orca 的 Claude

| Orca 设置 | 选择或填写 |
| --- | --- |
| 设置 → 智能体 → Claude → 打开方式 | 聊天（Chat） |
| 显示 Claude 详情 → 命令（Command） | 粘贴自检打印的绝对路径，末尾为 `/.local/bin/orca-cage-claude` |
| 参数（Arguments） | 留空，不加引号或额外的 `claude` |
| 在设置中搜索“检查 Claude 用量” | 关闭，用量和续签在 Cage 内管理 |

安装器不改 Orca 偏好或应用文件。Codex 和 Gemini 沿用原来的设置。桥接是独立可执行文件，无需安装侧栏插件，也无需常驻服务。

## 日常使用

**切换模型**　等当前回复结束，点击输入框下方的模型名，选择 Claude 和型号，接着说话。再切回 Gemini 或 Codex 也用同一个菜单。切换时由 Orca 交接对话，超长历史或只能通过 Mac 路径访问的附件可能无法带入。桥接不会重发失败的消息。

### 在当前聊天里选择项目

1. 切到 **Claude**，等上一条回复结束，点窗口底部带文件夹图标的 **选择项目**。首次使用可双击安装包中的 **启用选择项目按钮.command**，核对[插件授权](button/README.md)。未安装时可以单独发送 `选项目`。
2. 在 Mac 弹窗里核对聊天、项目名和完整路径，点 **使用此项目**。聊天里会出现「已选项目」。列表来自 Cage，找不到项目时先在 Cage 共享那个目录，再点一次按钮。
3. 在这条聊天中说明要改什么。遇到文件审批时核对目标文件与改动。想换目录，再点 **选择项目**。

按钮代发一次固定的 `选项目`，不使用输入框草稿。1.3.2 起，弹窗会显示接收请求的聊天标题和编号后六位。按钮位于桌面窗口的公共状态栏，点完请停留在当前标签，看到正确项目的回执后再发任务。

![点击按钮后打开的项目选择框，使用示例聊天和目录](docs/project-button-dialog.png)

也可以把任务放在第二行，一次发出下面两行。点 **选择并发送** 才会把任务交给 Claude。1.3.1 起可直接粘贴带制表符缩进或 Windows 换行的代码。

```text
选项目
请把欢迎标题改成“你好”，并告诉我改了哪个文件。
```

![Mac 上的项目选择框和任务预览，使用示例目录](docs/project-picker.png)

- `当前项目` 查看 Claude 现在使用的目录。单独选择、查询和退出均由本机处理，不产生模型对话。
- 单独发 `退出项目` 回到纯聊天，保留已有聊天内容。关闭、重连或切换模型后先核对项目，必要时重新选择。
- 选择只改变本次 Claude 的工作目录。Orca 的工作区、终端、其他模型与 Git 面板仍指向原目录。若需查改动，请打开所选目录的 Git 视图。
- 选中后可以读写和搜索文件。此模式关闭命令行、项目钩子和跨模型协作。需要运行测试或构建时，可在该项目的终端操作。详见[选项目和排查](docs/operations.md)。

### 查看进度和恢复工作

**查看思考进度**　从 1.2.0 起，收到 Claude 的思考开始事件后，Orca 会在原聊天里计时。点开「已思考 … 秒」即可查看项目共享状态和可用的 token 估算。Claude 返回可展示的摘要时，摘要会在同一行展开。查看[进行中的示例](docs/thinking-progress.png)和[摘要示例](docs/thinking-summary.png)，两张截图都使用本地模拟数据。

**停止后继续**　保留同一聊天和 Claude，等停止完成，再发「继续，先核对已完成的步骤和文件变化」。可以接着已有的对话和工作成果做。未完成的推理无法从计时位置续算。具体限制和关闭进度的方法见[使用说明](docs/operations.md)。

| 当前状态 | Claude 能做什么 |
| --- | --- |
| 已在 Cage 共享，实际挂载和 Git 依赖检查通过 | 聊天，在 Cage 权限内查看、修改文件及运行工具 |
| 已通过「选项目」选择目录 | 读写和搜索选中目录中的文件，遵守工具审批 |
| 当前工作区未共享且尚未选项目 | 纯聊天，使用对话和内联内容，可申请协作，无项目文件或命令工具 |
| 虚拟机、网络检查、账号、挂载或 Git 依赖异常 | 停止，等你处理。不会切到 Mac Claude |

要使用共享工作区的完整工具，请在 Orca 打开与 Cage 挂载匹配的工作区。链接工作树可能还依赖主仓库的 Git 元数据。只共享你愿意授权的范围。

### 请其他模型参与

已通过弹窗选择项目时，先发 `退出项目`。协作使用原来的 Orca 工作区。直接在对话里说明谁向谁提问。下面两句可分别发给 Claude 和 Codex。

> 请用 orca_team 的 consult 请 Gemini 给这个设计找一个反例。只讨论，不调用工具，不改文件。把它的观点和你的判断分开写。

> 请用 Orca 的 worker-start 在当前工作区把这个问题派给 Claude，让它用 orca_team 的 consult 向 Gemini 征求一个反例，再用 report 向你汇报。收到结果后由你总结。

- Claude 每次通过桥接派发前，Mac 会显示目标、工作区和完整任务。**每次单独确认**，取消或超时都不会派发。Orca 可能先弹出一次工具权限提示。两处都只选择单次允许即可。
- 目标是同一工作区的新聊天，支持 Codex 或 Antigravity 中的 Gemini。目标智能体使用自身账号和 Mac 工具权限，可能访问项目和消耗额度。即使 Claude 处于纯聊天模式，这一点也成立。
- Codex 用 `worker-start` 派给 Claude 时，Orca 先在本机建立任务。桥接核对委派后请你确认，确认才把任务交给 Claude。Claude 再请 Gemini 时会另行确认。已验证的正式委派只向原发起方回报一次。
- 这两道确认覆盖本机、同工作区的正式 Claude 委派和 Claude 的 `consult`。普通消息、手动切模型、其他智能体自行调用的工具仍由各自的原生权限管理。
- 要求模型协作不保证它一定选对工具。请检查目标聊天和回执。详细步骤见[协作与故障排查](docs/operations.md)。

## 更新后怎样检查

双击 **检查连接.command**，或在项目目录运行以下命令。检查不发送用户消息、不自动测试付费模型，也不要求分享更多目录。

```sh
"$HOME/.local/bin/orca-cage-claude" --check
"$HOME/.local/bin/orca-cage-claude" --doctor
```

`--check` 检查当前目录可用的模式、登录、模型目录及协作工具注册。`--doctor` 只在当前目录能作为共享项目使用时通过。想看已匹配的本机工作区可以运行 `--projects`，输出含本机路径，分享前请脱敏。

更新桥接时用新包运行 **安装或更新.command**。安装器保留一份不同版本的本地备份，可双击 **恢复上一版.command** 或用 `"$HOME/.local/bin/orca-cage-claude" --rollback` 恢复。已启动的进程继续运行原版本。上游若改变必需的协议字段，可能仍需升级桥接，详见[兼容性说明](docs/design.md)。

## 项目说明

这是社区开发的本地适配器，与上游产品独立维护。可选的 [Claude Cage 侧栏](https://github.com/NancyBo999/orca-cage-bridge/tree/main/plugin) 只用于查看共享状态和切换工作区。源码、测试和打包方法见[贡献指南](https://github.com/NancyBo999/orca-cage-bridge/blob/main/CONTRIBUTING.md)。

[MIT](LICENSE) · 请在共享工作目录或启用协作前阅读[安全说明](SECURITY.md)。
