# Claude Cage · 可选的 Orca 侧栏

先按[快速上手](../README.md)安装独立桥接。侧栏与桥接、选择项目按钮从 1.6.0 起同步版本。ZIP 用户可在安装器里一起启用，或单独双击 **启用Claude侧栏.command**。插件可在 Orca 右侧显示本机工作区与 Cage 共享目录的交集。切换模型、处理聊天和请求协作均不依赖侧栏。

| 操作 | 行为 |
| --- | --- |
| 刷新 | 重新读取当前本机工作区与有效共享项目 |
| 共享此目录 | 核对当前项目下的完整路径后点一次，即持续共享给 Cage。不会更换默认目录、切换聊天或发送消息 |
| 刷新用量 | 查询 Cage 默认 Claude 账号的 5 小时和 7 天用量。底部 Claude 用量可点击刷新 |
| 检查 | 核对虚拟机、网络检查、默认账号及实际挂载 |
| 打开 | 复查工作区 ID 和路径，切换到已通过检查的本机项目 |

**共享此目录** 包括隐藏文件。普通项目可能包含 Git 历史，链接工作树只共享该工作树，公共 Git 目录与终端命令留在 Mac。按钮只对可核实的本地项目出现。出现「待核对」时先刷新，在 Cage 核实结果。可在 Cage 撤销。原有纯聊天需要恢复文件工具时，向 Claude 单独发送 `使用当前项目`。

状态栏和侧栏显示已用百分比。每分钟只重读本机 Cage 已有读数，点击才向 Cage 请求更新额度。超过 15 分钟或刷新失败的读数标为缓存，过期窗口不显示旧值。关闭 Orca 自带的「检查 Claude 用量」即可，无需在 Mac 另行登录。

## 检查与安装

在仓库根目录运行以下命令。先阅读代码和权限清单，再决定是否信任。命令只检查代码和权限。

```sh
make plugin-test
/Applications/Orca.app/Contents/Resources/bin/orca plugin inspect ./plugin --json
```

如需安装侧栏，运行以下命令，由 Orca 显示授权内容。只有确认来源、版本、权限和文件指纹后，才按它给出的单次审批指引操作。插件代码从本地目录复制，更新仓库不会自动替换已经安装的副本。

```sh
/Applications/Orca.app/Contents/Resources/bin/orca plugin install ./plugin --environment local --json
```

在插件设置中停用 Claude Cage 可移除侧栏。独立桥接仍会按 Claude 的命令配置运行。

## 权限

- `workspace:read` 用来读取项目列表和当前工作区。
- `workspace:write` 用来在用户点击“打开”后调用 `workspace.open`。它还允许其他工作区写操作，插件没有使用这些能力。
- `trusted-worker` 的 Node 代码具有当前 Mac 用户权限。本插件从固定路径执行桥接的 `--projects`、`--doctor`、`--panel-status`、`--panel-share`、`--usage` 和 `--refresh-usage`。共享操作需要先显示预览，点击后复查工作区和目录。桥接只向插件返回百分比和时间等用量字段。不执行项目脚本、不发送模型消息、不写 Orca 偏好、不读取终端正文。

可查阅 [Orca 插件接口](https://github.com/stablyai/orca/blob/5295be1d143c49f3fa2756b27820b05b69a9fdff/docs/reference/plugin-host-api.md) 和[插件清单规范](https://github.com/stablyai/orca/blob/5295be1d143c49f3fa2756b27820b05b69a9fdff/docs/reference/plugin-manifest.md)。
