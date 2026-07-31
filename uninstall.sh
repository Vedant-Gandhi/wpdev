#!/usr/bin/env bash
#
# uninstall.sh — removes wpdev from this machine.
#
# Removes the binary and man page. Leaves ~/wpdev-sites and ~/.wpdev/cache
# alone unless you pass --purge, since those contain actual site data.

set -euo pipefail
IFS=$'\n\t'

readonly BIN_DEST="/usr/local/bin/wpdev"
readonly MAN_DEST="/usr/local/share/man/man1/wpdev.1"

die() {
  echo "Stopping the process due to following reason: $*" >&2
  exit 1
}

if [[ $EUID -eq 0 ]]; then
  die "don't run uninstall.sh directly as root — it will use sudo itself where needed"
fi

PURGE=false
for arg in "$@"; do
  case "$arg" in
    --purge) PURGE=true ;;
    -h|--help)
      echo "usage: ./uninstall.sh [--purge]"
      echo "  --purge   also delete ~/wpdev-sites and ~/.wpdev (your actual sites!)"
      exit 0
      ;;
  esac
done

# --- Remove binary ---------------------------------------------------------

if [[ -f "$BIN_DEST" ]]; then
  sudo rm -f "$BIN_DEST"
  echo "✓ removed $BIN_DEST"
else
  echo "· $BIN_DEST not found, skipping"
fi

# --- Remove man page ---------------------------------------------------------

if [[ -f "$MAN_DEST" ]]; then
  sudo rm -f "$MAN_DEST"
  sudo mandb &>/dev/null || sudo /usr/libexec/makewhatis /usr/local/share/man &>/dev/null || true
  echo "✓ removed $MAN_DEST"
else
  echo "· $MAN_DEST not found, skipping"
fi

# --- Optionally purge site data ---------------------------------------------

if $PURGE; then
  echo ""
  echo "⚠ --purge will delete:"
  echo "    $HOME/wpdev-sites  (all your sites and their DDEV projects)"
  echo "    $HOME/.wpdev       (cached version lists)"
  read -r -p "Are you sure? [y/N] " ans
  if [[ "$ans" =~ ^[Yy]$ ]]; then
    if [[ -d "$HOME/wpdev-sites" ]]; then
      for dir in "$HOME/wpdev-sites"/*/; do
        [[ -d "$dir/.ddev" ]] || continue
        echo "  stopping and deleting $(basename "$dir")..."
        (cd "$dir" && ddev delete -Oy) &>/dev/null || true
      done
      rm -rf -- "$HOME/wpdev-sites"
      echo "✓ removed $HOME/wpdev-sites"
    fi
    rm -rf -- "$HOME/.wpdev"
    echo "✓ removed $HOME/.wpdev"
  else
    echo "skipped purge"
  fi
else
  echo ""
  echo "Site data left untouched at ~/wpdev-sites and ~/.wpdev"
  echo "Run './uninstall.sh --purge' to remove those too."
fi

echo ""
echo "✓ wpdev uninstalled"