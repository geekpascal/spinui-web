PREFIX  ?= $(HOME)/.local
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X spinui/internal/cli.Version=$(VERSION)

.PHONY: build install uninstall run web test check fmt dist

## build: compile ./bin/spinui
build:
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/spinui .

## install: put spinui in $(PREFIX)/bin (default ~/.local/bin)
install: build
	install -d "$(PREFIX)/bin"
	install -m 0755 bin/spinui "$(PREFIX)/bin/spinui"
	@echo "Installed $(PREFIX)/bin/spinui — run 'spinui setup' next."

## uninstall: remove the installed binary (settings in ~/.config/spinui stay)
uninstall:
	rm -f "$(PREFIX)/bin/spinui"

## dist: release archives for every platform into dist/ (what install.sh downloads)
dist:
	scripts/build-release.sh $(VERSION)

## run: terminal UI for this folder
run:
	go run .

## web: browser IDE for development
web:
	go run . web

## test: the full suite against a throwaway data directory
# The browser packages take over 9 minutes on CI's Macs, and Go stops a
# package at 10 unless told otherwise.
test:
	SPINUI_DATA_DIR="$$(mktemp -d)" go test -timeout 20m ./...

## check: formatting, vet and tests
check: fmt
	go vet ./...
	$(MAKE) test

fmt:
	@test -z "$$(gofmt -l .)" || (gofmt -l . && echo "run: gofmt -w ." && exit 1)
