# 在 Mac 上安装 Orca Cage Bridge

[项目首页](../README.md) · [界面导览](../README.md#界面导览) · [使用与排查](operations.md) · [English](english.md)

**装好后应该看到什么？** 在本机 Claude 聊天里单独发 `当前项目`，可以看到 **Cage 桥接**、项目路径和访问状态。启用 1.6.0 的两个插件后，还会看到右侧 Claude Cage 面板与窗口底部的 Claude 用量、选择项目。

[![1.6.0 界面示意，右侧为项目共享和用量，底部有模型和项目入口](interface.svg)](../README.md#界面导览)

## 1. 准备 Orca 和 Cage

1. 安装 [Orca 桌面版](https://github.com/stablyai/orca) 和 [Claude Cage](https://github.com/Lee-xeo/Claude-Cage)。本版使用 `/Applications/Orca.app` 与 `~/Applications/Cage.app` 内的命令。
2. 打开 Cage，完成虚拟机初始化、网络检查和 Claude 登录，选好默认账号。
3. 在 Cage 中至少共享一个可信目录。要改代码就共享目标项目。只想试聊天，可以先共享一个专用空文件夹。请只共享必要范围。

开发时在 Apple Silicon 上验证过 Orca 1.4.329、Cage 0.2.9 和 Claude Code 2.1.358。Intel 版完成了构建和签名检查，尚未实机验证。[详细兼容性](design.md#验证范围)

## 2. 选一种安装方式

| 你想安装什么 | 从哪里开始 |
| --- | --- |
| 已有 **1.6.0 macOS ZIP** | [解压并启用插件](#安装-160-完整包)，无需安装开发工具 |
| 需要图中的 **1.6.0** 功能，手上只有 GitHub 仓库 | [从源码安装](#从源码安装)，可生成同版双架构安装包 |
| 想直接试用已发布的 **1.4.0** | [macOS ZIP](#下载-macos-安装包) 或 [npm](#通过-npm-安装)。在 Cage 里手动共享，回到聊天发 `选项目` |

请使用日常 Mac 账号，无需 `sudo`。主程序装到 `~/.local/bin/orca-cage-claude`。包内程序采用临时签名，未经 Apple 公证。若 macOS 阻止运行，请按[苹果的说明](https://support.apple.com/zh-cn/102445)核对来源，或从审阅过的源码构建。

### 安装 1.6.0 完整包

1. 在访达完整解压 `Orca-Cage-Bridge-1.6.0-macOS.zip`，打开解压出的文件夹。看见 `bin`、`button`、`plugin` 和 **安装或更新.command** 才是安装包。只有 `Makefile` 和 `.go` 文件的下载项是源码。
2. 双击 **安装或更新.command**。按提示输入 `y` 并回车，可一起启用两个插件。Orca 会分别列出来源和权限，请逐项核对。只需要聊天时也可以跳过插件。
3. 复制安装器显示的完整路径，继续[第 3 步](#3-在-orca-配置-claude)。首次安装或更换版本后，在新的聊天中验证。

### 从源码安装

准备好 Git、[Go 1.23+](https://go.dev/doc/install)、[Node.js 18+](https://nodejs.org/) 和 Xcode 命令行工具。可用 `xcode-select -p` 检查开发工具，缺少时运行 `xcode-select --install`。打包还会使用 Orca 自带的本机 CLI。

在一个没有同名子目录的文件夹打开终端。已有 main 源码的用户可直接在仓库根目录执行最后两行。

```sh
git clone --depth 1 https://github.com/NancyBo999/orca-cage-bridge.git &&
  cd orca-cage-bridge &&
  make package &&
  open -R dist/Orca-Cage-Bridge-1.6.0-macOS.zip
```

`make package` 执行测试、构建并检查双架构安装包。看到 ZIP 校验通过后，按[安装完整包](#安装-160-完整包)操作。不要从仓库的 `scripts` 目录直接双击脚本，那里还没有配套的二进制和校验文件。

只想安装主程序时，可以在源码根目录运行 `make install`。这条路径只构建当前架构，不需要 Node.js，也不会启用插件。选择这种方式的用户可直接转到[第 3 步](#3-在-orca-配置-claude)。

### 下载 macOS 安装包

1. 在 [v1.4.0 发布页](https://github.com/NancyBo999/orca-cage-bridge/releases/tag/v1.4.0) 下载 [macOS ZIP](https://github.com/NancyBo999/orca-cage-bridge/releases/download/v1.4.0/Orca-Cage-Bridge-1.4.0-macOS.zip) 和 [SHA-256 文件](https://github.com/NancyBo999/orca-cage-bridge/releases/download/v1.4.0/Orca-Cage-Bridge-1.4.0-macOS.zip.sha256)。保留原文件名，放在同一个文件夹。GitHub 的 `Source code` 下载项只含源码。
2. 在该文件夹打开终端，执行下方命令。看到 `OK` 后再继续。校验不符时停止使用该文件，从可信来源重新下载。摘要能检查文件是否一致，不能单独证明发布者身份。
3. 在访达双击 ZIP 完整解压，打开解压后的文件夹，双击 **安装或更新.command**。不要把单个脚本移出文件夹。安装窗口最后会单独打印一行路径，复制它。

```sh
shasum -a 256 -c Orca-Cage-Bridge-1.4.0-macOS.zip.sha256
```

### 通过 npm 安装

本节固定安装 **1.4.0**，支持 `button`，没有 `panel` 命令。需要 [Node.js](https://nodejs.org/) 18 或更新版本和 npm。确认 `node --version` 和 `npm --version` 都能运行。

```sh
npm install -g orca-cage-bridge@1.4.0
orca-cage-bridge verify
orca-cage-bridge install
```

第一行安装 [npm 命令](https://www.npmjs.com/package/orca-cage-bridge)，没有安装钩子。第二行校验内置压缩包、架构和签名。第三行才安装桥接并检查 Cage 连接。看到完整路径后，继续[第 3 步](#3-在-orca-配置-claude)。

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

## 4. 确认连接和目录

1. 打开目标项目，新建本机 Claude 聊天，选择一个 Claude 模型。旧连接可能仍在使用之前的启动命令。
2. 单独发送 `当前项目`。看到 **Cage 桥接** 后，核对回执中的完整目录。看到「纯聊天」表示已接通，当前连接尚未启用文件工具。
3. **1.6.0** 在右侧打开 **Claude Cage**。若显示「未共享」，核对路径后点 **共享此目录**。若之前已处于纯聊天，单独发 `使用当前项目`。没有安装侧栏时也能用这条命令，在 Mac 弹窗里确认共享。
4. **1.4.0** 请在 Cage 先共享目标目录，回到 Claude 聊天单独发 `选项目`，点击 **使用此项目**，等到 **已选项目** 回执。
5. 路径一致后，可[试改一个独立文件](operations.md#试改一个独立文件)。普通任务可能消耗模型额度。

想先检查连接而不发送聊天内容，在 Mac 终端运行以下两行。第一行显示桥接版本，第二行检查 Cage 网络、账号、挂载和模型握手。检查所在的目录与聊天所在目录可能不同。

```sh
"$HOME/.local/bin/orca-cage-claude" --bridge-version
"$HOME/.local/bin/orca-cage-claude" --check
```

## 组件与权限

这是一个项目。主程序连接 Orca 和 Cage，两个可选插件负责不同的界面。1.6.0 起三者共用同一版本号。早期的 1.0.1 是插件版本号。更新主程序后，请同时检查 Orca 插件设置里的版本。

| 组件 | 在哪里看到 | 单独安装或补装 |
| --- | --- | --- |
| 主程序 `orca-cage-claude` | Claude 聊天内的 **Cage 桥接** 回执、文件审批和模型菜单 | **安装或更新.command**，再设置 Claude 命令 |
| [Claude Cage 侧栏](../plugin/README.md) | 右侧共享目录、检查与打开，底部 Claude 用量 | **启用Claude侧栏.command**，或在 1.6.0 npm 工具中运行 `orca-cage-bridge panel` |
| [Claude Cage · 选择项目](../button/README.md) | 窗口底部的文件夹按钮 | **启用选择项目按钮.command**，或运行 `orca-cage-bridge button` |

插件以当前 Mac 用户权限运行受信任的 Node 代码。两者都申请 `workspace:read`。侧栏额外申请 `workspace:write` 来打开所选工作区。新建共享需要你在侧栏点击或在 Mac 的首次使用弹窗中明确选择共享。共享包含隐藏文件，保留到你在 Cage 撤销为止。

随时可在 Orca 插件设置中停用其中一个插件。聊天内的 `当前项目`、`选项目`、`使用当前项目` 和 `退出项目` 由 1.6.0 主程序直接处理。

## 检查、更新与卸载

- **检查连接**　运行 `"$HOME/.local/bin/orca-cage-claude" --check`，或双击 **检查连接.command**。检查不发送用户消息。要检查特定项目，请在该目录中运行 `"$HOME/.local/bin/orca-cage-claude" --doctor`。
- **更新**　先看 `"$HOME/.local/bin/orca-cage-claude" --bridge-version`。如果要使用 1.6.0，请运行该版本解压后的 **安装或更新.command** 并选择所需插件。npm 用户先用 `npm view orca-cage-bridge version` 核对公开版本，避免用旧包覆盖已安装的新版。更新后新开 Claude 聊天。
- **回退**　若已保存上一版，运行 `"$HOME/.local/bin/orca-cage-claude" --rollback`，或双击 **恢复上一版.command**。回退范围只包括主程序。
- **卸载**　`npm uninstall -g orca-cage-bridge` 只移除 npm 工具。完整移除请先结束 Claude 任务，在 Orca 中停用侧栏、按钮和自定义命令，再按[停用与卸载](operations.md#停用与卸载)移除主程序与备份。无需删除 Cage 数据。

## 没有按预期工作

| 现象 | 先检查 |
| --- | --- |
| `command not found: orca-cage-bridge` | 执行 `npm prefix -g`，检查该目录的 `bin` 是否在 `PATH` 中。也可运行 `"$(npm prefix -g)/bin/orca-cage-bridge" install` |
| 安装完成，连接检查未通过 | 核对两个应用的位置、Cage 网络、登录、共享和实际挂载。修复后重跑 `--check`，无需重复安装 |
| `当前项目` 被当成普通对话 | 检查是否选择了本机 Claude、命令是否为正确的绝对路径。更改命令后新开聊天 |
| 看到「纯聊天」或目标项目不在列表里 | 在 Cage 核对共享目录和 Git 工作树依赖，再发 `选项目`。终端检查显示的是检查命令所在的目录 |
| 找不到「共享此目录」或 Claude 用量 | 核对主程序和 Claude Cage 侧栏均为 1.6.0。已共享时按钮会收起。其他情况请看[状态说明](operations.md#按界面提示处理) |
| 未看到底部按钮 | 在 Orca 插件设置核对是否已启用。也可从命令面板找「Claude Cage · 选择项目」，或直接发 `选项目` |

更多情况见[故障排查](operations.md#故障排查)。公开报障时，只提供自己核对过的 `"$HOME/.local/bin/orca-cage-claude" --support` 单行 JSON。不要贴终端整屏、日志、账号、真实路径、审批指纹或聊天内容。
