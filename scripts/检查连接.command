#!/bin/zsh -f
bin="$HOME/.local/bin/orca-cage-claude"
result=1
if [[ -x "$bin" && ! -L "$bin" ]]; then
  "$bin" --check
  result=$?
  printf '\n这里检查的是命令所在目录。查看完整项目路径请双击「可用项目」，报障请用「诊断报告」。\n'
else
  printf '请先运行「安装或更新」。\n'
fi
if [[ -t 0 ]]; then printf '\n按回车关闭窗口。'; read -r _; fi
exit "$result"
