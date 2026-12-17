#!/usr/bin/env bash
set -euo pipefail

platform="${1:-darwin/arm64}"
root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"
mkdir -p dist

sign_args=()
if [[ -n "${KEYPULSE_CODESIGN_IDENTITY:-}" ]]; then
  sign_args=(-sign "$KEYPULSE_CODESIGN_IDENTITY")
elif command -v security >/dev/null 2>&1; then
  identity="$(security find-identity -v -p codesigning 2>/dev/null | awk -F'"' '/^[[:space:]]*[0-9]+\)/ && /KeyPulse Local Codesign/ {print $2; exit}')"
  if [[ -z "$identity" ]]; then
    identity="$(security find-identity -v -p codesigning 2>/dev/null | awk -F'"' '/^[[:space:]]*[0-9]+\)/ {print $2; exit}')"
  fi
  if [[ -n "$identity" ]]; then
    sign_args=(-sign "$identity")
  fi
fi
build_args=(-platform "$platform" -skip-dmg -o dist)
if [[ ${#sign_args[@]} -gt 0 ]]; then
  build_args+=("${sign_args[@]}")
fi
CGO_ENABLED=1 go run github.com/egoist/mygo/cmd/mygo build "${build_args[@]}"
bundle="dist/${platform//\//-}/KeyPulse.app"
if [[ ! -d "$bundle" ]]; then
  echo "未找到构建产物: $bundle" >&2
  exit 1
fi
printf '已生成 %s\n' "$bundle"
