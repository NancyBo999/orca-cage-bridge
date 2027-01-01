#!/bin/zsh -f
bin="$HOME/.local/bin/orca-cage-claude"
result=1
if [[ -x "$bin" && ! -L "$bin" ]]; then
  printf '正在检查连接，不发送用户消息，不上传报告。工作模式对应检查目录。\n'
  "$bin" --support
  result=$?
  printf '\n如需报障，请先检查内容，只复制上方以 { 开头的 JSON 行。请勿发送整个终端截图。\n'
  if [[ $result == 64 ]]; then printf '请先将桥接更新到 1.4.0 或更高版本。\n'; fi
else
  printf '请先运行「安装或更新」。\n'
fi
if [[ -t 0 ]]; then printf '\n按回车关闭窗口。'; read -r _; fi
exit "$result"
