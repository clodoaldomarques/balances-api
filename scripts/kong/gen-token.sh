#!/usr/bin/env bash
# Gera um JWT HS256 compatível com o consumidor "demo-tenant" do kong.yml.
set -euo pipefail

SECRET="${JWT_SECRET:-super-secret-demo}"
ISSUER="${JWT_ISSUER:-demo-key}"
TTL="${JWT_TTL:-3600}"

python3 - "$SECRET" "$ISSUER" "$TTL" <<'PY'
import base64
import hashlib
import hmac
import json
import sys
import time

secret, issuer, ttl = sys.argv[1], sys.argv[2], int(sys.argv[3])


def b64(data: bytes) -> bytes:
    return base64.urlsafe_b64encode(data).rstrip(b"=")


def encode(obj) -> bytes:
    return b64(json.dumps(obj, separators=(",", ":")).encode())


header = encode({"alg": "HS256", "typ": "JWT"})
payload = encode({"iss": issuer, "sub": "demo-tenant", "exp": int(time.time()) + ttl})
signing_input = header + b"." + payload
signature = b64(hmac.new(secret.encode(), signing_input, hashlib.sha256).digest())
print((signing_input + b"." + signature).decode())
PY
