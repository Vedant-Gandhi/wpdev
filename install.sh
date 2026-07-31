#!/usr/bin/env bash
#
# install.sh — builds or downloads and installs wpdev onto this machine.
#
# Two modes, auto-detected:
#   1. Source mode  — run from a cloned repo with Go installed: builds a
#      static binary with `go build`, same as before.
#   2. Release mode — run standalone (e.g. curl-piped, no go.mod next to
#      this script, or Go unavailable): downloads the matching prebuilt
#      binary from the latest GitHub Release instead.
#
# Force a mode explicitly with --source or --release. Pin a version in
# release mode with --version vX.Y.Z (defaults to latest).
#
# Safe to re-run (idempotent).

set -euo pipefail
IFS=$'\n\t'

# TODO: replace with your actual GitHub owner/repo — must match
# .goreleaser.yaml's release.github settings.
readonly GH_REPO="YOUR_GH_USER/wpdev"

readonly SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
readonly BIN_NAME="wpdev"
readonly BIN_DEST="/usr/local/bin/${BIN_NAME}"
readonly MAN_DIR="/usr/local/share/man/man1"

MODE=""       # "source" | "release", set by --source/--release or auto-detected
VERSION=""    # release tag to install in release mode; empty = latest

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
    --source)
      MODE="source"
      shift
      ;;
    --release)
      MODE="release"
      shift
      ;;
    --version)
      shift
      [[ $# -gt 0 ]] || die "--version requires a value, e.g. --version v1.2.3"
      VERSION="$1"
      shift
      ;;
    -h|--help)
      echo "usage: install.sh [--source|--release] [--version vX.Y.Z]"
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

# --- Mode auto-detection ---------------------------------------------------

if [[ -z "$MODE" ]]; then
  if [[ -f "$SCRIPT_DIR/go.mod" && -f "$SCRIPT_DIR/main.go" ]] && command -v go &>/dev/null; then
    MODE="source"
  else
    MODE="release"
  fi
fi

echo "Install mode: $MODE"

# --- Platform detection (used by release mode) ----------------------------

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

# --- Build from source -----------------------------------------------------

build_from_source() {
  [[ -f "$SCRIPT_DIR/go.mod" ]] || die "go.mod not found in $SCRIPT_DIR — run this from the project root, or use --release"
  [[ -f "$SCRIPT_DIR/main.go" ]] || die "main.go not found in $SCRIPT_DIR — run this from the project root, or use --release"
  require_cmd go
  require_cmd ddev
  require_cmd docker

  echo "Building wpdev from $SCRIPT_DIR ..."
  cd "$SCRIPT_DIR"

  local build_dir
  build_dir="$(mktemp -d)"
  trap 'rm -rf "$build_dir"' EXIT

  go build -o "$build_dir/$BIN_NAME" .
  [[ -x "$build_dir/$BIN_NAME" ]] || die "build did not produce an executable"
  echo "✓ build succeeded"

  install_binary "$build_dir/$BIN_NAME"

  if [[ -f "$SCRIPT_DIR/man/wpdev.1" ]]; then
    install_man "$SCRIPT_DIR/man/wpdev.1"
  else
    echo "⚠ man/wpdev.1 not found, skipping man page install"
  fi
}

# --- Download prebuilt release ---------------------------------------------

download_release() {
  require_cmd curl
  require_cmd tar

  read -r os arch < <(detect_platform)

  local tag api_url
  if [[ -n "$VERSION" ]]; then
    tag="$VERSION"
  else
    api_url="https://api.github.com/repos/${GH_REPO}/releases/latest"
    tag="$(curl -fsSL "$api_url" | grep -m1 '"tag_name"' | sed -E 's/.*"tag_name":\s*"([^"]+)".*/\1/')"
    [[ -n "$tag" ]] || die "could not determine latest release tag from $api_url"
  fi

  local asset="wpdev_${os}_${arch}.tar.gz"
  local url="https://github.com/${GH_REPO}/releases/download/${tag}/${asset}"

  echo "Downloading wpdev ${tag} (${os}/${arch}) ..."

  local tmp_dir
  tmp_dir="$(mktemp -d)"
  trap 'rm -rf "$tmp_dir"' EXIT

  curl -fsSL "$url" -o "$tmp_dir/$asset" \
    || die "download failed — no release asset found at $url (check --version, or that $GH_REPO has published releases)"

  # Verify against checksums.txt if the release publishes one — skips
  # quietly if it's not there rather than failing the whole install.
  local checksums_url="https://github.com/${GH_REPO}/releases/download/${tag}/checksums.txt"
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

  install_binary "$tmp_dir/$BIN_NAME"

  if [[ -f "$tmp_dir/man/wpdev.1" ]]; then
    install_man "$tmp_dir/man/wpdev.1"
  else
    echo "⚠ man page not found in release archive, skipping"
  fi
}

# --- Shared install steps ---------------------------------------------------

install_binary() {
  local src="$1"
  sudo mkdir -p "$(dirname "$BIN_DEST")"
  sudo cp "$src" "$BIN_DEST"
  sudo chmod 755 "$BIN_DEST"
}

install_man() {
  local src="$1"
  sudo mkdir -p "$MAN_DIR"
  sudo cp "$src" "$MAN_DIR/wpdev.1"
  sudo mandb &>/dev/null || sudo /usr/libexec/makewhatis /usr/local/share/man &>/dev/null || true
  echo "✓ man page installed — try: man wpdev"
}

# Best-effort: drop the bash completion script into whichever
# bash-completion.d directory exists on this system. Non-fatal if none do
# — the person can still get it manually via `wpdev completion bash`.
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

# --- Run ---------------------------------------------------------------

if [[ "$MODE" == "source" ]]; then
  build_from_source
else
  download_release
fi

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