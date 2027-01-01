#!/bin/sh
# Archive exactly one reviewed commit. Never add files, sign, upload or publish.
set -eu
umask 077
cd "$(dirname "$0")/.."
test "$(git rev-parse --show-toplevel)" = "$(pwd -P)" ||
  { echo "请在独立的 Git 仓库中打源码包。" >&2; exit 1; }
commit="$(git rev-parse --verify HEAD)"
git diff --quiet "$commit" -- ||
  { echo "已跟踪的文件有改动，请先核对并提交要打包的版本。" >&2; exit 1; }
ver="$(git show "$commit:bridge.go" | /usr/bin/sed -n 's/^var version = "\([0-9][0-9.]*\)"$/\1/p')"
printf '%s\n' "$ver" | /usr/bin/grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' ||
  { echo "无法从提交中核对桥接版本。" >&2; exit 1; }
test ! -L dist || { echo "dist 不能是软链接。" >&2; exit 1; }
mkdir -p dist
work="$(mktemp -d "$PWD/dist/.source.XXXXXXXX")"
trap '/bin/rm -r "$work"' EXIT
name="orca-cage-bridge-$ver-source"
git archive --format=zip --prefix="$name/" -o "$work/$name.zip" "$commit"
/usr/bin/unzip -tq "$work/$name.zip"
(cd "$work" && /usr/bin/shasum -a 256 "$name.zip" > "$name.zip.sha256")
mv "$work/$name.zip" "$work/$name.zip.sha256" dist/
(cd dist && /usr/bin/shasum -a 256 -c --strict "$name.zip.sha256" && cat "$name.zip.sha256")
printf '源码来自提交 %s，未跟踪文件不会入包。\n' "$commit"
