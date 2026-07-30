#!/usr/bin/env bash
#
# install.sh — builds and installs wpdev onto this machine.
#
# Builds a static binary with `go build`, installs it to /usr/local/bin,
# and installs the man page. Safe to re-run (idempotent).

set -euo pipefail
IFS=$'\n\t'

readonly SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
readonly BIN_NAME="wpdev"
readonly BIN_DEST="/usr/local/bin/${BIN_NAME}"
readonly MAN_DIR="/usr/local/share/man/man1"

die() {
  echo "✗ $*" >&2
  exit 1
}

require_cmd() {
  command -v "$1" &>/dev/null || die "required command '$1' not found — please install it first"
}

# --- Preflight ---------------------------------------------------------

[[ -f "$SCRIPT_DIR/go.mod" ]] || die "go.mod not found in $SCRIPT_DIR — run this from the project root"
[[ -f "$SCRIPT_DIR/main.go" ]] || die "main.go not found in $SCRIPT_DIR — run this from the project root"

require_cmd go
require_cmd ddev
require_cmd docker

if [[ $EUID -eq 0 ]]; then
  die "don't run install.sh directly as root — it will use sudo itself where needed"
fi

echo "Building wpdev from $SCRIPT_DIR ..."

# --- Build ---------------------------------------------------------------

cd "$SCRIPT_DIR"
BUILD_DIR="$(mktemp -d)"
trap 'rm -rf "$BUILD_DIR"' EXIT

go build -o "$BUILD_DIR/$BIN_NAME" .
[[ -x "$BUILD_DIR/$BIN_NAME" ]] || die "build did not produce an executable"

echo "✓ build succeeded"

# --- Install binary -----------------------------------------------------

sudo mkdir -p "$(dirname "$BIN_DEST")"
sudo cp "$BUILD_DIR/$BIN_NAME" "$BIN_DEST"
sudo chmod 755 "$BIN_DEST"

# --- Man page ---------------------------------------------------------

if [[ -f "$SCRIPT_DIR/man/wpdev.1" ]]; then
  sudo mkdir -p "$MAN_DIR"
  sudo cp "$SCRIPT_DIR/man/wpdev.1" "$MAN_DIR/wpdev.1"
  sudo mandb &>/dev/null || sudo /usr/libexec/makewhatis /usr/local/share/man &>/dev/null || true
  echo "✓ man page installed — try: man wpdev"
else
  echo "⚠ man/wpdev.1 not found, skipping man page install"
fi

# --- Runtime dirs (created now so first run doesn't need extra prompts) ---

mkdir -p "$HOME/wpdev-sites"
umask 077
mkdir -p "$HOME/.wpdev/cache"

# --- Verify -------------------------------------------------------------

hash -r 2>/dev/null || true

if command -v wpdev &>/dev/null; then
  echo ""
  echo "✓ wpdev installed successfully"
  echo "  binary:  $BIN_DEST"
  echo "  sites:   $HOME/wpdev-sites"
  echo "  cache:   $HOME/.wpdev/cache"
  echo ""
  wpdev help
else
  die "installation finished but 'wpdev' is not on PATH — check that /usr/local/bin is in \$PATH"
fi