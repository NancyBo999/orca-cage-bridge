#!/bin/zsh -f
# Optional desktop plugin. A separate Mac confirmation binds this exact
# installation. Never pass CLI output to a shell as executable text.
set -eu
cd "$(dirname "$0")"
orca=/Applications/Orca.app/Contents/Resources/bin/orca
plugin="$PWD/button"
if ! /usr/bin/shasum -a 256 -c SHA256SUMS; then
  printf '\n文件校验未通过，请重新取得完整安装包。\n' >&2
  exit 1
fi
if [[ ! -x "$orca" || ! -d "$plugin" || -L "$plugin" ]]; then
  printf '\n没有找到本机 Orca 或安装包里的 button 目录。\n' >&2
  exit 1
fi
local_orca_button_cli() {
  /usr/bin/env -i HOME="$HOME" LANG=en_US.UTF-8 PATH=/usr/bin:/bin:/usr/sbin:/sbin \
    "$orca" plugin "$@" --environment local --json
}
if [[ "$#" == 1 && "$1" == --check ]]; then
  "$orca" plugin inspect "$plugin" --json
  exit
fi
if [[ "$#" != 0 || ! -t 0 ]]; then
  printf '\n请在访达双击这个文件，阅读权限并确认。\n' >&2
  exit 1
fi
if [[ ! -x "$HOME/.local/bin/orca-cage-claude" ]]; then
  printf '\n请先运行「安装或更新.command」，再启用按钮。\n' >&2
  exit 1
fi
if reply="$(local_orca_button_cli install "$plugin")"; then
  printf '\nOrca 已接收安装。请在插件设置确认「Claude Cage · 选择项目」已启用。\n'
  exit 0
else
  result=$?
fi
if [[ "$result" != 3 ]]; then
  printf '\nOrca 未安装按钮。请打开桌面版 Orca 并检查插件设置。\n' >&2
  exit "$result"
fi
approved="$(printf '%s' "$reply" | /usr/bin/osascript -l JavaScript -e '
ObjC.import("Foundation")
function run(argv) {
  const data=$.NSFileHandle.fileHandleWithStandardInput.readDataToEndOfFile
  const response=JSON.parse(ObjC.unwrap($.NSString.alloc.initWithDataEncoding(data,$.NSUTF8StringEncoding)))
  const e=response.error, d=e.data, g=d.grants, fp=d.approvalFingerprint
  const c=g.contributions
  if (e.code!=="approval_required" || d.action!=="install" || d.isDev!==false ||
      d.pluginKey!=="local.cage-project-button" || d.source.kind!=="local-path" ||
      d.source.path!==argv[0] || !/^ap1-[a-f0-9]{32}$/.test(fp) ||
      g.execution!=="trusted-worker" || g.capabilities.length!==1 || g.capabilities[0].kind!=="workspace:read" ||
      c.length!==2 || !c.some(x=>x.kind==="commands" && x.name==="Claude Cage · 选择项目") ||
      !c.some(x=>x.kind==="statusBarItems" && x.name==="选择项目")) throw Error("插件来源或授权内容变更，请重新核对。")
  const app=Application.currentApplication()
  app.includeStandardAdditions=true
  const note="安装「Claude Cage · 选择项目」"+d.version+"？\n\n"+
    "新增状态栏按钮「选择项目」及同名命令。受信任的 Node 进程以当前 Mac 用户权限运行。\n\n"+
    "workspace:read 可读工作区、路径、终端列表和智能体状态。点击时只读核对 Orca 选中标签、Claude 配置与会话状态。空白聊天最多查一条记录。只向核对过的 Claude 聊天发送「选项目」。\n\n"+
    "本机来源  "+argv[0]+"\n审批指纹  "+fp
  try {
    const answer=app.displayDialog(note,{withTitle:"启用项目按钮",buttons:["取消","安装并启用"],
      defaultButton:"取消",cancelButton:"取消",givingUpAfter:120})
    if (!answer.gaveUp && answer.buttonReturned==="安装并启用") return fp
  } catch {}
  return "cancel"
}' -- "$plugin")"
if [[ "$approved" == cancel ]]; then
  printf '\n已取消，没有批准安装。\n'
  exit 0
fi
if [[ ! "$approved" =~ '^ap1-[a-f0-9]{32}$' ]]; then
  printf '\n没有收到有效的单次确认。\n' >&2
  exit 1
fi
if ! local_orca_button_cli install "$plugin" --approve "$approved" >/dev/null; then
  printf '\nOrca 未确认安装。请核对插件设置，文件变更后需要重新确认。\n' >&2
  exit 1
fi
printf '\n项目按钮已安装。切到本机 Claude 聊天，点击窗口底部「选择项目」。\n'
