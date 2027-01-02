# Orca Cage Bridge

**在 Orca 里直接用虚拟机中已登录的 Claude Code。** 在 Mac 打开项目，切到 Claude，核对一次共享目录，就可以在原聊天里读代码、看差异、批准修改。Claude 的登录留在 [Cage](https://github.com/Lee-xeo/Claude-Cage) 内。

[快速上手](#快速上手) · [界面导览](#界面导览) · [安装指南](docs/install.md) · [使用与排查](docs/operations.md) · [English](docs/english.md)

> **想用一键共享和 Claude 用量？** 这两项从 **1.6.0** 开始提供。已有 1.6.0 安装包可直接使用，也可以[从 main 构建](docs/install.md#从源码安装)。[GitHub v1.4.0](https://github.com/NancyBo999/orca-cage-bridge/releases/tag/v1.4.0) 和 [npm 1.4.0](https://www.npmjs.com/package/orca-cage-bridge/v/1.4.0) 支持聊天与临时选项目，界面和下图有差异。

## 界面导览

Orca 把聊天交给 Mac 上的 `orca-cage-claude`。这个程序通过 Cage 在虚拟机里启动 Claude Code，再把回复和文件审批送回原聊天。两个可选插件分别提供侧栏和项目按钮。

[![Orca 界面示意。右侧共享当前目录，输入框选择 Claude，聊天中核对项目，底部查看用量或临时换目录](docs/interface.svg)](docs/interface.svg)

*1.6.0 界面示意，使用虚构数据。图中目录尚未共享。点击图片可放大。*

| 图中位置 | 怎么用 |
| --- | --- |
| **① 右侧 · 共享此目录** | 在 **Claude Cage** 核对完整路径，点一次即可。已共享时会显示「已共享」。 |
| **② 输入框 · 模型菜单** | 选择 Claude，例如 Opus。保持在当前项目，直接交代任务。 |
| **③ 聊天 · 当前项目** | 单独发送 `当前项目`。在 **Cage 桥接** 回执中核对实际目录和可用权限。 |
| **④ 底部 · Claude 已用** | 看 5 小时和 7 天的**已用**百分比，点击刷新。右侧可看各自的重置时间。 |
| **⑤ 底部 · 选择项目** | 只在临时处理**另一个已共享目录**时使用。发 `使用当前项目` 回到本聊天的目录。 |

## 快速上手

### 1. 准备 Mac 和 Cage

安装 [Orca 桌面版](https://github.com/stablyai/orca) 和 [Claude Cage](https://github.com/Lee-xeo/Claude-Cage)。打开 Cage，完成虚拟机与网络检查，登录 Claude，选好默认账号。先在 Cage 共享一个可信目录作为启动目录，专用空文件夹也可以。

### 2. 安装 1.6.0

**已有 macOS ZIP** 可直接解压，双击 **安装或更新.command**。提示是否一起启用插件时输入 `y` 并回车，核对 Orca 的两项授权。复制安装器显示的完整程序路径。

**从 GitHub 构建 1.6.0** 需要 Git、Xcode 命令行工具、Go 1.23+ 和 Node.js 18+。在 Mac 终端执行以下命令。构建通过后，访达会选中安装包，按上一步解压安装。

```sh
git clone --depth 1 https://github.com/NancyBo999/orca-cage-bridge.git &&
  cd orca-cage-bridge &&
  make package &&
  open -R dist/Orca-Cage-Bridge-1.6.0-macOS.zip
```

只需要现成的 1.4.0 版，可按 [ZIP 安装](docs/install.md#下载-macos-安装包) 或 [npm 安装](docs/install.md#通过-npm-安装)。已经有仓库副本时，在仓库根目录从 `make package` 开始。

### 3. 在 Orca 接通 Claude

打开 **设置 → 智能体 → Claude**，只需设置一次。

| 设置项 | 填写内容 |
| --- | --- |
| 打开方式 | **聊天（Chat）** |
| Claude 详情 → 命令 | 安装器打印的完整路径，例如 `/Users/example/.local/bin/orca-cage-claude`。请用你自己的路径 |
| 参数 | 留空 |
| 检查 Claude 用量 | **关闭**。1.6.0 侧栏从 Cage 读取用量，Mac 无需登录 Claude |

忘记路径时，在 Mac 终端执行 `printf '%s\n' "$HOME/.local/bin/orca-cage-claude"`，复制输出的那一行。

### 4. 确认 Claude 正在使用哪个项目

在 Orca 打开目标项目。右侧显示「未共享」时，核对完整路径，点击 **共享此目录**。新开本机 Claude 聊天，单独发送下面四个字。

```text
当前项目
```

看到 **Cage 桥接** 和正确路径后，再发任务。如果回执里有 **纯聊天**，说明本次连接还没有文件工具。共享后单独发 `使用当前项目`，再核对一次。使用 1.4.0 时，请先在 Cage 共享目录，再发 `选项目`。

**第一次可以只读验证。** 发给 Claude 的普通任务会使用模型额度，以下示例适用于有 README 的项目。

> 请只读当前项目的 README，告诉我项目做什么、入口在哪里、如何运行测试。先不要改文件或执行命令。

想亲自验证一次修改？[用一个独立文件试改一行代码](docs/operations.md#试改一个独立文件)，用完可在 Cage 撤销该目录的共享。

## 共享和选项目有什么区别？

**共享** 决定 Cage 能访问哪些文件。共享包含隐藏文件，持续到你在 Cage 撤销为止。只共享需要的项目目录。普通仓库可能包含 Git 历史。单独共享链接工作树时，Claude 可以读写和搜索文件，公共 Git 历史和终端命令留在 Mac。

**选择项目** 只改变当前 Claude 连接的操作目录。Orca 的工作区、终端和 Git 面板保持原样。临时选择后，Claude 只用文件工具处理目标目录。发 `退出项目` 可以回到纯聊天，已建立的共享仍保留。

| 想做什么 | 入口 |
| --- | --- |
| 了解主程序和两个插件各负责什么 | [组件与权限](docs/install.md#组件与权限) |
| 搞清楚为什么能聊却不能编辑 | [按界面提示处理](docs/operations.md#按界面提示处理) |
| 在不同聊天中复用同一份项目约定 | [项目记忆](docs/operations.md#同一项目的记忆) |
| 请 Codex 和反重力一起审查代码 | [协作示例与逐次确认](docs/operations.md#两种常见的协作方式) |
| 查看进度、停止或恢复任务 | [思考进度](docs/operations.md#看懂思考进度) · [停止后继续](docs/operations.md#停止后接着工作) |
| 查看当前版本、升级或回退 | [连接检查](docs/operations.md#第一次接通) · [更新与卸载](docs/install.md#检查更新与卸载) |

仅支持 macOS。已在 Apple Silicon 上验证，Intel 版已检查构建和签名，尚未实机验证。项目由社区独立维护，采用 [MIT 许可证](LICENSE)。

[兼容性与验证范围](docs/design.md#验证范围) · [更新记录](CHANGELOG.md) · [报告问题](https://github.com/NancyBo999/orca-cage-bridge/issues/new/choose) · [安全说明](SECURITY.md) · [参与开发](CONTRIBUTING.md)
