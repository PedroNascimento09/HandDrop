#!/usr/bin/env bash
# Builds the Windows installer for one architecture. The app is compiled first
# and then packaged by Inno Setup, so what people install is exactly the binary
# that was just built.
#
#   scripts/build-installer.sh 0.1.2.1 amd64
#
# ISCC.exe is found on PATH or in the usual per-machine/per-user Inno Setup 6
# folder; scripts/ci can install it with "choco install innosetup".
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

version="${1:?usage: $0 <version> <arch>}"
arch="${2:?usage: $0 <version> <arch>}"
case "$arch" in
  amd64) inno_arch="x64compatible" ;;
  arm64) inno_arch="arm64" ;;
  *) echo "unknown architecture $arch" >&2; exit 1 ;;
esac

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
# The native tag is what gives the installed app its tray icon and the two
# global hotkeys. Building the installer without it shipped a window with no
# Ctrl+Shift+V, so the gesture the README promises was missing in the download.
GOOS=windows GOARCH="$arch" CGO_ENABLED=0 \
  go build -tags native -trimpath \
  -ldflags "-s -w -H=windowsgui -X github.com/PedroNascimento09/handdrop/internal/version.Version=${version}" \
  -o "dist/handdrop_windows_${arch}.exe" ./cmd/handdrop

# Sign the payload before Inno packages it, so the installed handdrop.exe is
# signed too, not only the setup program. Without a configured certificate the
# helper prints a note and the local build continues unsigned.
bash scripts/sign-windows.sh "dist/handdrop_windows_${arch}.exe"

MSYS2_ARG_CONV_EXCL='*' "$iscc" "/DAppVersion=${version}" "/DArch=${inno_arch}" "/DGoArch=${arch}" \
  "/DPayload=$(cygpath -wa "dist/handdrop_windows_${arch}.exe" 2>/dev/null || echo "$root/dist/handdrop_windows_${arch}.exe")" \
  packaging/windows/handdrop.iss

rm -f "dist/handdrop_windows_${arch}.exe"

# The setup program is what people download, so it needs its own signature.
bash scripts/sign-windows.sh "dist/handdrop-setup_${version}_windows_${arch}.exe"
echo "dist/handdrop-setup_${version}_windows_${arch}.exe"
