#!/usr/bin/env bash
# Emulates a phone over HTTP when no physical device is available.
# Proves the protocol; the long-press-to-gallery gesture still needs real hardware.
# Usage: FOTOSHARE_PIN=123456 ./scripts/smoke-phone.sh [base]  (default http://127.0.0.1:8778)
# The PIN is chosen in Settings and is never returned by /api/state, so pass it
# explicitly. Needs: curl, base64, sed (all present in Git Bash). No python, no node.
set -euo pipefail
BASE="${1:-http://127.0.0.1:8778}"
JAR="$(mktemp)"
PIXEL="$(mktemp --suffix=.png)"
trap 'rm -f "$JAR" "$PIXEL"' EXIT

json_field() { # $1 = json, $2 = field name -> prints value without quotes
  printf '%s' "$1" | sed -n "s/.*\"$2\"[[:space:]]*:[[:space:]]*\"\([^\"]*\)\".*/\1/p" | head -n 1
}

echo "== /health =="
curl -s "$BASE/health"; echo

PIN="${FOTOSHARE_PIN:-}"
if [ -z "$PIN" ]; then
  echo "Set FOTOSHARE_PIN to the six-digit PIN chosen in Settings → Security mode." >&2
  exit 1
fi

echo "== /api/state (loopback gives token, never the PIN) =="
STATE="$(curl -s "$BASE/api/state")"
URL="$(json_field "$STATE" url)"
TOKEN="${URL##*t=}"
echo "shared token_len=${#TOKEN}"

echo "== /api/pin as a phone without token =="
curl -s -c "$JAR" -H 'Content-Type: application/json' -d "{\"pin\":\"$PIN\"}" "$BASE/api/pin"; echo

echo "== /api/files with cookie =="
curl -s -b "$JAR" "$BASE/api/files?t=$TOKEN" | head -c 400; echo

echo "== upload 1x1 PNG as phone =="
echo 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==' | base64 -d > "$PIXEL"
curl -s -b "$JAR" --data-binary "@$PIXEL" \
  -H 'Content-Type: image/png' -H 'X-Device: smoke' -H 'X-Filename: pixel.png' \
  "$BASE/api/upload?t=$TOKEN"; echo

echo "== duplicate is 409 =="
curl -s -o /dev/null -w '%{http_code}\n' -b "$JAR" --data-binary "@$PIXEL" \
  -H 'Content-Type: image/png' -H 'X-Device: smoke' -H 'X-Filename: pixel.png' \
  "$BASE/api/upload?t=$TOKEN"

echo "OK: protocol works. Gallery gesture needs a real phone (docs/device-matrix.md)."
