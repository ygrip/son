#!/usr/bin/env sh
set -eu

REPO="${SON_REPO:-ygrip/son}"
VERSION="${SON_VERSION:-latest}"
BIN_DIR="${SON_INSTALL_BIN:-$HOME/.local/bin}"
NO_CONFIGURE="${SON_NO_CONFIGURE:-0}"

fail() {
  printf 'Error: %s\n' "$1" >&2
  exit 1
}

need_cmd() {
  command -v "$1" >/dev/null 2>&1 || fail "required command not found: $1"
}

detect_os() {
  case "$(uname -s)" in
    Darwin) printf '%s' 'darwin' ;;
    Linux)  printf '%s' 'linux' ;;
    *)      fail "unsupported operating system: $(uname -s)" ;;
  esac
}

detect_arch() {
  case "$(uname -m)" in
    x86_64|amd64)  printf '%s' 'amd64' ;;
    arm64|aarch64) printf '%s' 'arm64' ;;
    *)             fail "unsupported architecture: $(uname -m)" ;;
  esac
}

sha256_file() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{print $1}'
  else
    fail 'neither sha256sum nor shasum is available to verify checksums'
  fi
}

need_cmd curl
need_cmd uname
need_cmd mktemp
need_cmd awk

OS="$(detect_os)"
ARCH="$(detect_arch)"
ASSET="son-${OS}-${ARCH}"

if [ "$VERSION" = "latest" ]; then
  BASE_URL="https://github.com/${REPO}/releases/latest/download"
else
  case "$VERSION" in
    v*) ;;
    *)  VERSION="v${VERSION}" ;;
  esac
  BASE_URL="https://github.com/${REPO}/releases/download/${VERSION}"
fi

TMP_DIR="$(mktemp -d)"
cleanup() {
  rm -rf "$TMP_DIR"
}
trap cleanup EXIT INT TERM

printf 'Downloading %s (%s)...\n' "$ASSET" "$VERSION"
curl -fsSL "${BASE_URL}/${ASSET}" -o "${TMP_DIR}/${ASSET}" \
  || fail "failed to download ${BASE_URL}/${ASSET}"
curl -fsSL "${BASE_URL}/checksums.txt" -o "${TMP_DIR}/checksums.txt" \
  || fail "failed to download ${BASE_URL}/checksums.txt"

EXPECTED="$(awk -v asset="$ASSET" '$2 == asset {print $1}' "${TMP_DIR}/checksums.txt")"
[ -n "$EXPECTED" ] || fail "checksum entry for ${ASSET} not found in checksums.txt"

ACTUAL="$(sha256_file "${TMP_DIR}/${ASSET}")"
if [ "$ACTUAL" != "$EXPECTED" ]; then
  fail "checksum mismatch for ${ASSET} (expected ${EXPECTED}, got ${ACTUAL})"
fi

mkdir -p "$BIN_DIR"
chmod 755 "${TMP_DIR}/${ASSET}"
mv -f "${TMP_DIR}/${ASSET}" "${BIN_DIR}/son"

if [ "$NO_CONFIGURE" != "1" ]; then
  if ! "${BIN_DIR}/son" mcp install --client auto; then
    printf '%s\n' 'Warning: Son could not configure an MCP client automatically. Run: son mcp install --client auto' >&2
  fi
  if ! "${BIN_DIR}/son" skill install; then
    printf '%s\n' 'Warning: Son could not install its agent skill. Run: son skill install' >&2
  fi
fi

INSTALLED_VERSION="$("${BIN_DIR}/son" version 2>/dev/null || printf 'unknown')"
printf 'Installed son %s to %s/son\n' "$INSTALLED_VERSION" "$BIN_DIR"

case ":${PATH}:" in
  *":${BIN_DIR}:"*) ;;
  *)
    printf '\nAdd %s to your PATH:\n' "$BIN_DIR"
    printf '  export PATH="%s:$PATH"\n' "$BIN_DIR"
    ;;
esac

printf '\nNext steps:\n'
printf '  1. Configure an organization: son org setup work\n'
printf '     (or export SONAR_HOST_URL and SONAR_TOKEN)\n'
printf '  2. Verify setup in a repo:    son doctor\n'
