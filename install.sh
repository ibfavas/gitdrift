#!/usr/bin/env bash
# gitdrift one-line installer: downloads the latest release, verifies its
# SHA-256 checksum, installs to ~/.local/bin and enables the systemd user unit.
set -euo pipefail

REPO="ibfavas/gitdrift"
BIN_DIR="${HOME}/.local/bin"
BIN_PATH="${BIN_DIR}/gitdrift"
UNIT_URL="http://127.0.0.1:7464"

fail() {
  printf 'install.sh: %s\n' "$1" >&2
  exit 1
}

command -v curl >/dev/null 2>&1 || fail "curl is required"
command -v tar >/dev/null 2>&1 || fail "tar is required"

os="$(uname -s | tr '[:upper:]' '[:lower:]')"
[ "$os" = "linux" ] || fail "unsupported OS '${os}' (only linux is supported)"

raw_arch="$(uname -m)"
case "$raw_arch" in
  x86_64 | amd64) arch="amd64" ;;
  aarch64 | arm64) arch="arm64" ;;
  *) fail "unsupported architecture '${raw_arch}' (supported: amd64, arm64)" ;;
esac

if command -v sha256sum >/dev/null 2>&1; then
  sha_cmd="sha256sum"
elif command -v shasum >/dev/null 2>&1; then
  sha_cmd="shasum -a 256"
else
  fail "sha256sum or shasum is required to verify the download"
fi

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

api="https://api.github.com/repos/${REPO}/releases/latest"
release_json="${tmp}/release.json"
curl -fsSL --proto '=https' --tlsv1.2 "$api" -o "$release_json" ||
  fail "could not fetch latest release metadata from ${api}"

tag="$(grep -o '"tag_name"[[:space:]]*:[[:space:]]*"[^"]*"' "$release_json" | head -n1 | sed -E 's/.*"([^"]+)"$/\1/')"
[ -n "$tag" ] || fail "could not determine latest release tag"

asset="gitdrift_${tag}_linux_${arch}.tar.gz"
base="https://github.com/${REPO}/releases/download/${tag}"

printf 'Downloading %s (%s)...\n' "$asset" "$tag"
curl -fsSL --proto '=https' --tlsv1.2 "${base}/${asset}" -o "${tmp}/${asset}" ||
  fail "could not download ${asset}"
curl -fsSL --proto '=https' --tlsv1.2 "${base}/checksums.txt" -o "${tmp}/checksums.txt" ||
  fail "could not download checksums.txt"

expected="$(awk -v f="$asset" '{ n=$2; sub(/^\*/, "", n); sub(/^\.\//, "", n); if (n == f) { print $1; exit } }' "${tmp}/checksums.txt")"
[ -n "$expected" ] || fail "checksum for ${asset} not found in checksums.txt"
actual="$($sha_cmd "${tmp}/${asset}" | awk '{print $1}')"
if [ "$expected" != "$actual" ]; then
  fail "checksum mismatch for ${asset} (expected ${expected}, got ${actual})"
fi

mkdir -p "${tmp}/extract" "$BIN_DIR"
tar -xzf "${tmp}/${asset}" -C "${tmp}/extract"
src="${tmp}/extract/gitdrift"
[ -f "$src" ] || fail "archive did not contain a gitdrift binary"

install -m 0755 "$src" "$BIN_PATH"
printf 'Installed %s to %s\n' "$tag" "$BIN_PATH"

# Register, enable and start the systemd --user unit (no sudo required).
if ! "$BIN_PATH" install-service; then
  printf '\nService setup failed. You can start gitdrift manually with: %s\n' "$BIN_PATH" >&2
  exit 1
fi

printf '\ngitdrift is running: %s\n' "$UNIT_URL"
case ":${PATH}:" in
  *":${BIN_DIR}:"*) ;;
  *)
    printf 'Note: %s is not in your PATH. Add this to your shell profile:\n' "$BIN_DIR"
    printf '  export PATH="%s:$PATH"\n' "$BIN_DIR"
    ;;
esac
