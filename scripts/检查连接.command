#!/bin/zsh -f
bin="$HOME/.local/bin/orca-cage-claude"
result=1
if [[ -x "$bin" && ! -L "$bin" ]]; then
  "$bin" --check
  result=$?
  if [[ $result == 0 ]]; then "$bin" --projects; fi
else
  printf '请先运行「安装或更新」。\n'
fi
if [[ -t 0 ]]; then printf '\n按回车关闭窗口。'; read -r _; fi
exit "$result"
