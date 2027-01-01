#!/bin/zsh -f
"$HOME/.local/bin/orca-cage-claude" --projects
result=$?
if [[ -t 0 ]]; then
    printf '\n按回车键结束。'
    read -r _
fi
exit "$result"
