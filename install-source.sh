#!/usr/bin/env bash
#
# install-source.sh — builds wpdev from source and installs it onto this
# machine.
#
# For installing a prebuilt release binary instead (no Go/ddev/docker
# required locally), use install.sh.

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

# --- Shell completion --------------------------------------------------
#
# Best-effort, two tiers per shell:
#   1. Drop into a system-wide completions directory if one exists (works
#      for every shell session, no rc-file edit needed).
#   2. Otherwise, append a `source <(...)` line to the person's own rc
#      file — idempotent, checked before appending so re-running this
#      script doesn't duplicate it.
# Non-fatal either way; worst case they run `wpdev completion bash|zsh`
# manually.

install_bash_completion() {
  local dest
  for dest in /etc/bash_completion.d /usr/local/etc/bash_completion.d; do
    if [[ -d "$dest" ]]; then
      "$BIN_DEST" completion bash | sudo tee "$dest/wpdev" >/dev/null
      echo "✓ bash completion installed to $dest/wpdev"
      return
    fi
  done

  local rc="$HOME/.bashrc"
  local line='source <(wpdev completion bash)'
  if [[ -f "$rc" ]] && grep -qF "$line" "$rc" 2>/dev/null; then
    echo "✓ bash completion already set up in $rc"
    return
  fi
  if [[ -f "$rc" ]]; then
    {
      echo ""
      echo "# added by wpdev install"
      echo "$line"
    } >> "$rc"
    echo "✓ bash completion added to $rc (restart your shell, or run: $line)"
  else
    echo "  (bash completion not auto-installed — no bash_completion.d directory and no ~/.bashrc found; run 'wpdev completion bash' manually)"
  fi
}

install_zsh_completion() {
  local dest
  for dest in /usr/local/share/zsh/site-functions /usr/share/zsh/site-functions /opt/homebrew/share/zsh/site-functions; do
    if [[ -d "$dest" ]]; then
      "$BIN_DEST" completion zsh | sudo tee "$dest/_wpdev" >/dev/null
      echo "✓ zsh completion installed to $dest/_wpdev"
      return
    fi
  done

  local rc="$HOME/.zshrc"
  local line='source <(wpdev completion zsh)'
  if [[ -f "$rc" ]] && grep -qF "$line" "$rc" 2>/dev/null; then
    echo "✓ zsh completion already set up in $rc"
    return
  fi
  if [[ -f "$rc" ]]; then
    {
      echo ""
      echo "# added by wpdev install"
      echo "$line"
    } >> "$rc"
    echo "✓ zsh completion added to $rc (restart your shell, or run: $line)"
  else
    echo "  (zsh completion not auto-installed — no zsh site-functions directory and no ~/.zshrc found; run 'wpdev completion zsh' manually)"
  fi
}

# --- Runtime dirs (created now so first run doesn't need extra prompts) ---

mkdir -p "$HOME/wpdev-sites"
umask 077
mkdir -p "$HOME/.wpdev/cache"

# --- Verify -------------------------------------------------------------

hash -r 2>/dev/null || true

if command -v wpdev &>/dev/null; then
  install_bash_completion
  install_zsh_completion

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