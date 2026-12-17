#!/usr/bin/env bash
set -euo pipefail

identity="KeyPulse Local Codesign"
keychain="${HOME}/Library/Keychains/login.keychain-db"
if ! command -v security >/dev/null 2>&1 || ! command -v openssl >/dev/null 2>&1; then
  echo "需要 macOS security 与 openssl" >&2
  exit 1
fi

if security find-identity -v -p codesigning "$keychain" 2>/dev/null | grep -Fq '"KeyPulse Local Codesign"'; then
  echo "已存在：${identity}"
  exit 0
fi

tmpdir="$(mktemp -d)"
trap 'rm -rf "$tmpdir"' EXIT
key="$tmpdir/key.pem"
cert="$tmpdir/cert.pem"
p12="$tmpdir/keypulse-local-codesign.p12"
config="$tmpdir/openssl.cnf"
cat >"$config" <<'EOF'
[req]
distinguished_name = subject
x509_extensions = codesigning
prompt = no
[subject]
CN = KeyPulse Local Codesign
O = KeyPulse Local Development
[ codesigning ]
keyUsage = critical,digitalSignature
extendedKeyUsage = critical,codeSigning
basicConstraints = critical,CA:false
subjectKeyIdentifier = hash
EOF

openssl req -new -newkey rsa:2048 -nodes -x509 -days 3650 \
  -keyout "$key" -out "$cert" -config "$config" >/dev/null 2>&1
openssl pkcs12 -export -out "$p12" -inkey "$key" -in "$cert" \
  -name "$identity" -passout pass: >/dev/null 2>&1
security import "$p12" -k "$keychain" -P '' \
  -T /usr/bin/codesign -T /usr/bin/security >/dev/null

if ! security find-identity -v -p codesigning "$keychain" 2>/dev/null | grep -Fq '"KeyPulse Local Codesign"'; then
  echo "证书已导入，但未出现在有效代码签名身份中" >&2
  exit 1
fi
echo "已创建：${identity}"
