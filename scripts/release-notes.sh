#!/usr/bin/env bash
# Writes the CHANGELOG section for one version to stdout. The release workflow
# uses it so a version has a single source for its notes: the entry written
# when the change landed, not a second file kept in sync by hand.
#
# Usage: scripts/release-notes.sh 0.1.4
set -euo pipefail

version="${1:?usage: release-notes.sh <version>}"
version="${version#v}"

notes="$(awk -v v="$version" '
  $0 ~ "^## \\[" v "\\]" { found = 1; next }
  found && /^## \[/ { exit }
  found { print }
' CHANGELOG.md)"

if [ -z "$(printf '%s' "$notes" | tr -d '[:space:]')" ]; then
  echo "release-notes: no section for $version in CHANGELOG.md" >&2
  exit 1
fi

printf '%s\n' "$notes"
