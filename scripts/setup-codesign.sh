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
p12_pass="$(openssl rand -hex 16)"
pkcs12_args=(-export -out "$p12" -inkey "$key" -in "$cert" -name "$identity" -macalg sha1 -passout "pass:${p12_pass}")
if openssl version 2>/dev/null | grep -q '^OpenSSL 3'; then
  pkcs12_args=(-legacy "${pkcs12_args[@]}")
fi
openssl pkcs12 "${pkcs12_args[@]}"
security import "$p12" -k "$keychain" -P "$p12_pass" \
  -T /usr/bin/codesign -T /usr/bin/security >/dev/null
# Trust the self-signed certificate for Code Signing so `security find-identity -v`
# recognizes it and macOS TCC anchors Input Monitoring to the certificate rather than
# an ad-hoc CDHash that changes on every rebuild.
security add-trusted-cert -r trustRoot -p codeSign -k "$keychain" "$cert" || true

if ! security find-identity -v -p codesigning "$keychain" 2>/dev/null | grep -Fq '"KeyPulse Local Codesign"'; then
  echo "证书已导入，但尚未被信任为代码签名身份：请在「钥匙串访问」中双击「${identity}」并将「代码签名」设为始终信任。" >&2
  exit 1
fi
echo "已创建并信任：${identity}"
