#!/usr/bin/env bash
# Regenerates the real 2x captures used by the README cards and the demo GIF:
# desktop states from the real window code, phone pages from a real server.
set -euo pipefail

cd "$(dirname "$0")/.."
TMP="$(mktemp -d "${TMPDIR:-/tmp}/handdrop-marketing-capture-XXXXXX")"
TMPW="$(cygpath -m "$TMP" 2>/dev/null || echo "$TMP")"
SERVER_PID=""
cleanup() {
  if [ -n "$SERVER_PID" ]; then
    kill "$SERVER_PID" 2>/dev/null || true
  fi
  rm -rf "$TMP"
}
trap cleanup EXIT

mkdir -p "$TMP/received" "$TMP/drop"
cat > "$TMP/config.json" <<EOF
{"port":8799,"device_name":"STUDIO","destination":"$TMPW/drop","receive_folder":"$TMPW/received","theme":"light","language":"en"}
EOF

go test ./internal/appui -tags proofs -run TestMarketingScreenshots -count=1

HANDDROP_CONFIG="$TMP/config.json" go run ./cmd/handdrop -port 8799 -announce=false -dir "$TMPW/received" >"$TMP/server.log" 2>&1 &
SERVER_PID=$!
ready=""
for _ in $(seq 1 120); do
  if curl -sf http://127.0.0.1:8799/health >/dev/null 2>&1; then
    ready="yes"
    break
  fi
  sleep 0.5
done
if [ -z "$ready" ]; then
  echo "server did not start" >&2
  cat "$TMP/server.log" >&2 || true
  exit 1
fi

node tools/marketing/capture-phone.js http://127.0.0.1:8799
