#!/bin/sh
# Install the spinui command from source.
#
#   ./install.sh                      build this checkout into ~/.local/bin
#   PREFIX=/usr/local ./install.sh    install somewhere else
#   curl -fsSL https://raw.githubusercontent.com/geekpascal/spinui-web/main/install.sh | sh
#                                     clone the repository first, then build
#
# Needs Go (https://go.dev/dl) and git. Nothing here needs sudo unless PREFIX
# points at a system directory.
set -eu

REPO_URL="${SPINUI_REPO:-https://github.com/geekpascal/spinui-web.git}"
PREFIX="${PREFIX:-$HOME/.local}"
BIN_DIR="$PREFIX/bin"

if [ -t 1 ]; then B='\033[1m' V='\033[1;35m' G='\033[32m' R='\033[31m' N='\033[0m'; else B='' V='' G='' R='' N=''; fi
bold() { printf "${B}%s${N}" "$1"; }
info() { printf '  %s\n' "$1"; }
fail() { printf "\n  ${R}✗${N} %s\n\n" "$1" >&2; exit 1; }

printf "\n  ${V}◆ SpinUI${N} installer\n\n"

command -v go >/dev/null 2>&1 || fail "Go is not installed. Get it from https://go.dev/dl and run this again."
command -v git >/dev/null 2>&1 || fail "git is not installed."

# Build from this checkout when the script lives in one; otherwise clone.
SRC=""
case "$0" in
  */*) here=$(cd "$(dirname "$0")" && pwd) ;;
  *) here="" ;;
esac
if [ -n "$here" ] && [ -f "$here/go.mod" ] && grep -q '^module spinui$' "$here/go.mod"; then
  SRC="$here"
else
  SRC=$(mktemp -d "${TMPDIR:-/tmp}/spinui-src.XXXXXX")
  trap 'rm -rf "$SRC"' EXIT
  info "Cloning $REPO_URL"
  git clone --depth 1 --quiet "$REPO_URL" "$SRC" || fail "could not clone $REPO_URL"
fi

VERSION=$(git -C "$SRC" describe --tags --always --dirty 2>/dev/null || echo dev)
info "Building spinui $VERSION with $(go version | awk '{print $3}')"
mkdir -p "$BIN_DIR"
(cd "$SRC" && go build -trimpath -ldflags "-s -w -X spinui/internal/cli.Version=$VERSION" -o "$BIN_DIR/spinui" .) \
  || fail "build failed"

printf "\n  ${G}✓${N} Installed %s\n" "$(bold "$BIN_DIR/spinui")"

case ":$PATH:" in
  *":$BIN_DIR:"*) ;;
  *)
    shell_rc="$HOME/.profile"
    case "${SHELL:-}" in
      */zsh) shell_rc="$HOME/.zshrc" ;;
      */bash) shell_rc="$HOME/.bashrc" ;;
    esac
    printf '\n  %s is not on your PATH yet. Add it with:\n\n' "$BIN_DIR"
    printf '    echo '\''export PATH="%s:$PATH"'\'' >> %s && . %s\n' "$BIN_DIR" "$shell_rc" "$shell_rc"
    ;;
esac

printf '\n  Next:\n'
printf '    %s       add an API key (DeepSeek, Anthropic, OpenAI, …)\n' "$(bold 'spinui setup')"
printf '    %s             chat with the agent in any project folder\n' "$(bold 'spinui')"
printf '    %s      open a folder in the browser IDE\n\n' "$(bold 'spinui open .')"
