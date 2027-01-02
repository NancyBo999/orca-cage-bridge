#!/bin/zsh -f
set -eu
cd -P -- "$(/usr/bin/dirname "$0")"
exec ./启用选择项目按钮.command --panel "$@"
