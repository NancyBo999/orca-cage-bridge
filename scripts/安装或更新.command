#!/bin/zsh -f
set -eu
if [[ $# == 0 && -t 0 ]]; then
  trap 'printf "\n按回车关闭窗口。"; read -r _ || :' EXIT
fi
if (( $# > 1 )) || [[ $# == 1 && "$1" != --check ]]; then
  printf '仅支持双击安装或传入 --check 校验安装包。\n' >&2
  exit 64
fi
cd -P -- "$(/usr/bin/dirname "$0")"
program="./bin/orca-cage-claude"
if [[ ! -f SHA256SUMS || -L SHA256SUMS || -L bin || -L "$program" || ! -x "$program" ]] ||
   ! /usr/bin/grep -Eq '^[0-9a-f]{64}  bin/orca-cage-claude$' SHA256SUMS ||
   ! /usr/bin/shasum -a 256 -c --strict --quiet SHA256SUMS ||
   ! /usr/bin/lipo "$program" -verify_arch arm64 x86_64 ||
   ! /usr/bin/codesign --verify --strict --all-architectures "$program"; then
  printf '\n文件、架构或签名校验未通过，请重新取得可信的完整安装包。源码用户请在仓库根目录执行 make install。\n' >&2
  exit 1
fi
if [[ $# == 1 ]]; then
  printf '已通过完整性、架构和签名检查，未执行安装。\n'
  exit 0
fi
"$program" --install
if ! "$HOME/.local/bin/orca-cage-claude" --check; then
  printf '\n程序已安装。完成 Cage 配置后可双击「检查连接」重新检查。\n'
fi
printf '\n在 Orca 中完成一次设置\n'
printf '1. 设置 → 智能体 → Claude → 选择聊天。关闭 Orca 自带的 Claude 用量查询。侧栏从 Cage 读取，登录只在 Cage 内完成。\n'
printf '2. 打开 Claude 详情，把下方完整路径粘贴到命令栏，参数留空。\n'
printf '3. 在 Cage 完成初始配置，设置后新开 Claude 聊天。\n'
printf '4. 可单独运行「启用选择项目按钮.command」和「启用Claude侧栏.command」。\n'
printf '\n复制这行到 Claude 命令栏\n%s\n' "$HOME/.local/bin/orca-cage-claude"

if [[ -t 0 && -t 1 ]]; then
  printf '\n同时安装或更新选择项目、侧栏和 Claude 用量？Orca 会分别核对两项授权。[y/N] '
  if read -r answer && [[ "$answer" == [yY] ]]; then
    ./启用选择项目按钮.command --from-installer
    ./启用Claude侧栏.command --from-installer
  fi
fi
