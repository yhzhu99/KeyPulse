#!/usr/bin/env bash
set -euo pipefail

platform="${1:-darwin/arm64}"
root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"
mkdir -p dist

CGO_ENABLED=1 go run github.com/egoist/mygo/cmd/mygo build -platform "$platform" -skip-dmg -o dist
bundle="dist/${platform//\//-}/KeyPulse.app"
if [[ ! -d "$bundle" ]]; then
  echo "未找到构建产物: $bundle" >&2
  exit 1
fi
printf '已生成 %s\n' "$bundle"
