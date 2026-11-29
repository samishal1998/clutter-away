#!/bin/sh
# Install clutter-away.
#
#   curl -fsSL https://github.com/samishal1998/clutter-away/releases/latest/download/install.sh | sh
#
# Set CLUTTER_AWAY_VERSION to pin a release (e.g. v0.1.0), CLUTTER_AWAY_BIN_DIR
# to choose where it lands. Everything this script does is printed before it
# does it.
set -eu

REPO="samishal1998/clutter-away"
NAME="clutter-away"
VERSION="${CLUTTER_AWAY_VERSION:-latest}"
BIN_DIR="${CLUTTER_AWAY_BIN_DIR:-$HOME/.local/bin}"

say() { printf '%s\n' "$*"; }
die() { printf 'install: %s\n' "$*" >&2; exit 1; }

need() { command -v "$1" >/dev/null 2>&1 || die "this needs $1, which is not installed"; }
need uname
need tar
if command -v curl >/dev/null 2>&1; then fetch() { curl -fsSL "$1" -o "$2"; }
elif command -v wget >/dev/null 2>&1; then fetch() { wget -qO "$2" "$1"; }
else die "this needs curl or wget"; fi

os="$(uname -s)"
arch="$(uname -m)"
case "$os" in
  Linux)  goos=linux ;;
  Darwin) goos=darwin ;;
  *) die "$os is not supported. Build from source: go install github.com/$REPO@latest" ;;
esac
case "$arch" in
  x86_64|amd64)  goarch=amd64 ;;
  aarch64|arm64) goarch=arm64 ;;
  *) die "no build for $os/$arch yet. Build from source: go install github.com/$REPO@latest" ;;
esac
# Rosetta reports x86_64 on Apple silicon; prefer the native build.
if [ "$goos" = darwin ] && [ "$goarch" = amd64 ] &&
   [ "$(sysctl -n sysctl.proc_translated 2>/dev/null || echo 0)" = 1 ]; then
  goarch=arm64
fi

asset="$NAME-$goos-$goarch.tar.gz"
if [ "$VERSION" = "latest" ]; then
  base="https://github.com/$REPO/releases/latest/download"
else
  base="https://github.com/$REPO/releases/download/$VERSION"
fi
url="$base/$asset"

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT INT TERM

say "  target   $goos/$goarch"
say "  from     $url"
say "  into     $BIN_DIR/$NAME"
say ""

fetch "$url" "$tmp/$asset" || die "could not download $url
  If this is a fresh repository, there may be no release yet.
  Build from source instead: go install github.com/$REPO@latest"

# Verify against the release's own checksums when they are published.
if fetch "$base/SHA256SUMS" "$tmp/SHA256SUMS" 2>/dev/null; then
  if command -v sha256sum >/dev/null 2>&1; then sum="$(sha256sum "$tmp/$asset" | cut -d' ' -f1)"
  elif command -v shasum >/dev/null 2>&1; then sum="$(shasum -a 256 "$tmp/$asset" | cut -d' ' -f1)"
  else sum=""; fi
  if [ -n "$sum" ]; then
    grep -q "^$sum  $asset\$" "$tmp/SHA256SUMS" || die "checksum mismatch -- refusing to install this"
    say "  checksum ok"
  else
    say "  (no sha256sum or shasum found; checksum not verified)"
  fi
fi

tar -xzf "$tmp/$asset" -C "$tmp"
mkdir -p "$BIN_DIR"
mv "$tmp/$NAME" "$BIN_DIR/$NAME"
chmod +x "$BIN_DIR/$NAME"

say "Installed $("$BIN_DIR/$NAME" --version)"

case ":$PATH:" in
  *":$BIN_DIR:"*) ;;
  *) say ""
     say "$BIN_DIR is not on your PATH. Add it:"
     say "  export PATH=\"$BIN_DIR:\$PATH\"" ;;
esac

say ""
say "Next:"
say "  $NAME ~/projects          browse and clean interactively"
say "  $NAME scan ~/projects     report only -- it changes nothing"
