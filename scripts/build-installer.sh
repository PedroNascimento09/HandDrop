#!/usr/bin/env bash
# Builds the single Windows setup program for every supported architecture.
# Both the Intel/AMD (x64) and the ARM64 build are compiled first and packaged
# into one Inno Setup file; Setup installs the build that matches the PC.
#
#   scripts/build-installer.sh 0.1.6
#
# ISCC.exe is found on PATH or in the usual per-machine/per-user Inno Setup 6
# folder; scripts/ci can install it with "choco install innosetup".
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

version="${1:?usage: $0 <version>}"
# Official releases set HANDDROP_CHANNEL=release. Anything else is a local
# build: the app warns, turns its updater off, and the installer drops a
# marker so a later release installer asks before replacing it.
channel="${HANDDROP_CHANNEL:-local}"
local=1
if [ "$channel" = "release" ]; then
  local=0
fi

iscc="${ISCC:-}"
if [ -z "$iscc" ]; then
  for candidate in \
    "C:/Program Files (x86)/Inno Setup 6/ISCC.exe" \
    "C:/Program Files/Inno Setup 6/ISCC.exe" \
    "$LOCALAPPDATA/Programs/Inno Setup 6/ISCC.exe"; do
    if [ -x "$candidate" ] || [ -f "$candidate" ]; then
      iscc="$candidate"
      break
    fi
  done
fi
if [ -z "$iscc" ] || [ ! -f "$iscc" ]; then
  echo "ISCC.exe not found; install Inno Setup 6 or set ISCC" >&2
  exit 1
fi

mkdir -p dist
# The tray and both global hotkeys are plain Windows code in internal/native,
# not an optional build tag: this is the same app the archives carry.
for arch in amd64 arm64; do
  GOOS=windows GOARCH="$arch" CGO_ENABLED=0 \
    go build -trimpath \
    -ldflags "-s -w -H=windowsgui -X github.com/PedroNascimento09/handdrop/internal/version.Version=${version} -X github.com/PedroNascimento09/handdrop/internal/version.Channel=${channel}" \
    -o "dist/handdrop_windows_${arch}.exe" ./cmd/handdrop
  # Sign the payload before Inno packages it, so the installed handdrop.exe is
  # signed too, not only the setup program. Without a configured certificate
  # the helper prints a note and the local build continues unsigned.
  bash scripts/sign-windows.sh "dist/handdrop_windows_${arch}.exe"
done

payload_x64="$(cygpath -wa "dist/handdrop_windows_amd64.exe" 2>/dev/null || echo "$root/dist/handdrop_windows_amd64.exe")"
payload_arm64="$(cygpath -wa "dist/handdrop_windows_arm64.exe" 2>/dev/null || echo "$root/dist/handdrop_windows_arm64.exe")"
MSYS2_ARG_CONV_EXCL='*' "$iscc" "/DAppVersion=${version}" "/DLocal=${local}" \
  "/DPayloadX64=${payload_x64}" "/DPayloadArm64=${payload_arm64}" \
  packaging/windows/handdrop.iss

rm -f "dist/handdrop_windows_amd64.exe" "dist/handdrop_windows_arm64.exe"

setup="dist/handdrop-setup_${version}_windows.exe"
# The setup program is what people download, so it needs its own signature.
bash scripts/sign-windows.sh "$setup"
echo "$setup"
