#!/bin/zsh -f
set -u
bin="$HOME/.local/bin/orca-cage-claude"
if [[ ! -t 0 ]]; then printf '自动化环境请直接运行 orca-cage-claude --rollback。\n' >&2; exit 1; fi
if [[ ! -x "$bin" || -L "$bin" ]]; then
  printf '没有找到可用的桥接程序。按回车退出。'
  read -r _
  exit 1
fi
printf '当前版本为 '
"$bin" --bridge-version || exit 1
printf '\n将换回安装前保留的上一版。聊天记录、Cage 共享和 Orca 配置不会改变。\n输入 Y 并按回车继续，其他输入将取消。'
read -r answer
if [[ "$answer" != Y && "$answer" != y ]]; then printf '\n已取消。\n'; exit 0; fi
result=0
if "$bin" --rollback; then
  "$bin" --bridge-version
else
  result=$?
fi
printf '\n按回车关闭窗口。'
read -r _
exit "$result"
