#!/usr/bin/env bash
# gitdrift uninstaller: stops/removes the systemd user unit and the binary,
# then asks before deleting local SQLite/config data.
set -euo pipefail

BIN_DIR="${HOME}/.local/bin"
BIN_PATH="${BIN_DIR}/gitdrift"
DATA_DIR="${GITDRIFT_DATA_DIR:-${HOME}/.local/share/gitdrift}"

if [ -x "$BIN_PATH" ]; then
  "$BIN_PATH" uninstall-service || printf 'warning: service removal reported an error\n' >&2
else
  # Binary already gone: still try to stop/remove a leftover user unit.
  if command -v systemctl >/dev/null 2>&1; then
    systemctl --user disable --now gitdrift.service >/dev/null 2>&1 || true
  fi
  rm -f "${HOME}/.config/systemd/user/gitdrift.service"
  if command -v systemctl >/dev/null 2>&1; then
    systemctl --user daemon-reload >/dev/null 2>&1 || true
  fi
fi

if [ -e "$BIN_PATH" ]; then
  rm -f "$BIN_PATH"
  printf 'Removed %s\n' "$BIN_PATH"
fi

if [ -d "$DATA_DIR" ]; then
  printf '\nLocal data found at %s\n' "$DATA_DIR"
  printf 'This contains the SQLite cache, settings, and encrypted GitHub tokens.\n'
  answer=""
  if ! read -r -p "Delete local gitdrift data? [y/N] " answer < /dev/tty 2>/dev/null; then
    answer=""
  fi
  case "$answer" in
    y | Y | yes | YES)
      rm -rf -- "$DATA_DIR"
      printf 'Deleted %s\n' "$DATA_DIR"
      ;;
    *)
      printf 'Kept %s\n' "$DATA_DIR"
      ;;
  esac
else
  printf 'No local data at %s\n' "$DATA_DIR"
fi

printf 'gitdrift uninstalled\n'
