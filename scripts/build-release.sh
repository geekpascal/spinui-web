#!/bin/sh
# Build the release archives that install.sh downloads, for every supported
# platform, into dist/ (or $DIST):
#
#   scripts/build-release.sh v0.2.0
#
# Each archive holds the spinui binary at its top level, plus README.md and
# LICENSE. Archive names carry no version, so the installer can always fetch
# releases/latest/download/spinui_<os>_<arch>.tar.gz. checksums.txt lists the
# SHA-256 of every archive.
set -eu

VERSION="${1:?usage: scripts/build-release.sh <version, e.g. v0.2.0>}"
TARGETS="${TARGETS:-darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64 windows/arm64}"

cd "$(dirname "$0")/.."
DIST="${DIST:-dist}"
rm -rf "$DIST"
mkdir -p "$DIST/.stage"
DIST=$(cd "$DIST" && pwd)

# Keep macOS tar from adding ._ resource-fork files to the archives.
COPYFILE_DISABLE=1
export COPYFILE_DISABLE

for target in $TARGETS; do
  os=${target%/*}
  arch=${target#*/}
  name="spinui_${os}_${arch}"
  stage="$DIST/.stage/$name"
  exe=spinui
  [ "$os" = windows ] && exe=spinui.exe
  mkdir -p "$stage"
  echo "  building $name"
  # Every dependency is pure Go (SQLite included), so no C toolchain is
  # needed and the Linux binaries are static.
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" \
    go build -trimpath -ldflags "-s -w -X spinui/internal/cli.Version=$VERSION" -o "$stage/$exe" .
  cp README.md LICENSE "$stage/"
  if [ "$os" = windows ]; then
    (cd "$stage" && zip -q -X "$DIST/$name.zip" "$exe" README.md LICENSE)
  else
    tar -C "$stage" -czf "$DIST/$name.tar.gz" "$exe" README.md LICENSE
  fi
done
rm -rf "$DIST/.stage"

if command -v sha256sum >/dev/null 2>&1; then
  (cd "$DIST" && sha256sum spinui_* >checksums.txt)
else
  (cd "$DIST" && shasum -a 256 spinui_* >checksums.txt)
fi
echo "  wrote $DIST/checksums.txt"
