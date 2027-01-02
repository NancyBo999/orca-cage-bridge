#!/bin/sh
# Build a self-contained local archive. Never upload or change a profile.
set -eu
umask 077
cd "$(dirname "$0")/.."
test "$(uname -s)" = Darwin || { echo "需要 macOS、Go 和 Xcode 命令行工具。" >&2; exit 1; }
src="$PWD"
orca="${ORCA_BIN:-/Applications/Orca.app/Contents/Resources/bin/orca}"
test -x "$orca" || { echo "需要 Orca CLI，请检查 ORCA_BIN。" >&2; exit 1; }
test ! -L dist || { echo "dist 不能是软链接。" >&2; exit 1; }
mkdir -p dist
work="$(mktemp -d "$PWD/dist/.staging.XXXXXXXX")"
trap '/bin/rm -r "$work"' EXIT
# Orca hashes generated .orca/types as well as executable content. Inspect
# clean source trees and compare against the independently allowlisted ZIP.
# Neither local previews nor generated SDK types belong in a release.
for component in button plugin; do
  test -d "$src/$component" && test ! -L "$src/$component" || exit 1
  /usr/bin/rsync -a --exclude='/.orca/' --exclude='/node_modules/' "$src/$component/" "$work/$component/"
done
button_hash="$("$orca" plugin inspect "$work/button" --json | /usr/bin/plutil -extract result.contentHash raw -)"
panel_hash="$("$orca" plugin inspect "$work/plugin" --json | /usr/bin/plutil -extract result.contentHash raw -)"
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
mv "$work/bundle" "$work/$name"
go build -trimpath -buildvcs=false -o "$work/pack" ./scripts
(cd "$work" && ./pack "$name" "$src" "$button_hash" "$panel_hash")

# Exercise what a downloader receives, including localized filenames and
# executable modes. No real profile or installed program is modified.
/usr/bin/ditto -x -k "$work/$name.zip" "$work/unpacked"
bundle="$work/unpacked/$name"
for script in "$bundle/"*.command; do
  test -x "$script"
  /bin/zsh -nf "$script"
done
"$bundle/安装或更新.command" --check
if test "$orca" = /Applications/Orca.app/Contents/Resources/bin/orca; then
  "$bundle/启用选择项目按钮.command" --check > "$work/inspection.json"
else
  "$orca" plugin inspect "$bundle/button" --json > "$work/inspection.json"
fi
test "$(/usr/bin/plutil -extract result.valid raw "$work/inspection.json")" = true
test "$(/usr/bin/plutil -extract result.contentHash raw "$work/inspection.json")" = "$button_hash" ||
  { echo "按钮源码和安装包不一致，请检查额外文件。" >&2; exit 1; }
if test "$orca" = /Applications/Orca.app/Contents/Resources/bin/orca; then
  "$bundle/启用Claude侧栏.command" --check > "$work/panel.json"
else
  "$orca" plugin inspect "$bundle/plugin" --json > "$work/panel.json"
fi
test "$(/usr/bin/plutil -extract result.valid raw "$work/panel.json")" = true
test "$(/usr/bin/plutil -extract result.contentHash raw "$work/panel.json")" = "$panel_hash" ||
  { echo "侧栏源码和安装包不一致，请检查额外文件。" >&2; exit 1; }
ORCA_CAGE_TEST_BUNDLE="$bundle/bin/$exe" go test -count=1 -run '^TestUniversalInstallation$' .
(cd "$work" && /usr/bin/shasum -a 256 "$name.zip" > "$name.zip.sha256")
mv "$work/$name.zip" "$work/$name.zip.sha256" dist/
(cd dist && /usr/bin/shasum -a 256 -c --strict "$name.zip.sha256" && cat "$name.zip.sha256")
