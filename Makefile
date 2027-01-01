NAME := orca-cage-claude
export PROJECT

.PHONY: all build test smoke install package rollback plugin-test button-test
all: test build

build:
	@umask 077; mkdir -p bin; go build -buildvcs=false -trimpath -o "bin/$(NAME)" .
	@if test "$$(uname -s)" = Darwin; then \
	  /usr/bin/codesign --verify --strict "bin/$(NAME)" 2>/dev/null || /usr/bin/codesign --sign - --force "bin/$(NAME)"; \
	  /usr/bin/codesign --verify --strict "bin/$(NAME)"; \
	fi

test:
	@go vet ./...
	@go test -race -count=1 ./...

# Optional developer check using the exact SDK bundled with Orca.
smoke: build
	@node scripts/check-sdk.mjs

install: test build
	@./bin/$(NAME) --install

rollback:
	@"$$HOME/.local/bin/$(NAME)" --rollback

package: test
	@/bin/sh scripts/package-macos.sh

plugin-test: button-test
	@cd plugin && /Applications/Orca.app/Contents/Resources/bin/orca plugin types . --json && \
	  /Applications/Orca.app/Contents/Resources/bin/orca plugin validate . --json && \
	  /Applications/Orca.app/Contents/Resources/bin/orca plugin test . --json && \
	  /Applications/Orca.app/Contents/Resources/bin/orca plugin check . --json

button-test:
	@cd button && /Applications/Orca.app/Contents/Resources/bin/orca plugin validate . --json && \
	  /Applications/Orca.app/Contents/Resources/bin/orca plugin test . --json && \
	  /Applications/Orca.app/Contents/Resources/bin/orca plugin check . --json
