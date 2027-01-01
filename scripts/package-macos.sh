#!/bin/sh
# Build a self-contained local archive. Never upload or change a profile.
set -eu
umask 077
cd "$(dirname "$0")/.."
test "$(uname -s)" = Darwin || { echo "需要 macOS、Go 和 Xcode 命令行工具。" >&2; exit 1; }
mkdir -p dist
work="$(mktemp -d "$PWD/dist/.staging.XXXXXXXX")"
trap '/bin/rm -r "$work"' EXIT
exe=orca-cage-claude
for arch in arm64 amd64; do
  CGO_ENABLED=0 GOOS=darwin GOARCH="$arch" go build -trimpath -buildvcs=false -ldflags="-s -w" -o "$work/$exe-$arch" .
done
mkdir -p "$work/bundle/bin"
binary="$work/bundle/bin/$exe"
/usr/bin/lipo -create -output "$binary" "$work/$exe-arm64" "$work/$exe-amd64"
/usr/bin/codesign --sign - --force --identifier local.orca-cage-bridge "$binary"
/usr/bin/codesign --verify --strict --all-architectures "$binary"
/usr/bin/lipo "$binary" -verify_arch arm64 x86_64
chmod 700 "$binary"
ver="$("$binary" --bridge-version | /usr/bin/awk '{print $2}')"
case "$ver" in ''|*[!0-9.]* ) exit 1 ;; esac
name="Orca-Cage-Bridge-$ver-macOS"
cp README.md LICENSE SECURITY.md "$work/bundle/"
mkdir "$work/bundle/docs"
cp docs/*.md docs/model-picker.png docs/project-picker.png docs/project-button-dialog.png docs/thinking-progress.png docs/thinking-summary.png "$work/bundle/docs/"
cp docs/快速开始.txt "$work/bundle/"
mkdir -p "$work/bundle/button/src"
cp button/README.md button/orca-plugin.json button/.gitignore button/.gitattributes "$work/bundle/button/"
cp button/src/*.mjs "$work/bundle/button/src/"
cp scripts/安装或更新.command scripts/检查连接.command scripts/恢复上一版.command scripts/启用选择项目按钮.command "$work/bundle/"
chmod 700 "$work/bundle/"*.command
mv "$work/bundle" "$work/$name"
(cd "$work/$name" && /usr/bin/shasum -a 256 "bin/$exe" ./*.command button/.gitignore button/.gitattributes button/*.* button/src/*.mjs > SHA256SUMS)
go build -trimpath -buildvcs=false -o "$work/pack" ./scripts
(cd "$work" && ./pack "$name")
mv "$work/$name.zip" dist/
(cd dist && /usr/bin/shasum -a 256 "$name.zip" > "$name.zip.sha256" && cat "$name.zip.sha256")
