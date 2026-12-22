#!/usr/bin/env bash
set -euo pipefail

root="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
env_dir="${XDG_CONFIG_HOME:-$HOME/.config}/son"
env_file="$env_dir/env"
provided_host="${SONAR_HOST_URL:-}"
provided_token="${SONAR_TOKEN:-}"
provided_organization="${SONAR_ORGANIZATION:-}"

if ! command -v go >/dev/null 2>&1; then
  printf '%s\n' 'Go 1.25 or newer is required. Install Go, then rerun this script.' >&2
  exit 2
fi


ensure_scanner() {
  if command -v sonar-scanner >/dev/null 2>&1; then
    return
  fi
  if command -v brew >/dev/null 2>&1; then
    printf '%s\n' 'Installing SonarScanner with Homebrew…' >&2
    if brew install sonar-scanner && command -v sonar-scanner >/dev/null 2>&1; then
      return
    fi
    printf '%s\n' 'Warning: SonarScanner installation failed. Maven and Gradle projects can still use their build runners.' >&2
  else
    printf '%s\n' 'Warning: SonarScanner is not installed; generic projects cannot scan until it is available.' >&2
  fi
  printf '%s\n' 'Install it with: brew install sonar-scanner' >&2
  printf '%s\n' 'Or install the official CLI and add its bin directory to PATH: https://docs.sonarsource.com/sonarqube-server/analyzing-source-code/scanners/sonarscanner/' >&2
}

ensure_scanner
# Existing saved values are defaults; explicit shell values win.
if [ -f "$env_file" ]; then
  # shellcheck disable=SC1090
  . "$env_file"
fi
if [ -n "$provided_host" ]; then SONAR_HOST_URL="$provided_host"; fi
if [ -n "$provided_token" ]; then SONAR_TOKEN="$provided_token"; fi
if [ -n "$provided_organization" ]; then SONAR_ORGANIZATION="$provided_organization"; fi

prompt_value() {
  name="$1"
  current="${!name:-}"
  if [ -n "$current" ]; then
    printf -v "$name" '%s' "$current"
    return
  fi
  if [ "$name" = "SONAR_TOKEN" ]; then
    printf '%s: ' "$name" >&2
    IFS= read -r -s value
    printf '\n' >&2
  else
    printf '%s: ' "$name" >&2
    IFS= read -r value
  fi
  if [ -z "$value" ]; then
    printf '%s is required.\n' "$name" >&2
    exit 2
  fi
  printf -v "$name" '%s' "$value"
}

prompt_value SONAR_HOST_URL
prompt_value SONAR_TOKEN

case "${SONAR_HOST_URL#https://}" in
  sonarcloud.io|sonarqube.us)
    prompt_value SONAR_ORGANIZATION
    ;;
esac

bin_dir="${SON_INSTALL_BIN:-$HOME/.local/bin}"
mkdir -p "$bin_dir"

mkdir -p "$env_dir"
chmod 700 "$env_dir"
quote() { printf "%s" "$1" | sed "s/'/'\\''/g"; }
{
  printf "export SONAR_HOST_URL='%s'\n" "$(quote "$SONAR_HOST_URL")"
  printf "export SONAR_TOKEN='%s'\n" "$(quote "$SONAR_TOKEN")"
  printf "export PATH='%s':\"\$PATH\"\n" "$(quote "$bin_dir")"
  if [ -n "${SONAR_ORGANIZATION:-}" ]; then
    printf "export SONAR_ORGANIZATION='%s'\n" "$(quote "$SONAR_ORGANIZATION")"
  fi
} >"$env_file"
chmod 600 "$env_file"

case "${SHELL:-}" in
  */zsh) profile="$HOME/.zshrc" ;;
  *) profile="$HOME/.bashrc" ;;
esac
source_line="[ -f '$env_file' ] && . '$env_file'"
touch "$profile"
if ! grep -Fqx "$source_line" "$profile"; then
  printf '\n# Son configuration\n%s\n' "$source_line" >>"$profile"
fi

(
  cd "$root"
  go build -o "$bin_dir/son-bin" ./cmd/son
)
{
  printf '%s\n' '#!/bin/sh'
  printf "[ -f '%s' ] && . '%s'\n" "$(quote "$env_file")" "$(quote "$env_file")"
  printf "exec '%s' \"\$@\"\n" "$(quote "$bin_dir/son-bin")"
} >"$bin_dir/son"
chmod 755 "$bin_dir/son"

if ! "$bin_dir/son" mcp install --client auto; then
  printf '%s\n' 'Warning: Son could not configure an MCP client automatically. Run: son mcp install --client auto' >&2
fi

if ! "$bin_dir/son" skill install; then
  printf '%s\n' 'Warning: Son could not install its agent skill. Run: son skill install' >&2
fi

printf 'Installed son in %s\nRun this once in the current shell: export PATH="%s:$PATH"\n' "$bin_dir" "$bin_dir"
