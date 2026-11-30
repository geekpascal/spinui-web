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
#   NO_COLOR=1                        no colour
#
# On a terminal it shows its progress live; in a log it prints plain lines.
# Nothing here needs sudo unless PREFIX points at a system directory.
set -eu

REPO_URL="${SPINUI_REPO:-https://github.com/geekpascal/spinui-web.git}"
RELEASE_BASE="${SPINUI_RELEASE_BASE:-https://github.com/geekpascal/spinui-web/releases/latest/download}"
PREFIX="${PREFIX:-$HOME/.local}"
BIN_DIR="$PREFIX/bin"

# ── Look ─────────────────────────────────────────────────────────────────────

LIVE=0 # spinners and a progress bar: only on a real terminal
if [ -t 1 ] && [ "${TERM:-dumb}" != dumb ]; then LIVE=1; fi
COLOR=0
if [ "$LIVE" = 1 ] && [ -z "${NO_COLOR:-}" ]; then COLOR=1; fi
TRUECOLOR=0
case "${COLORTERM:-}" in truecolor | 24bit) TRUECOLOR=1 ;; esac
COLS=80
if [ "$LIVE" = 1 ]; then
  # Ask the terminal on stdout (fd 3 here): in $(…) stdout is a pipe.
  exec 3>&1
  c=$(stty size <&3 2>/dev/null || true)
  exec 3>&-
  c=${c#* }
  case "$c" in '' | *[!0-9]*) ;; *) COLS=$c ;; esac
fi

sgr() { if [ "$COLOR" = 1 ]; then printf '\033[%sm' "$1"; fi; }
RESET=$(sgr 0)
BOLD=$(sgr 1)
DIM=$(sgr '38;5;245')
FAINT=$(sgr '38;5;238')
GREEN=$(sgr '38;5;78')
RED=$(sgr '38;5;203')

# grad K N: the colour at step K of N along SpinUI's violet-to-cyan blend.
grad() {
  [ "$COLOR" = 1 ] || return 0
  if [ "$TRUECOLOR" = 1 ]; then
    printf '\033[38;2;%d;%d;%dm' $((167 + (34 - 167) * $1 / $2)) \
      $((139 + (211 - 139) * $1 / $2)) $((250 + (238 - 250) * $1 / $2))
    return
  fi
  case $(($1 * 5 / $2)) in
    0) c=141 ;; 1) c=147 ;; 2) c=153 ;; 3) c=117 ;; 4) c=81 ;; *) c=45 ;;
  esac
  printf '\033[38;5;%sm' "$c"
}

# gradtext TEXT: ASCII TEXT drawn along the blend.
gradtext() {
  s=$1 n=$((${#1} - 1)) k=0 out=""
  while [ -n "$s" ]; do
    rest=${s#?}
    out="$out$(grad "$k" "$n")${s%"$rest"}"
    s=$rest k=$((k + 1))
  done
  printf '%s%s' "$out" "$RESET"
}

# shimmer K: the spinner's colour on frame K, sweeping along the blend and back.
shimmer() {
  p=$(($1 % 16))
  if [ "$p" -gt 8 ]; then p=$((16 - p)); fi
  grad "$p" 8
}

frame() { # sets F to spinner frame K
  case $(($1 % 10)) in
    0) F='⠋' ;; 1) F='⠙' ;; 2) F='⠹' ;; 3) F='⠸' ;; 4) F='⠼' ;;
    5) F='⠴' ;; 6) F='⠦' ;; 7) F='⠧' ;; 8) F='⠇' ;; *) F='⠏' ;;
  esac
}

cursor() { if [ "$LIVE" = 1 ]; then printf '\033[?25%s' "$1"; fi; } # l hides, h shows
clearline() { if [ "$LIVE" = 1 ]; then printf '\r\033[K'; fi; }
ok() {
  clearline
  printf '  %s✓%s %s\n' "$GREEN" "$RESET" "$1"
}
note() {
  clearline
  printf '  %s·%s %s%s%s\n' "$DIM" "$RESET" "$DIM" "$1" "$RESET"
}
# fail MESSAGE [DETAIL...]: say what went wrong and stop.
fail() {
  clearline
  printf '\n  %s✗%s %s\n' "$RED" "$RESET" "$1" >&2
  shift
  for line in "$@"; do
    if [ -n "$line" ]; then printf '    %s%s%s\n' "$DIM" "$line" "$RESET" >&2; fi
  done
  printf '\n' >&2
  exit 1
}

nap() { sleep 0.1 2>/dev/null || sleep 1; }
now_ms() {
  ns=$(date +%s%N 2>/dev/null || true)
  case "$ns" in
    '' | *[!0-9]*) # no %N, as on macOS
      perl -MTime::HiRes=time -e 'printf "%d\n", time * 1000' 2>/dev/null || echo $(($(date +%s) * 1000))
      ;;
    *) echo $((ns / 1000000)) ;;
  esac
}
secs() { printf '%d.%ds' $(($1 / 1000)) $(($1 % 1000 / 100)); }
size() { # bytes, shortly: 9.6 MB, 420 KB, 12 B
  if [ "$1" -ge 1048576 ]; then
    tenths=$(($1 * 10 / 1048576))
    printf '%d.%d MB' $((tenths / 10)) $((tenths % 10))
  elif [ "$1" -ge 1024 ]; then
    printf '%d KB' $(($1 / 1024))
  else
    printf '%d B' "$1"
  fi
}
# tilde PATH: PATH with the home folder shown as ~, for messages.
# shellcheck disable=SC2088 # the ~ is printed, not expanded
tilde() { case "$1" in "$HOME"/*) printf '~/%s' "${1#"$HOME"/}" ;; *) printf '%s' "$1" ;; esac; }

TMP=$(mktemp -d "${TMPDIR:-/tmp}/spinui-install.XXXXXX")
BG="" # a background job, stopped if the installer exits early
cleanup() {
  if [ -n "$BG" ]; then kill "$BG" 2>/dev/null || true; fi
  cursor h
  rm -rf "$TMP"
}
trap cleanup EXIT
trap 'clearline; exit 130' INT TERM
START=$(now_ms)
VERSION=""
F=""

# step LABEL CMD...: run CMD with a spinner beside LABEL and return its
# status. Its output goes to $TMP/step.log.
step() {
  label=$1
  shift
  "$@" </dev/null >"$TMP/step.log" 2>&1 &
  BG=$!
  if [ "$LIVE" = 1 ]; then
    cursor l
    k=0
    while kill -0 "$BG" 2>/dev/null; do
      frame "$k"
      printf '\r\033[K  %s%s%s %s' "$(shimmer "$k")" "$F" "$RESET" "$label"
      nap
      k=$((k + 1))
    done
    cursor h
  else
    note "$label"
  fi
  rc=0
  wait "$BG" || rc=$?
  BG=""
  return "$rc"
}

# ── Downloads ────────────────────────────────────────────────────────────────

has_curl() { command -v curl >/dev/null 2>&1; }
has_wget() { command -v wget >/dev/null 2>&1; }
why() { tail -n 1 "$TMP/net.err" 2>/dev/null | sed 's/^curl: ([0-9]*) //'; }

# look_up fetches checksums.txt and writes to $TMP/state whether there is a
# release: "ok", "missing" (none: build from source) or "unreachable" (a
# network problem, which building from source wouldn't get round either).
look_up() {
  url="$RELEASE_BASE/checksums.txt"
  if has_curl; then
    if code=$(curl -sSL --connect-timeout 15 --max-time 60 --retry 2 --retry-delay 1 \
      -D "$TMP/look.headers" -o "$TMP/checksums.txt" -w '%{http_code}' "$url" 2>"$TMP/net.err"); then
      case "$code" in
        2?? | 000) echo ok ;; # file:// URLs have no status
        404) echo missing ;;
        *) echo "The server answered HTTP $code." >"$TMP/net.err" && echo unreachable ;;
      esac
    else
      case "$url" in file://*) echo missing ;; *) echo unreachable ;; esac
    fi >"$TMP/state"
  elif wget -nv --timeout=60 --tries=3 -O "$TMP/checksums.txt" "$url" 2>"$TMP/net.err"; then
    echo ok >"$TMP/state"
  elif grep -q ' 404' "$TMP/net.err"; then
    echo missing >"$TMP/state"
  else
    echo unreachable >"$TMP/state"
  fi
}

# release_tag prints the version GitHub's latest-release link redirected to.
release_tag() {
  loc=$RELEASE_BASE
  if [ -f "$TMP/look.headers" ]; then
    loc=$(tr -d '\r' <"$TMP/look.headers" |
      awk -v base="$RELEASE_BASE" 'tolower($1) == "location:" && $2 ~ /\/download\/v/ { print $2; found = 1; exit } END { if (!found) print base }')
  fi
  case "$loc" in
    */download/v*) tagpath=${loc#*/download/} && printf '%s' "${tagpath%%/*}" ;;
  esac
}

# download URL FILE fetches URL with a live bar: size, speed and percentage.
# It gives up on a download that stalls for a minute.
download() {
  rm -f "$TMP/get.headers"
  if has_curl; then
    curl -fSsL --connect-timeout 15 --retry 2 --retry-delay 1 --speed-limit 1024 --speed-time 60 \
      -D "$TMP/get.headers" -o "$2" "$1" </dev/null 2>"$TMP/net.err" &
  else
    wget -nv --timeout=60 --tries=3 -O "$2" "$1" </dev/null 2>"$TMP/net.err" &
  fi
  BG=$!
  if [ "$LIVE" = 1 ]; then
    progress "$2"
  else
    note "Downloading $(basename "$2")"
  fi
  rc=0
  wait "$BG" || rc=$?
  BG=""
  return "$rc"
}

# progress FILE draws the bar until the background download ends.
progress() {
  # As wide as fits, up to 30 cells; on a narrow terminal, just the percentage.
  W=$((COLS - 58)) SHORT=0
  if [ "$W" -lt 12 ]; then W=$((COLS - 27)) SHORT=1; fi
  if [ "$W" -gt 30 ]; then W=30; fi
  if [ "$W" -lt 8 ]; then W=8; fi

  # The cells, built once: BARF_n is n cells along the blend, BARE_n n empty.
  k=0 acc="" empty=""
  while [ "$k" -le "$W" ]; do
    eval "BARF_$k=\$acc BARE_$k=\$empty"
    acc="$acc$(grad "$k" $((W - 1)))━"
    empty="${empty}─"
    k=$((k + 1))
  done
  SEG="" k=0 # the sliding segment, when the size isn't known
  while [ "$k" -lt 6 ]; do
    SEG="$SEG$(grad "$k" 5)━"
    k=$((k + 1))
  done

  cursor l
  t=0 total=0 sized=0 speed="" first=0 fill="" rest=""
  while kill -0 "$BG" 2>/dev/null; do
    got=0
    if [ -f "$1" ]; then got=$(wc -c <"$1" | tr -d ' '); fi
    # By the first byte of the body, curl has written the final headers.
    # The speed is timed from there, not from connecting.
    if [ "$sized" = 0 ] && [ "$got" -gt 0 ]; then
      sized=1 first=$(now_ms)
      if [ -f "$TMP/get.headers" ]; then
        total=$(tr -d '\r' <"$TMP/get.headers" | awk 'tolower($1) == "content-length:" { n = $2 } END { print n + 0 }')
      fi
    fi
    if [ "$sized" = 1 ] && [ $((t % 5)) = 4 ]; then
      ms=$(($(now_ms) - first))
      if [ "$ms" -gt 0 ]; then speed=" · $(size $((got * 1000 / ms)))/s"; fi
    fi

    if [ "$total" -gt 0 ]; then
      n=$((got * W / total))
      if [ "$n" -gt "$W" ]; then n=$W; fi
      eval "fill=\$BARF_$n rest=\$BARE_$((W - n))"
      bar="$fill$FAINT$rest"
      pct="$((got * 100 / total))%"
      stats="$(size "$got") / $(size "$total")$speed · $pct"
    else
      pos=$((t % (W - 5)))
      eval "fill=\$BARE_$pos rest=\$BARE_$((W - 6 - pos))"
      bar="$FAINT$fill$SEG$FAINT$rest"
      pct=""
      stats="$(size "$got")$speed"
      if [ "$got" = 0 ]; then stats="Connecting…"; fi
    fi
    if [ "$SHORT" = 1 ]; then stats=${pct:-$(size "$got")}; fi

    frame "$t"
    printf '\r\033[K  %s%s%s Downloading  %s%s  %s%s%s' \
      "$(shimmer "$t")" "$F" "$RESET" "$bar" "$RESET" "$DIM" "$stats" "$RESET"
    nap
    t=$((t + 1))
  done
  cursor h
}

# ── Install ──────────────────────────────────────────────────────────────────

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

describe() { # darwin_arm64 → macOS · Apple Silicon
  case "$1" in
    darwin_arm64) echo "macOS · Apple Silicon" ;;
    darwin_amd64) echo "macOS · Intel" ;;
    linux_amd64) echo "Linux · x86-64" ;;
    linux_arm64) echo "Linux · ARM64" ;;
    *) echo "$1" ;;
  esac
}

sha256() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{ print $1 }'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{ print $1 }'
  fi
}

# place FILE moves a new spinui into $BIN_DIR. It moves rather than
# overwrites: macOS kills a program whose file changes under it.
place() {
  if ! { cp "$1" "$BIN_DIR/.spinui.new" &&
    chmod 0755 "$BIN_DIR/.spinui.new" &&
    mv -f "$BIN_DIR/.spinui.new" "$BIN_DIR/spinui"; }; then
    rm -f "$BIN_DIR/.spinui.new"
    fail "Couldn't write $BIN_DIR/spinui."
  fi
}

# install_release installs the prebuilt binary for this machine. It returns
# 1 when there's no release to use, so the caller builds from source, and
# stops on a network failure or a download that fails its checksum.
install_release() {
  plat=$(platform)
  if [ -z "$plat" ]; then
    note "No prebuilt SpinUI for $(uname -s) $(uname -m)."
    return 1
  fi
  if ! has_curl && ! has_wget; then
    note "Neither curl nor wget is installed, so SpinUI can't be downloaded."
    return 1
  fi
  if [ -z "$(sha256 /dev/null)" ]; then
    note "Neither sha256sum nor shasum is installed, so a download can't be checked."
    return 1
  fi
  archive="spinui_$plat.tar.gz"

  step "Looking for the latest SpinUI" look_up || true
  case "$(cat "$TMP/state" 2>/dev/null || true)" in
    ok) ;;
    missing)
      note "No release to download yet."
      return 1
      ;;
    *) fail "Couldn't reach GitHub to download SpinUI." "$(why)" "Check your connection, then run the installer again." ;;
  esac
  want=$(awk -v f="$archive" '$2 == f || $2 == "*" f { print $1 }' "$TMP/checksums.txt")
  if [ -z "$want" ]; then
    note "The latest release has no build for $(describe "$plat")."
    return 1
  fi
  tag=$(release_tag)
  ok "Found SpinUI ${tag:+$BOLD$tag$RESET }for $(describe "$plat")"

  began=$(now_ms)
  download "$RELEASE_BASE/$archive" "$TMP/$archive" ||
    fail "The download didn't finish." "$(why)" "Check your connection, then run the installer again."
  ok "Downloaded $(size "$(wc -c <"$TMP/$archive" | tr -d ' ')") in $(secs $(($(now_ms) - began)))"

  sum=$(sha256 "$TMP/$archive")
  [ "$sum" = "$want" ] ||
    fail "$archive does not match the SHA-256 published with the release, so it was not installed."
  ok "Checksum verified ${DIM}· SHA-256 $(printf '%s' "$sum" | cut -c1-8)…$(printf '%s' "$sum" | cut -c57-64)$RESET"

  mkdir -p "$TMP/unpacked"
  tar -xzf "$TMP/$archive" -C "$TMP/unpacked" spinui 2>"$TMP/step.log" ||
    fail "Couldn't unpack $archive." "$(tail -n 1 "$TMP/step.log")"
  if ! ver=$("$TMP/unpacked/spinui" version </dev/null 2>/dev/null); then
    note "The downloaded SpinUI doesn't run on this machine."
    return 1
  fi
  VERSION=${ver#spinui }

  mkdir -p "$BIN_DIR" || fail "Couldn't create $BIN_DIR."
  place "$TMP/unpacked/spinui"
  ok "Installed SpinUI $BOLD$VERSION$RESET at $(tilde "$BIN_DIR/spinui")"
}

build_source() { # in the background, under step
  cd "$SRC" &&
    exec go build -trimpath -ldflags "-s -w -X spinui/internal/cli.Version=$VERSION" -o "$TMP/spinui" .
}

install_source() {
  command -v go >/dev/null 2>&1 ||
    fail "Building SpinUI from source needs Go, which isn't installed." "Get it from https://go.dev/dl, then run the installer again."
  command -v git >/dev/null 2>&1 ||
    fail "Building SpinUI from source needs git, which isn't installed."
  if [ -z "$SRC" ]; then
    SRC="$TMP/src"
    step "Downloading the source" git clone --depth 1 --quiet "$REPO_URL" "$SRC" ||
      fail "Couldn't clone $REPO_URL." "$(tail -n 1 "$TMP/step.log")"
    ok "Downloaded the source"
  fi
  VERSION=$(git -C "$SRC" describe --tags --always --dirty 2>/dev/null || echo dev)
  gover=$(go version | awk '{ print $3 }')
  began=$(now_ms)
  step "Building SpinUI $VERSION with $gover" build_source ||
    fail "The build failed." "$(tail -n 4 "$TMP/step.log")"
  ok "Built $BOLD$VERSION$RESET with $gover in $(secs $(($(now_ms) - began)))"
  mkdir -p "$BIN_DIR" || fail "Couldn't create $BIN_DIR."
  place "$TMP/spinui"
  ok "Installed SpinUI $BOLD$VERSION$RESET at $(tilde "$BIN_DIR/spinui")"
}

# ── Run ──────────────────────────────────────────────────────────────────────

printf '\n  %s◆%s %s%s %sinstaller%s\n\n' "$(grad 0 1)" "$RESET" "$BOLD" "$(gradtext SpinUI)" "$DIM" "$RESET"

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
  note "Building from source instead."
  install_source
fi

# The wordmark, drawn by the new spinui itself. Releases before v0.2.3
# print just their version for `version --banner`, so check first.
if [ "$LIVE" = 1 ]; then
  case "$("$BIN_DIR/spinui" version --banner </dev/null 2>/dev/null || true)" in
    "SpinUI "*) "$BIN_DIR/spinui" version --banner </dev/null 2>/dev/null || true ;;
  esac
fi

case ":$PATH:" in
  *":$BIN_DIR:"*)
    first=$(command -v spinui 2>/dev/null || true)
    if [ -n "$first" ] && [ "$first" != "$BIN_DIR/spinui" ]; then
      printf '\n  %s!%s Another spinui, %s, comes first on your PATH.\n' "$(grad 0 1)" "$RESET" "$(tilde "$first")"
      printf '    Remove it, or put %s ahead of it.\n' "$(tilde "$BIN_DIR")"
    fi
    ;;
  *)
    rc="$HOME/.profile"
    case "${SHELL:-}" in
      */zsh) rc="$HOME/.zshrc" ;;
      */bash) rc="$HOME/.bashrc" ;;
    esac
    rc=$(tilde "$rc")
    dir=$BIN_DIR
    case "$BIN_DIR" in "$HOME"/*) dir="\$HOME/${BIN_DIR#"$HOME"/}" ;; esac
    printf '\n  %s!%s %s is not on your PATH yet. Add it with:\n\n' "$(grad 0 1)" "$RESET" "$(tilde "$BIN_DIR")"
    # shellcheck disable=SC2016 # $PATH is meant literally: it expands in the user's shell
    printf '    %secho '\''export PATH="%s:$PATH"'\'' >> %s && . %s%s\n' "$BOLD" "$dir" "$rc" "$rc" "$RESET"
    ;;
esac

printf '\n  %sNext%s\n' "$BOLD" "$RESET"
printf '    %s%-15s%s %s\n' "$(grad 0 2)" "spinui setup" "$RESET" "add an API key, or pick a local model"
printf '    %s%-15s%s %s\n' "$(grad 1 2)" "spinui" "$RESET" "chat with the agent about the folder you're in"
printf '    %s%-15s%s %s\n' "$(grad 2 2)" "spinui open ." "$RESET" "open the folder in the browser IDE"
printf '\n  %sReady in %s.%s\n\n' "$DIM" "$(secs $(($(now_ms) - START)))" "$RESET"
