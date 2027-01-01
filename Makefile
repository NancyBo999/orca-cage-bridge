NAME := orca-cage-claude
ORCA_BIN ?= /Applications/Orca.app/Contents/Resources/bin/orca
export PROJECT ORCA_BIN

.PHONY: all build test smoke install package source rollback plugin-test button-test button-inspect require-orca require-macos release-check npm-package npm-test
all: test build

require-macos:
	@test "$$(uname -s)" = Darwin || { echo "仅支持 macOS。需要 Go 和 Xcode 命令行工具。" >&2; exit 1; }

require-orca: require-macos
	@test -x "$$ORCA_BIN" && test -f "$$ORCA_BIN" || { echo "找不到 Orca CLI，请用 ORCA_BIN 指定可执行文件的绝对路径。" >&2; exit 1; }

build: require-macos
	@umask 077; mkdir -p bin; go build -buildvcs=false -trimpath -o "bin/$(NAME)" .
	@if test "$$(uname -s)" = Darwin; then \
	  /usr/bin/codesign --verify --strict "bin/$(NAME)" 2>/dev/null || /usr/bin/codesign --sign - --force "bin/$(NAME)"; \
	  /usr/bin/codesign --verify --strict "bin/$(NAME)"; \
	fi

test: require-macos
	@go vet ./...
	@go test -race -count=1 ./...

# Optional developer check using the exact SDK bundled with Orca.
smoke: build
	@node scripts/check-sdk.mjs

install: require-macos test build
	@./bin/$(NAME) --install

rollback: require-macos
	@"$$HOME/.local/bin/$(NAME)" --rollback

package: require-orca test button-test
	@/bin/sh scripts/package-macos.sh

source: require-macos
	@/bin/sh scripts/package-source.sh

npm-test: require-macos
	@node --test scripts/npm-cli.test.cjs

npm-package: package npm-test
	@node scripts/package-npm.mjs

release-check: plugin-test npm-package
	@echo "已验证主程序、两个可选插件、macOS 安装包和 npm 离线安装。未改日常配置或上传。"

plugin-test: button-test
	@cd plugin && "$$ORCA_BIN" plugin types . --json && \
	  "$$ORCA_BIN" plugin validate . --json && \
	  "$$ORCA_BIN" plugin test . --json && \
	  "$$ORCA_BIN" plugin check . --json

button-test: require-orca
	@cd button && "$$ORCA_BIN" plugin validate . --json && \
	  "$$ORCA_BIN" plugin test . --json && \
	  "$$ORCA_BIN" plugin check . --json

button-inspect: require-orca
	@"$$ORCA_BIN" plugin inspect ./button --json
