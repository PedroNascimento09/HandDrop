#!/usr/bin/env bash
# Signs Windows executables with Authenticode and verifies the result.
#
#   scripts/sign-windows.sh dist/handdrop-setup_0.1.3_windows_amd64.exe
#
# Credentials, in order of preference:
#   SIGN_PFX           path to a .pfx file (local build)
#   SIGN_PFX_BASE64    the same file, base64 encoded (CI secret)
#   SIGN_THUMBPRINT    SHA-1 thumbprint of a certificate in the store
# plus SIGN_PFX_PASSWORD for the first two.
#
# Without credentials the script prints a note and exits 0, so a local beta
# build stays frictionless. Set REQUIRE_SIGNATURE=1 in a release job to turn
# that note into a failure.
set -euo pipefail

require="${REQUIRE_SIGNATURE:-0}"

signtool="${SIGNTOOL:-}"
if [ -z "$signtool" ]; then
  # Newest Windows SDK first. Read line by line: the install path has spaces.
  while IFS= read -r candidate; do
    if [ -f "$candidate" ]; then
      signtool="$candidate"
      break
    fi
  done < <(ls -d "C:/Program Files (x86)/Windows Kits/10/bin"/*/x64/signtool.exe 2>/dev/null | sort -V -r)
fi
if [ -z "$signtool" ] || [ ! -f "$signtool" ]; then
  echo "error: signtool.exe not found; install the Windows SDK or set SIGNTOOL" >&2
  exit 1
fi

args=(sign /fd sha256 /tr "${SIGN_TIMESTAMP_URL:-http://timestamp.digicert.com}" /td sha256)
pfx=""
cleanup() {
  if [ -n "$pfx" ]; then rm -f "$pfx"; fi
}
trap cleanup EXIT

if [ -n "${SIGN_PFX_BASE64:-}" ]; then
  pfx="$(mktemp "${TMPDIR:-/tmp}/handdrop-sign-XXXXXX.pfx")"
  printf '%s' "$SIGN_PFX_BASE64" | base64 -d >"$pfx"
  args+=(/f "$(cygpath -wa "$pfx")" /p "${SIGN_PFX_PASSWORD:?SIGN_PFX_PASSWORD is required with SIGN_PFX_BASE64}")
elif [ -n "${SIGN_PFX:-}" ]; then
  args+=(/f "$(cygpath -wa "$SIGN_PFX")" /p "${SIGN_PFX_PASSWORD:?SIGN_PFX_PASSWORD is required with SIGN_PFX}")
elif [ -n "${SIGN_THUMBPRINT:-}" ]; then
  args+=(/sha1 "$SIGN_THUMBPRINT")
else
  if [ "$require" = "1" ]; then
    echo "error: REQUIRE_SIGNATURE=1 but no signing credentials are set" >&2
    exit 1
  fi
  echo "note: no signing certificate configured; leaving $* unsigned" >&2
  exit 0
fi

for file in "$@"; do
  if [ ! -f "$file" ]; then
    echo "error: $file does not exist" >&2
    exit 1
  fi
  MSYS2_ARG_CONV_EXCL='*' "$signtool" "${args[@]}" "$(cygpath -wa "$file")"
done

# A signature that does not chain to a trusted root still warns the person
# downloading it, so a release must not pretend it is done. A self-signed test
# certificate is the one case where the warning is expected.
status=0
for file in "$@"; do
  if ! MSYS2_ARG_CONV_EXCL='*' "$signtool" verify /pa "$(cygpath -wa "$file")" >/dev/null 2>&1; then
    if [ "${ALLOW_UNTRUSTED_SIGNATURE:-0}" = "1" ]; then
      echo "warning: $file is signed but does not chain to a trusted root (ALLOW_UNTRUSTED_SIGNATURE=1)" >&2
    else
      echo "error: the signature on $file does not verify; a download would still warn" >&2
      status=1
    fi
  fi
done

if [ "$status" = "0" ]; then
  echo "signed and verified: $*"
fi
exit "$status"
