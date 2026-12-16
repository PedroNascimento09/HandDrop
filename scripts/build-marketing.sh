#!/usr/bin/env bash
# Renders the marketing cards in tools/marketing/ to docs/marketing/*.png
# with headless Chrome or Edge. Same sources, same pixels, every time.
# Every card renders at 2x so text and edges stay sharp on 4K screens.
set -euo pipefail

cd "$(dirname "$0")/.."
ROOT="$(pwd -W 2>/dev/null || pwd)"

BROWSER="${MARKETING_BROWSER:-}"
if [ -z "$BROWSER" ]; then
  for candidate in \
    "/c/Program Files/Google/Chrome/Application/chrome.exe" \
    "/c/Program Files (x86)/Microsoft/Edge/Application/msedge.exe" \
    "/c/Program Files/Microsoft/Edge/Application/msedge.exe" \
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" \
    "$(command -v google-chrome 2>/dev/null || true)" \
    "$(command -v chromium 2>/dev/null || true)"; do
    if [ -n "$candidate" ] && [ -x "$candidate" ]; then
      BROWSER="$candidate"
      break
    fi
  done
fi
if [ -z "$BROWSER" ]; then
  echo "No Chrome or Edge found. Set MARKETING_BROWSER to a browser binary." >&2
  exit 1
fi

PROFILE="$(mktemp -d "${TMPDIR:-/tmp}/handdrop-marketing-XXXXXX")"
trap 'rm -rf "$PROFILE"' EXIT
mkdir -p docs/marketing

render() {
  local name="$1" width="$2" height="$3"
  local out="$ROOT/docs/marketing/$name.png"
  rm -f "$out"
  "$BROWSER" \
    --headless=new \
    --disable-gpu \
    --hide-scrollbars \
    --no-first-run \
    --no-default-browser-check \
    --disable-extensions \
    --allow-file-access-from-files \
    --force-device-scale-factor=2 \
    --user-data-dir="$PROFILE" \
    --window-size="$width,$height" \
    --virtual-time-budget=2000 \
    --screenshot="$out" \
    "file:///$ROOT/tools/marketing/$name.html" >/dev/null 2>&1
  if [ ! -s "$out" ]; then
    echo "failed to render $name" >&2
    exit 1
  fi
  echo "docs/marketing/$name.png"
}

render hero 1600 900
render privacy 1600 760
render flow-phone 1200 700
render flow-beam 1200 700
render flow-offline 1200 700
render og 1280 640
