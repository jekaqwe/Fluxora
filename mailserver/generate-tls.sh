#!/bin/sh
set -eu

SCRIPT_DIR="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
TLS_DIR="$SCRIPT_DIR/tls"
CERT="$TLS_DIR/server.crt"
KEY="$TLS_DIR/server.key"

mkdir -p "$TLS_DIR"
if [ -e "$CERT" ] || [ -e "$KEY" ]; then
  echo "TLS certificate already exists. Remove mailserver/tls/server.crt and server.key first if you intend to rotate it." >&2
  exit 1
fi

if ! command -v openssl >/dev/null 2>&1; then
  echo "OpenSSL is required. Install it first (for Debian/Ubuntu: apt-get install openssl)." >&2
  exit 1
fi

openssl req -x509 -newkey rsa:3072 -sha256 -nodes -days 825 \
  -keyout "$KEY" \
  -out "$CERT" \
  -subj "/CN=mailserver" \
  -addext "subjectAltName=DNS:mailserver" \
  -addext "basicConstraints=critical,CA:TRUE" \
  -addext "keyUsage=critical,digitalSignature,keyEncipherment,keyCertSign"

chmod 600 "$KEY"
chmod 644 "$CERT"

echo "Created private SMTP TLS certificate:"
echo "  $CERT"
echo "  $KEY"
echo "The certificate is trusted only by the Fluxora backend through SMTP_TLS_CA_FILE."
