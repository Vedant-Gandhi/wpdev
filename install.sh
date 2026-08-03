#!/usr/bin/env bash
#
# install.sh — downloads a prebuilt wpdev binary from GitHub Releases and
# installs it onto this machine. No Go, ddev, or Docker required locally
# just to install the CLI itself.
#
# Safe to re-run (idempotent).

set -euo pipefail
IFS=$'\n\t'

# TODO: replace with your actual GitHub owner/repo — must match
# .goreleaser.yaml's release.github settings.
readonly GH_REPO="Vedant-Gandhi/wpdev"

readonly BIN_NAME="wpdev"
readonly BIN_DEST="/usr/local/bin/${BIN_NAME}"
readonly MAN_DIR="/usr/local/share/man/man1"

VERSION="" # release tag to install; empty = latest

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
    --version)
      shift
      [[ $# -gt 0 ]] || die "--version requires a value, e.g. --version v1.2.3"
      VERSION="$1"
      shift
      ;;
    -h|--help)
      echo "usage: install.sh [--version vX.Y.Z]"
      echo "Downloads and installs a prebuilt wpdev release (defaults to latest)."
      exit 0
      ;;
    *)
      die "unknown argument '$1'"
      ;;
  esac
done

if [[ $EUID -eq 0 ]]; then
  die "don't run install.sh directly as root — it will use sudo itself where needed"
fi

require_cmd curl
require_cmd tar

# --- Platform detection ---------------------------------------------------

detect_platform() {
  local os arch
  case "$(uname -s)" in
    Linux)  os="linux" ;;
    Darwin) os="darwin" ;;
    *) die "unsupported OS: $(uname -s) — wpdev only ships Linux and macOS binaries" ;;
  esac
  case "$(uname -m)" in
    x86_64|amd64) arch="amd64" ;;
    arm64|aarch64) arch="arm64" ;;
    *) die "unsupported architecture: $(uname -m)" ;;
  esac
  echo "${os} ${arch}"
}

read -r os arch < <(detect_platform)

# --- Resolve version -------------------------------------------------------

tag="$VERSION"
if [[ -z "$tag" ]]; then
  api_url="https://api.github.com/repos/${GH_REPO}/releases/latest"
  tag="$(curl -fsSL "$api_url" | grep -m1 '"tag_name"' | sed -E 's/.*"tag_name":[[:space:]]*"([^"]+)".*/\1/')"
  [[ -n "$tag" ]] || die "could not determine latest release tag from $api_url"
fi

# --- Download ---------------------------------------------------------

asset="wpdev_${os}_${arch}.tar.gz"
url="https://github.com/${GH_REPO}/releases/download/${tag}/${asset}"

echo "Downloading wpdev ${tag} (${os}/${arch}) ..."

# Not `local` — the EXIT trap below fires after the script's flow reaches
# this point and keeps running, so this needs to stay in scope through to
# actual script exit (a `local` inside a function would go out of scope
# the moment that function returned, causing an "unbound variable" error
# under `set -u` when the trap finally fires).
tmp_dir="$(mktemp -d)"
trap 'rm -rf "$tmp_dir"' EXIT

curl -fsSL "$url" -o "$tmp_dir/$asset" \
  || die "download failed — no release asset found at $url (check --version, or that $GH_REPO has published releases)"

# Verify against checksums.txt if the release publishes one — skips
# quietly if it's not there rather than failing the whole install.
checksums_url="https://github.com/${GH_REPO}/releases/download/${tag}/checksums.txt"
if curl -fsSL "$checksums_url" -o "$tmp_dir/checksums.txt" 2>/dev/null; then
  if command -v sha256sum &>/dev/null; then
    (cd "$tmp_dir" && grep " ${asset}\$" checksums.txt | sha256sum -c -) \
      || die "checksum verification failed for $asset — aborting"
    echo "✓ checksum verified"
  elif command -v shasum &>/dev/null; then
    (cd "$tmp_dir" && grep " ${asset}\$" checksums.txt | shasum -a 256 -c -) \
      || die "checksum verification failed for $asset — aborting"
    echo "✓ checksum verified"
  fi
fi

tar -xzf "$tmp_dir/$asset" -C "$tmp_dir"
[[ -x "$tmp_dir/$BIN_NAME" ]] || die "downloaded archive did not contain an executable '$BIN_NAME'"

# --- Install binary -----------------------------------------------------

sudo mkdir -p "$(dirname "$BIN_DEST")"
sudo cp "$tmp_dir/$BIN_NAME" "$BIN_DEST"
sudo chmod 755 "$BIN_DEST"

# --- Man page ---------------------------------------------------------

if [[ -f "$tmp_dir/man/wpdev.1" ]]; then
  sudo mkdir -p "$MAN_DIR"
  sudo cp "$tmp_dir/man/wpdev.1" "$MAN_DIR/wpdev.1"
  sudo mandb &>/dev/null || sudo /usr/libexec/makewhatis /usr/local/share/man &>/dev/null || true
  echo "✓ man page installed — try: man wpdev"
else
  echo "⚠ man page not found in release archive, skipping"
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
  echo "✓ wpdev ${tag} installed successfully"
  echo "  binary:  $BIN_DEST"
  echo "  sites:   $HOME/wpdev-sites"
  echo "  cache:   $HOME/.wpdev/cache"
  echo ""
  wpdev help
else
  die "installation finished but 'wpdev' is not on PATH — check that /usr/local/bin is in \$PATH"
fi