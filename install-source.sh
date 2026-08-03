#!/usr/bin/env bash
#
# install-source.sh — builds wpdev from source and installs it onto this
# machine. It needs the codebase.
#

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

# --- Arg parsing ---------------------------------------------------------

while [[ $# -gt 0 ]]; do
  case "$1" in
    -h|--help)
      echo "usage: install-source.sh"
      echo "Builds wpdev from source (requires go, ddev, docker) and installs it."
      exit 0
      ;;
    *)
      die "unknown argument '$1'"
      ;;
  esac
done

if [[ $EUID -eq 0 ]]; then
  die "don't run install-source.sh directly as root — it will use sudo itself where needed"
fi

# --- Preflight ---------------------------------------------------------

[[ -f "$SCRIPT_DIR/go.mod" ]] || die "go.mod not found in $SCRIPT_DIR — run this from the project root"
[[ -f "$SCRIPT_DIR/main.go" ]] || die "main.go not found in $SCRIPT_DIR — run this from the project root"

require_cmd go
require_cmd ddev
require_cmd docker

echo "Building wpdev from $SCRIPT_DIR ..."

# --- Build ---------------------------------------------------------------

cd "$SCRIPT_DIR"

# Not `local` — the EXIT trap below fires after the script's flow reaches
# this point and keeps running, so this needs to stay in scope through to
# actual script exit (a `local` inside a function would go out of scope
# the moment that function returned, causing an "unbound variable" error
# under `set -u` when the trap finally fires).
build_dir="$(mktemp -d)"
trap 'rm -rf "$build_dir"' EXIT

go build -o "$build_dir/$BIN_NAME" .
[[ -x "$build_dir/$BIN_NAME" ]] || die "build did not produce an executable"

echo "✓ build succeeded"

# --- Install binary -----------------------------------------------------

sudo mkdir -p "$(dirname "$BIN_DEST")"
sudo cp "$build_dir/$BIN_NAME" "$BIN_DEST"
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

# --- Bash completion ------------------------------------------------------
#
# Best-effort: drop into whichever bash-completion.d directory exists on
# this system. Non-fatal if none do — the person can still get it
# manually via `wpdev completion bash`.

install_bash_completion() {
  local dest
  for dest in /etc/bash_completion.d /usr/local/etc/bash_completion.d; do
    if [[ -d "$dest" ]]; then
      "$BIN_DEST" completion bash | sudo tee "$dest/wpdev" >/dev/null
      echo "✓ bash completion installed to $dest/wpdev"
      return
    fi
  done
  echo "  (bash completion not auto-installed — no bash_completion.d directory found; run 'wpdev completion bash' to get the script)"
}

# --- Runtime dirs (created now so first run doesn't need extra prompts) ---

mkdir -p "$HOME/wpdev-sites"
umask 077
mkdir -p "$HOME/.wpdev/cache"

# --- Verify -------------------------------------------------------------

hash -r 2>/dev/null || true

if command -v wpdev &>/dev/null; then
  install_bash_completion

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