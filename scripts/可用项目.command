#!/bin/zsh -f
bin="$HOME/.local/bin/orca-cage-claude"
result=1
if [[ -x "$bin" && ! -L "$bin" ]]; then
    printf '以下内容含本机路径，请勿公开转发。\n'
    "$bin" --projects
    result=$?
else
    printf '请先运行「安装或更新」。\n'
fi
if [[ -t 0 ]]; then
    printf '\n按回车键结束。'
    read -r _
fi
exit "$result"
