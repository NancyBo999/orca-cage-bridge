#!/bin/zsh -f
# Optional desktop plugin. A separate Mac confirmation binds this exact
# installation. Never pass CLI output to a shell as executable text.
set -eu
component=button
title='Claude Cage · 选择项目'
if [[ "${1:-}" == --panel ]]; then
  component=plugin
  title='Claude Cage · 侧栏和用量'
  shift
fi
if [[ "${1:-}" == --from-installer ]]; then
  shift
elif [[ $# == 0 && -t 0 ]]; then
  trap 'printf "\n按回车关闭窗口。"; read -r _ || :' EXIT
fi
cd -P -- "$(/usr/bin/dirname "$0")"
orca=/Applications/Orca.app/Contents/Resources/bin/orca
plugin="$PWD/$component"
hashfile="$component.sha256"
if [[ ! -f SHA256SUMS || -L SHA256SUMS || ! -f "$hashfile" || -L "$hashfile" ]] ||
   ! /usr/bin/grep -Eq "^[0-9a-f]{64}  ${component}[.]sha256$" SHA256SUMS ||
   ! /usr/bin/shasum -a 256 -c --strict --quiet SHA256SUMS; then
  printf '\n文件校验未通过，请重新取得完整安装包。源码用户请按对应插件的 README.md 安装。\n' >&2
  exit 1
fi
if [[ ! -x "$orca" || ! -d "$plugin" || -L "$plugin" ]]; then
  printf '\n没有找到本机 Orca 或对应插件目录。\n' >&2
  exit 1
fi
expected="$(<"$hashfile")"
local_orca_plugin_cli() {
  /usr/bin/env -i HOME="$HOME" LANG=en_US.UTF-8 PATH=/usr/bin:/bin:/usr/sbin:/sbin \
    "$orca" plugin "$@" --json
}
validate_orca_plugin() {
  /usr/bin/osascript -l JavaScript -e '
ObjC.import("Foundation")
function run(argv) {
  const data=$.NSFileHandle.fileHandleWithStandardInput.readDataToEndOfFile
  const response=JSON.parse(ObjC.unwrap($.NSString.alloc.initWithDataEncoding(data,$.NSUTF8StringEncoding)))
  const inspection=argv[1]==="inspect", e=response.error
  const d=inspection?response.result.plugin:e.data, g=d.grants, fp=d.approvalFingerprint
  const c=g.contributions
  const panel=argv[3]==="plugin"
  const key=panel?"local.claude-cage":"local.cage-project-button"
  const caps=panel?["workspace:read","workspace:write"]:["workspace:read"]
  const items=panel?
    [["panels","Claude Cage"],["commands","Claude Cage · 刷新用量"],["statusBarItems","Claude 用量"]]:
    [["commands","Claude Cage · 选择项目"],["statusBarItems","选择项目"]]
  if (d.pluginKey!==key || d.version!=="1.6.0" || g.execution!=="trusted-worker" ||
      g.capabilities.length!==caps.length || !caps.every(k=>g.capabilities.some(x=>x.kind===k)) ||
      c.length!==items.length || !items.every(v=>c.some(x=>x.kind===v[0] && x.name===v[1])))
    throw Error("插件来源或授权内容变更，请重新核对。")
  if (inspection) {
    if (response.ok!==true || response.result.valid!==true || d.needsApproval!==true ||
        !/^[a-f0-9]{64}$/.test(argv[2]) || response.result.contentHash!==argv[2]) throw Error("插件内容不一致")
    return "verified"
  }
  if (argv[1]!=="approve" || e.code!=="approval_required" || d.action!=="install" || d.isDev!==false ||
      d.source.kind!=="local-path" || d.source.path!==argv[0] || !/^ap1-[a-f0-9]{32}$/.test(fp))
    throw Error("无法验证安装请求")
  const app=Application.currentApplication()
  app.includeStandardAdditions=true
  const title=panel?"Claude Cage · 侧栏和用量":"Claude Cage · 选择项目"
  const detail=panel?
    "新增项目侧栏、刷新用量命令和底部 Claude 用量。workspace:write 可打开、重命名工作区及运行内置命令。此插件只用它打开选中的工作区。点击共享时会把显示的整个目录（含隐藏文件）持续共享给 Cage。读取默认账号的额度，点击可刷新。":
    "新增状态栏按钮「选择项目」及同名命令。点击时只读核对 Orca 选中标签、模型、Claude 配置和会话状态。空白聊天最多查一条记录。只向核对过的 Claude 聊天发送「选项目」。"
  const note="安装「"+title+"」"+d.version+"？\n\n"+
    "受信任的 Node 进程以当前 Mac 用户权限运行。workspace:read 可读工作区、路径、终端列表和智能体状态。\n\n"+
    detail+"\n\n本机来源  "+argv[0]+"\n审批指纹  "+fp
  try {
    const answer=app.displayDialog(note,{withTitle:title,buttons:["取消","安装并启用"],
      defaultButton:"取消",cancelButton:"取消",givingUpAfter:120})
    if (!answer.gaveUp && answer.buttonReturned==="安装并启用") return fp
  } catch {}
  return "cancel"
}' -- "$plugin" "$1" "$expected" "$component"
}
inspect_plugin() {
  # inspect works only on local files and rejects --environment.
  inspection="$(local_orca_plugin_cli inspect "$plugin")" || return 1
  [[ "$(printf '%s' "$inspection" | validate_orca_plugin inspect 2>/dev/null)" == verified ]]
}
if ! inspect_plugin; then
  printf '\n插件内容或权限与安装包不一致，已停止。请重新解压可信安装包并核对 Orca 版本。\n' >&2
  exit 1
fi
if [[ "$#" == 1 && "$1" == --check ]]; then
  printf '%s\n' "$inspection"
  exit 0
fi
if [[ "$#" != 0 || ! -t 0 ]]; then
  printf '\n请在访达双击这个文件，阅读权限并确认。\n' >&2
  exit 1
fi
bridge="$HOME/.local/bin/orca-cage-claude"
if [[ ! -x "$bridge" || -L "$bridge" ]]; then
  printf '\n请先运行「安装或更新.command」，再启用插件。\n' >&2
  exit 1
fi
if reply="$(local_orca_plugin_cli install "$plugin" --environment local)"; then
  printf '\nOrca 已接收安装。请在插件设置确认「%s」已启用。\n' "$title"
  exit 0
else
  result=$?
fi
if [[ "$result" != 3 ]]; then
  printf '\nOrca 未安装插件。请打开桌面版 Orca 并检查插件设置。\n' >&2
  exit "$result"
fi
approved="$(printf '%s' "$reply" | validate_orca_plugin approve 2>/dev/null)" || approved=''
if [[ "$approved" == cancel ]]; then
  printf '\n已取消，没有批准安装。\n'
  exit 0
fi
if [[ ! "$approved" =~ '^ap1-[a-f0-9]{32}$' ]]; then
  printf '\n没有收到有效的单次确认。\n' >&2
  exit 1
fi
if ! inspect_plugin || ! local_orca_plugin_cli install "$plugin" --environment local --approve "$approved" >/dev/null; then
  printf '\nOrca 未确认安装。请核对插件设置，文件变更后需要重新确认。\n' >&2
  exit 1
fi
printf '\n已安装「%s」。\n' "$title"
