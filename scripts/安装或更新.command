#!/bin/zsh -f
set -eu
cd "$(dirname "$0")"
program="./bin/orca-cage-claude"
if ! /usr/bin/shasum -a 256 -c SHA256SUMS; then
  printf '\n文件校验未通过，请重新取得可信的完整安装包。\n' >&2
  exit 1
fi
"$program" --install
printf '\n在 Orca 中完成一次设置\n'
printf '1. 设置 → 智能体 → Claude → 选择聊天。\n'
printf '2. 打开 Claude 详情，将命令设为下方完整路径，参数留空。\n\n%s\n\n' "$HOME/.local/bin/orca-cage-claude"
printf '3. 关闭 Orca 的 Claude 用量查询，只在 Cage 内登录。\n'
printf '4. 在 Cage 中先共享一个项目，回到 Orca 选择 Claude。\n\n'
if ! "$HOME/.local/bin/orca-cage-claude" --check; then
  printf '\n程序已安装。完成 Cage 配置后可双击「检查连接」重新检查。\n'
fi
if [[ -t 0 ]]; then printf '\n按回车关闭窗口。'; read -r _; fi
