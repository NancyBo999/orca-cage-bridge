# Claude Cage · 可选的 Orca 侧栏

先按[快速上手](../README.md)安装独立桥接。侧栏 1.1.0 配合桥接 1.1.0 使用。插件可在 Orca 右侧显示本机工作区与 Cage 共享目录的交集。切换模型、处理聊天和请求协作均不依赖侧栏。

| 操作 | 行为 |
| --- | --- |
| 刷新 | 重新读取当前本机工作区与有效共享项目 |
| 检查 | 核对虚拟机、网络检查、默认账号及实际挂载 |
| 打开 | 复查工作区 ID 和路径，切换到已通过检查的本机项目 |

“未共享”表示当前工作区没有匹配到有效的共享路径。请检查真实路径、链接工作树和 Git 元数据。桥接对可识别的本机 Chat 提供纯聊天模式。新增和撤销文件共享由你在 Cage 中操作。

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
- `trusted-worker` 的 Node 代码具有当前 Mac 用户权限。本插件通过固定路径执行桥接的 `--projects` 和 `--doctor`，不执行工作区传入的命令，不发送模型消息，不写 Orca 偏好，不读取终端正文，不更改共享目录。

可查阅 [Orca 插件接口](https://github.com/stablyai/orca/blob/5295be1d143c49f3fa2756b27820b05b69a9fdff/docs/reference/plugin-host-api.md) 和[插件清单规范](https://github.com/stablyai/orca/blob/5295be1d143c49f3fa2756b27820b05b69a9fdff/docs/reference/plugin-manifest.md)。
