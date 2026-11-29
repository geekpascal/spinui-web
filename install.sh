#!/bin/sh
# Install the spinui command.
#
#   curl -fsSL https://raw.githubusercontent.com/geekpascal/spinui-web/main/install.sh | sh
#       download the latest release for this machine, check its SHA-256 and
#       put it in ~/.local/bin. With no release for this platform, it builds
#       from source instead (that needs Go and git).
#   ./install.sh                      build this checkout into ~/.local/bin
#   PREFIX=/usr/local ./install.sh    install somewhere else
#   SPINUI_FROM_SOURCE=1              always build from source
#
# Nothing here needs sudo unless PREFIX points at a system directory.
set -eu

REPO_URL="${SPINUI_REPO:-https://github.com/geekpascal/spinui-web.git}"
RELEASE_BASE="${SPINUI_RELEASE_BASE:-https://github.com/geekpascal/spinui-web/releases/latest/download}"
PREFIX="${PREFIX:-$HOME/.local}"
BIN_DIR="$PREFIX/bin"

if [ -t 1 ]; then
  B=$(printf '\033[1m') V=$(printf '\033[1;35m') G=$(printf '\033[32m') R=$(printf '\033[31m') N=$(printf '\033[0m')
else
  B='' V='' G='' R='' N=''
fi
bold() { printf '%s%s%s' "$B" "$1" "$N"; }
info() { printf '  %s\n' "$1"; }
fail() { printf '\n  %s✗%s %s\n\n' "$R" "$N" "$1" >&2; exit 1; }

printf '\n  %s◆ SpinUI%s installer\n\n' "$V" "$N"

TMP=$(mktemp -d "${TMPDIR:-/tmp}/spinui-install.XXXXXX")
trap 'rm -rf "$TMP"' EXIT
VERSION=""

# platform prints the release name of this machine (darwin_arm64, …), or
# nothing when no prebuilt binary is made for it.
platform() {
  case "$(uname -s)" in
    Darwin) os=darwin ;;
    Linux) os=linux ;;
    *) return 0 ;;
  esac
  case "$(uname -m)" in
    x86_64 | amd64) arch=amd64 ;;
    arm64 | aarch64) arch=arm64 ;;
    *) return 0 ;;
  esac
  # A shell running under Rosetta reports x86_64 on Apple Silicon.
  if [ "$os" = darwin ] && [ "$arch" = amd64 ] &&
    [ "$(sysctl -n sysctl.proc_translated 2>/dev/null || echo 0)" = 1 ]; then
    arch=arm64
  fi
  printf '%s_%s' "$os" "$arch"
}

fetch() { # fetch URL FILE
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL --retry 2 -o "$2" "$1" 2>/dev/null
  elif command -v wget >/dev/null 2>&1; then
    wget -q -O "$2" "$1"
  else
    return 1
  fi
}

sha256() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{ print $1 }'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{ print $1 }'
  fi
}

# install_release installs the prebuilt binary for this machine. It returns
# 1 when there is nothing suitable to download, so the caller builds from
# source, and stops the installer when a download fails its checksum.
install_release() {
  plat=$(platform)
  if [ -z "$plat" ]; then
    info "No prebuilt binary for $(uname -s) $(uname -m)."
    return 1
  fi
  archive="spinui_$plat.tar.gz"
  if ! fetch "$RELEASE_BASE/checksums.txt" "$TMP/checksums.txt"; then
    info "No release to download yet."
    return 1
  fi
  want=$(awk -v f="$archive" '$2 == f || $2 == "*" f { print $1 }' "$TMP/checksums.txt")
  if [ -z "$want" ]; then
    info "The latest release has no $archive."
    return 1
  fi
  if [ -z "$(sha256 "$TMP/checksums.txt")" ]; then
    info "Neither sha256sum nor shasum is installed, so a download can't be checked."
    return 1
  fi

  info "Downloading $archive"
  fetch "$RELEASE_BASE/$archive" "$TMP/$archive" || fail "could not download $RELEASE_BASE/$archive"
  [ "$(sha256 "$TMP/$archive")" = "$want" ] ||
    fail "$archive does not match the SHA-256 published with the release, so it was not installed."
  mkdir -p "$TMP/unpacked"
  tar -xzf "$TMP/$archive" -C "$TMP/unpacked" spinui || fail "could not unpack $archive"

  if ! ver=$("$TMP/unpacked/spinui" version 2>/dev/null); then
    info "The downloaded binary does not run on this machine."
    return 1
  fi
  VERSION=${ver#spinui }

  mkdir -p "$BIN_DIR" || fail "could not create $BIN_DIR"
  # Move a new file into place rather than overwrite the old one: macOS kills
  # a binary whose file changes under it.
  if ! { cp "$TMP/unpacked/spinui" "$BIN_DIR/.spinui.new" &&
    chmod 0755 "$BIN_DIR/.spinui.new" &&
    mv -f "$BIN_DIR/.spinui.new" "$BIN_DIR/spinui"; }; then
    rm -f "$BIN_DIR/.spinui.new"
    fail "could not write $BIN_DIR/spinui"
  fi
}

install_source() {
  command -v go >/dev/null 2>&1 || fail "Go is not installed. Get it from https://go.dev/dl and run this again."
  command -v git >/dev/null 2>&1 || fail "git is not installed."
  if [ -z "$SRC" ]; then
    SRC="$TMP/src"
    info "Cloning $REPO_URL"
    git clone --depth 1 --quiet "$REPO_URL" "$SRC" || fail "could not clone $REPO_URL"
  fi
  VERSION=$(git -C "$SRC" describe --tags --always --dirty 2>/dev/null || echo dev)
  info "Building spinui $VERSION with $(go version | awk '{ print $3 }')"
  mkdir -p "$BIN_DIR" || fail "could not create $BIN_DIR"
  (cd "$SRC" && go build -trimpath -ldflags "-s -w -X spinui/internal/cli.Version=$VERSION" -o "$BIN_DIR/spinui" .) ||
    fail "build failed"
}

# Build this checkout when the script is run from one. Piped through sh, $0
# is the shell's name, not this file, so the download path is taken.
SRC=""
here=""
case "$0" in
  */*) here=$(cd "$(dirname "$0")" && pwd) ;;
  install.sh) here=$(pwd) ;;
esac
if [ -f "$here/install.sh" ] && [ -f "$here/go.mod" ] && grep -q '^module spinui$' "$here/go.mod"; then
  SRC="$here"
fi

if [ -n "$SRC" ] || [ "${SPINUI_FROM_SOURCE:-}" = 1 ]; then
  install_source
elif ! install_release; then
  info "Building from source instead."
  install_source
fi

printf '\n  %s✓%s Installed %s %s\n' "$G" "$N" "$(bold "$BIN_DIR/spinui")" "$VERSION"

case ":$PATH:" in
  *":$BIN_DIR:"*) ;;
  *)
    shell_rc="$HOME/.profile"
    case "${SHELL:-}" in
      */zsh) shell_rc="$HOME/.zshrc" ;;
      */bash) shell_rc="$HOME/.bashrc" ;;
    esac
    printf '\n  %s is not on your PATH yet. Add it with:\n\n' "$BIN_DIR"
    # shellcheck disable=SC2016 # $PATH is meant literally: it expands in the user's shell
    printf '    echo '\''export PATH="%s:$PATH"'\'' >> %s && . %s\n' "$BIN_DIR" "$shell_rc" "$shell_rc"
    ;;
esac

printf '\n  Next:\n'
printf '    %s       add an API key (DeepSeek, Anthropic, OpenAI, …)\n' "$(bold 'spinui setup')"
printf '    %s             chat with the agent in any project folder\n' "$(bold 'spinui')"
printf '    %s      open a folder in the browser IDE\n\n' "$(bold 'spinui open .')"
