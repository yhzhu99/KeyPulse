#!/usr/bin/env bash
set -euo pipefail

platform="${1:-darwin/arm64}"
root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"
mkdir -p dist

sign_args=()
used_identity=""
if [[ -n "${KEYPULSE_CODESIGN_IDENTITY:-}" ]]; then
  used_identity="$KEYPULSE_CODESIGN_IDENTITY"
  sign_args=(-sign "$used_identity")
elif command -v security >/dev/null 2>&1; then
  identity="$(security find-identity -v -p codesigning 2>/dev/null | awk -F'"' '/^[[:space:]]*[0-9]+\)/ && /KeyPulse Local Codesign/ {print $2; exit}')"
  if [[ -z "$identity" ]]; then
    identity="$(security find-identity -v -p codesigning 2>/dev/null | awk -F'"' '/^[[:space:]]*[0-9]+\)/ {print $2; exit}')"
  fi
  if [[ -n "$identity" ]]; then
    used_identity="$identity"
    sign_args=(-sign "$used_identity")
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
if [[ -n "$used_identity" ]]; then
  printf '签名身份: %s（稳定签名，覆盖更新可保留输入监控授权）\n' "$used_identity"
else
  cat <<'EOF'
[提示] 当前产物使用 ad-hoc 签名（未检测到受信任代码签名证书）：
  覆盖更新 /Applications/KeyPulse.app 后，macOS「输入监控」旧签名会失效。
  请在「系统设置 → 隐私与安全性 → 输入监控」中移除（-）旧 KeyPulse 并重新添加，或取消勾选再重新勾选，然后重启 KeyPulse。
  如需后续免重授权，可先运行: bash scripts/setup-codesign.sh
EOF
fi
