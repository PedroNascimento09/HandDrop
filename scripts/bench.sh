#!/usr/bin/env bash
# Runs the transfer benchmarks used in docs/performance.md. One command, no
# external tools beyond Go: it prints wall time, MB/s and the old/new pairs for
# staged storage, drop ZIP, progress downloads, 4 MiB phone chunks and Beam.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

echo "== Storage: staged save (32 MiB) =="
go test ./internal/storage -run '^$' -bench 'BenchmarkSaveStaged' -benchtime=3x -count=3

echo
echo "== Server: ZIP, progress, phone chunks, Beam =="
go test ./internal/server -run '^$' -bench 'BenchmarkDropZip|BenchmarkDropProgress|BenchmarkPhoneChunk|BenchmarkBeamTwoFiles' -benchtime=3x -count=3
