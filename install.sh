#!/usr/bin/env bash
#
# install.sh — downloads a prebuilt wpdev binary from GitHub Releases and
# installs it onto this machine. No Go, ddev, or Docker required locally
# just to install the CLI itself.
#
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/<owner>/wpdev/main/install.sh | bash
#   ./install.sh                # installs the latest release
#   ./install.sh --version v1.2.3
#
# To build from source instead, use install-source.sh.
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

# Parse args here.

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

# Detect platform here.
#
# Two independent functions, each echoing exactly one token, rather than
# one function echoing "os arch" for `read -r os arch < <(...)` to split
# back apart. That combined echo+read+process-substitution pattern is
# where a real bug showed up in practice — os ended up holding the
# entire "darwin arm64" string with arch left empty, producing a
# malformed download URL. Plain `os="$(detect_os)"` command substitution
# can't suffer that failure mode: each call captures exactly one value,
# with no splitting step to go wrong.

detect_os() {
  case "$(uname -s)" in
    Linux)  echo "linux" ;;
    Darwin) echo "darwin" ;;
    *) die "unsupported OS: $(uname -s) — wpdev only ships Linux and macOS binaries" ;;
  esac
}

detect_arch() {
  case "$(uname -m)" in
    x86_64|amd64) echo "amd64" ;;
    arm64|aarch64) echo "arm64" ;;
    *) die "unsupported architecture: $(uname -m)" ;;
  esac
}

os="$(detect_os)"
arch="$(detect_arch)"
echo "Detected platform: ${os}/${arch}"

# Resolve the version to install here.

tag="$VERSION"
if [[ -z "$tag" ]]; then
  echo "Resolving latest release..."
  api_url="https://api.github.com/repos/${GH_REPO}/releases/latest"
  tag="$(curl -fsSL "$api_url" | grep -m1 '"tag_name"' | sed -E 's/.*"tag_name":[[:space:]]*"([^"]+)".*/\1/')"
  [[ -n "$tag" ]] || die "could not determine latest release tag from $api_url"
fi

# Download the release here.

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

if ! curl -fL --progress-bar "$url" -o "$tmp_dir/$asset"; then
  die "download failed — no release asset found at $url (check --version, or that $GH_REPO has published releases)"
fi
echo "✓ downloaded $asset"

# Verify against checksums.txt if the release publishes one — skips
# quietly if it's not there rather than failing the whole install.
checksums_url="https://github.com/${GH_REPO}/releases/download/${tag}/checksums.txt"
if curl -fsSL "$checksums_url" -o "$tmp_dir/checksums.txt" 2>/dev/null; then
  if command -v sha256sum &>/dev/null; then
    if ! (cd "$tmp_dir" && grep " ${asset}\$" checksums.txt | sha256sum -c - >/dev/null); then
      die "checksum verification failed for $asset — aborting"
    fi
    echo "✓ checksum verified"
  elif command -v shasum &>/dev/null; then
    if ! (cd "$tmp_dir" && grep " ${asset}\$" checksums.txt | shasum -a 256 -c - >/dev/null); then
      die "checksum verification failed for $asset — aborting"
    fi
    echo "✓ checksum verified"
  fi
else
  echo "  (no checksums.txt published for $tag, skipping verification)"
fi

tar -xzf "$tmp_dir/$asset" -C "$tmp_dir"
[[ -x "$tmp_dir/$BIN_NAME" ]] || die "downloaded archive did not contain an executable '$BIN_NAME'"
echo "✓ extracted archive"

# Install the binary here.

echo "Installing binary to $BIN_DEST (you may be asked for your password)..."
sudo mkdir -p "$(dirname "$BIN_DEST")"
sudo cp "$tmp_dir/$BIN_NAME" "$BIN_DEST"
sudo chmod 755 "$BIN_DEST"
echo "✓ binary installed"

# Install the man page here.

if [[ -f "$tmp_dir/man/wpdev.1" ]]; then
  sudo mkdir -p "$MAN_DIR"
  sudo cp "$tmp_dir/man/wpdev.1" "$MAN_DIR/wpdev.1"
  sudo mandb &>/dev/null || sudo /usr/libexec/makewhatis /usr/local/share/man &>/dev/null || true
  echo "✓ man page installed — try: man wpdev"
else
  echo "⚠ man page not found in release archive, skipping"
fi

# Set up shell completion here.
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

# Set up runtime dirs here, so first run doesn't need extra prompts.

echo "Setting up ~/wpdev-sites and ~/.wpdev/cache..."
mkdir -p "$HOME/wpdev-sites"
umask 077
mkdir -p "$HOME/.wpdev/cache"

# Verify the install here.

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