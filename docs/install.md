# 在 Mac 上安装 Orca Cage Bridge

[项目首页](../README.md) · [English](english.md) · [使用与排查](operations.md) · [安全说明](../SECURITY.md)

安装后，Orca 通过本机的 `orca-cage-claude` 启动虚拟机内的 Claude Code。无需在 Mac 上安装或登录 Claude Code。以下步骤适用于桥接 1.4.0 和可选按钮 1.0.1。想先试着改一个独立文件，可以跟着[首页示例](../README.md#快速上手)操作。

## 1. 准备 Orca 和 Cage

1. 安装 [Orca 桌面版](https://github.com/stablyai/orca) 和 [Claude Cage](https://github.com/Lee-xeo/Claude-Cage)。本版使用 `/Applications/Orca.app` 与 `~/Applications/Cage.app` 内的命令。
2. 打开 Cage，完成虚拟机初始化、网络检查和 Claude 登录，选好默认账号。
3. 在 Cage 中至少共享一个可信目录。要改代码就共享目标项目。只想试聊天，可以先共享一个专用空文件夹。请只共享必要范围。

开发时在 Apple Silicon 上验证过 Orca 1.4.329、Cage 0.2.9 和 Claude Code 2.1.358。Intel 版完成了构建和签名检查，尚未实机验证。[详细兼容性](design.md#验证范围)

## 2. 选一种安装方式

| 你已有的环境 | 推荐方式 |
| --- | --- |
| 有 Node.js 18+ 和 npm | [通过 npm 安装](#通过-npm-安装) |
| 想双击安装，无需 Node.js 或 Go | [下载 macOS 安装包](#下载-macos-安装包) |
| 想审阅代码或自行构建 | [从源码安装](#从源码安装) |

在 **Mac 终端** 使用日常账号操作。三种方式都把主程序装到 `~/.local/bin/orca-cage-claude`，无需 `sudo`。预编译程序为临时签名，未经 Apple 公证。若 macOS 阻止运行，请按[苹果的安全说明](https://support.apple.com/zh-cn/102445)核对来源，或从审阅过的源码构建。

### 通过 npm 安装

需要 [Node.js](https://nodejs.org/) 18 或更新版本和 npm。确认 `node --version` 和 `npm --version` 都能运行。

```sh
npm install -g orca-cage-bridge
orca-cage-bridge verify
orca-cage-bridge install
```

第一行安装 [npm 命令](https://www.npmjs.com/package/orca-cage-bridge)，没有安装钩子。第二行校验内置压缩包、架构和签名。第三行才安装桥接并检查 Cage 连接。看到完整路径后，继续下方的 **第 3 步**。

<details>
<summary>全局安装没有权限、镜像未同步，或想离线安装</summary>

没有全局写权限时，可在一个自己拥有的目录中安装工具。以下命令在独立目录里运行，不改变全局 npm 设置。

```sh
mkdir -p "$HOME/.local/share/orca-cage-installer"
cd "$HOME/.local/share/orca-cage-installer"
npm install --prefix "$PWD" --no-save --ignore-scripts orca-cage-bridge@1.4.0
./node_modules/.bin/orca-cage-bridge install
```

同一目录中，运行 `./node_modules/.bin/orca-cage-bridge button` 即可启用按钮。

若镜像找不到版本，可只为这次下载指定官方仓库。

```sh
npm install -g orca-cage-bridge@1.4.0 --registry=https://registry.npmjs.org/
```

也可以让 npm 从 GitHub Release 下载指定版本。安装后仍需运行 `orca-cage-bridge install`。

```sh
npm install -g https://github.com/NancyBo999/orca-cage-bridge/releases/download/v1.4.0/orca-cage-bridge-1.4.0.tgz
```

如需离线安装，可在另一台设备从 [GitHub 下载 npm 包](https://github.com/NancyBo999/orca-cage-bridge/releases/download/v1.4.0/orca-cage-bridge-1.4.0.tgz)和[对应校验值](https://github.com/NancyBo999/orca-cage-bridge/releases/download/v1.4.0/orca-cage-bridge-1.4.0.tgz.sha256)。将两者放在同一个目录，从该目录执行以下命令。安装工具内含完整 macOS 包。连接检查和实际使用 Claude 仍需 Cage 网络可用。

```sh
shasum -a 256 -c orca-cage-bridge-1.4.0.tgz.sha256 &&
  npm install -g --offline --ignore-scripts --no-audit ./orca-cage-bridge-1.4.0.tgz
orca-cage-bridge verify
orca-cage-bridge install
```

</details>

### 下载 macOS 安装包

1. 在 [v1.4.0 发布页](https://github.com/NancyBo999/orca-cage-bridge/releases/tag/v1.4.0) 下载 [macOS ZIP](https://github.com/NancyBo999/orca-cage-bridge/releases/download/v1.4.0/Orca-Cage-Bridge-1.4.0-macOS.zip) 和 [SHA-256 文件](https://github.com/NancyBo999/orca-cage-bridge/releases/download/v1.4.0/Orca-Cage-Bridge-1.4.0-macOS.zip.sha256)。保留原文件名，放在同一个文件夹。GitHub 的 `Source code` 下载项只含源码。
2. 在该文件夹打开终端，执行下方命令。看到 `OK` 后再继续。校验不符时停止使用该文件，从可信来源重新下载。摘要能检查文件是否一致，不能单独证明发布者身份。
3. 在访达双击 ZIP 完整解压，打开解压后的文件夹，双击 **安装或更新.command**。不要把单个脚本移出文件夹。安装窗口最后会单独打印一行路径，复制它。

```sh
shasum -a 256 -c Orca-Cage-Bridge-1.4.0-macOS.zip.sha256
```

### 从源码安装

需要 Git、[Go 1.23+](https://go.dev/doc/install) 和 Xcode 命令行工具。可以用 `xcode-select -p` 检查开发工具，缺少时运行 `xcode-select --install` 并完成系统安装。

```sh
git clone --branch v1.4.0 --depth 1 https://github.com/NancyBo999/orca-cage-bridge.git
cd orca-cage-bridge
make install
"$HOME/.local/bin/orca-cage-claude" --check
```

`make install` 会先做代码检查和测试，构建当前架构的主程序并安装。已下载[源码包](https://github.com/NancyBo999/orca-cage-bridge/releases/download/v1.4.0/orca-cage-bridge-1.4.0-source.zip)的用户，从解压后含 `Makefile` 的目录运行最后两行即可。源码目录中的 `scripts/*.command` 只用于打包。

## 3. 在 Orca 配置 Claude

打开 **设置 → 智能体 → Claude**。只需要修改 Claude，其他模型保留原设置。

| 设置项 | 填写内容 |
| --- | --- |
| 打开方式 | 选择 **聊天（Chat）** |
| 显示 Claude 详情 → 命令（Command） | 粘贴安装器输出的完整绝对路径，末尾为 `/.local/bin/orca-cage-claude` |
| 参数（Arguments） | 留空 |
| 在设置里搜索「检查 Claude 用量」 | 关闭，登录与续签由 Cage 管理 |

**不要在命令栏填 `orca-cage-bridge`、`npm`、`~` 或 `$HOME`。** npm 提供安装工具，Orca 直接运行安装好的主程序。不加引号、参数或前缀。若没记下路径，复制以下命令的输出。

```sh
printf '%s\n' "$HOME/.local/bin/orca-cage-claude"
```

## 4. 验证并选择项目

1. **新开一条本机 Claude 聊天**。已有连接可能仍在运行旧命令。单独发 `当前项目`，看到 **Cage 桥接** 开头的回复即可。显示「纯聊天」表示尚未获得当前工作区的文件工具。
2. 发送 `选项目`。核对 Mac 弹窗里的聊天标题、编号末六位和完整路径，选择要编辑的 Cage 共享目录，点 **使用此项目**。等聊天显示 **已选项目** 再发任务。
3. 先试一句「请阅读 README，概括项目入口，先不要修改文件」。核对路径后再让 Claude 修改代码，按 Orca 提示逐次检查文件和差异。普通任务会使用模型额度。
4. 需要换目录时再次选择。单独发 `退出项目` 回到纯聊天。切换模型或重连后，先用 `当前项目` 核对。三个独立项目命令都由桥接在本机处理。

<p align="center">
  <img src="project-button-dialog.png" width="525" alt="项目选择框内的聊天标识、示例目录和使用此项目按钮">
</p>

**需要运行测试或构建时**，在 Orca 打开与 Cage 挂载匹配的项目工作区，新开 Claude 聊天，或在所选项目的终端运行命令。弹窗选择的模式限文件读写和搜索，不能运行 Shell，也不会切换原终端、Git 面板和其他模型的目录。切换不会清除历史，保密范围不同请另开聊天。

## 5. 可选的「选择项目」按钮

| 安装来源 | 如何启用 |
| --- | --- |
| npm 全局命令 | 在 Mac 的交互式终端运行 `orca-cage-bridge button` |
| macOS ZIP | 双击 **启用选择项目按钮.command** |
| 源码 | 按[按钮源码安装步骤](../button/README.md#检查与安装)核对清单和授权 |

这是单独的本地插件。它以当前 Mac 用户权限运行受信任的 Node 进程，申请 `workspace:read`。核对插件名 **Claude Cage · 选择项目**、来源、权限和单次指纹后，决定是否安装。主程序不会自动安装或更新按钮。

切到 Claude，等回复和审批结束，点窗口底部 **选择项目**。请停留在当前标签，核对弹窗。按钮只代发 `选项目`，不会发送草稿。若看到「请查看聊天」或「已排队」，先看聊天、队列和已有弹窗，避免重复提交。

## 检查、更新与卸载

- **检查连接**　运行 `"$HOME/.local/bin/orca-cage-claude" --check`，或双击 **检查连接.command**。检查不发送用户消息。要检查特定项目，请在该目录中运行 `"$HOME/.local/bin/orca-cage-claude" --doctor`。
- **更新**　npm 用户依次运行 `npm install -g orca-cage-bridge@latest` 和 `orca-cage-bridge install`。ZIP 用户用新版 **安装或更新.command**。按钮需要单独更新。保持命令路径不变，新开 Claude 聊天生效。
- **回退**　若已保存上一版，运行 `"$HOME/.local/bin/orca-cage-claude" --rollback`，或双击 **恢复上一版.command**。回退范围只包括主程序。
- **卸载**　`npm uninstall -g orca-cage-bridge` 只移除 npm 工具。完整移除请先结束 Claude 任务，在 Orca 中停用按钮和自定义命令，再按[停用与卸载](operations.md#停用与卸载)移除主程序与备份。无需删除 Cage 数据。

## 没有按预期工作

| 现象 | 先检查 |
| --- | --- |
| `command not found: orca-cage-bridge` | 执行 `npm prefix -g`，检查该目录的 `bin` 是否在 `PATH` 中。也可运行 `"$(npm prefix -g)/bin/orca-cage-bridge" install` |
| 安装完成，连接检查未通过 | 核对两个应用的位置、Cage 网络、登录、共享和实际挂载。修复后重跑 `--check`，无需重复安装 |
| `当前项目` 被当成普通对话 | 检查是否选择了本机 Claude、命令是否为正确的绝对路径。更改命令后新开聊天 |
| 看到「纯聊天」或目标项目不在列表里 | 在 Cage 核对共享目录和 Git 工作树依赖，再发 `选项目`。终端检查显示的是检查命令所在的目录 |
| 未看到底部按钮 | 在 Orca 插件设置核对是否已启用。也可从命令面板找「Claude Cage · 选择项目」，或直接发 `选项目` |

更多情况见[故障排查](operations.md#故障排查)。公开报障时，只提供自己核对过的 `"$HOME/.local/bin/orca-cage-claude" --support` 单行 JSON。不要贴终端整屏、日志、账号、真实路径、审批指纹或聊天内容。
