# Performance benchmarks

The transfer path has benchmarks that run on the local machine with one
command, using only Go:

```bash
bash scripts/bench.sh
```

The script runs `go test` benchmarks with `-benchtime=3x -count=3` and prints
the raw wall time, throughput and progress-write counts. The tables below are
the medians of the three runs on the development PC on 17 December 2026:

- CPU: AMD Ryzen 5 3600 (6 cores, 12 threads)
- OS: Windows, amd64
- Go: 1.26.0

Throughput is fixed by `b.SetBytes` in each benchmark. Absolute numbers depend
on the disk, CPU and Wi-Fi; compare the before and after columns from the same
run on your own machine. Real Wi-Fi speeds also include radio time and are
lower than the loopback benchmarks for Beam and phone chunks.

## Results

| Transfer path | Before | After | Change |
|---|---:|---:|---:|
| Staged save, 32 MiB | 87.6 ms · 383 MB/s | 29.6 ms · 1,132 MB/s | **2.95× faster** |
| Phone chunks, 32 MiB, 1 MiB → 4 MiB | 216.5 ms · 155 MB/s | 103.2 ms · 325 MB/s | **2.10× faster** |
| Beam, two 16 MiB files, serial → parallel | 81.6 ms · 411 MB/s | 54.7 ms · 614 MB/s | **1.49× faster** |
| Drop ZIP, 64 MiB | 197.7 ms · 339 MB/s | 104.0 ms · 645 MB/s | **1.90× faster** |
| Progress download, 64 MiB | 17.9 ms · 3,746 MB/s · 2,048 writes | 12.6 ms · 5,321 MB/s · 256 writes | **1.42× faster, 8× fewer writes** |

Each benchmark measures an old and a new path with the same payload:

- **Staged save** (`BenchmarkSaveStagedOldPath` / `BenchmarkSaveStagedNewPath`):
  the old commit opened the staged copy, hashed it and wrote a full second
  copy into the destination before syncing and renaming. The new commit hashes
  the staged file and renames it, or copies it once when the drives differ.
- **Phone chunks** (`BenchmarkPhoneChunkOld1MiB` / `BenchmarkPhoneChunkNew4MiB`):
  the linked phone used to send 1 MiB chunks; it now sends 4 MiB chunks through
  the real `/api/phone/chunk` endpoint. This measures the chunk-size change end
  to end. The commit-copy saving is measured separately in the staged-save row.
  The older server also buffered a chunk with `io.ReadAll`; the chunk handler
  now streams each block to the staged file with a 128 KiB buffer and resets a
  partial block on a cut or oversized body.
- **Beam** (`BenchmarkBeamTwoFilesOldSerial` / `BenchmarkBeamTwoFilesNewParallel`):
  the sender used to finish one file before starting the next; it now sends two
  files at once with the same encrypted frames and resume checkpoints. Buffers
  for the 1 MiB encryption/decryption frames are reused per file part instead
  of allocated for every frame.
- **Drop ZIP** (`BenchmarkDropZipOld` / `BenchmarkDropZipNew`): the old archive
  copied in 32 KiB blocks and synced the temporary archive before serving it;
  the new archive copies in 256 KiB blocks through a reusable buffer and skips
  the disk flush because the archive is cached temporary data.
- **Progress download** (`BenchmarkDropProgressOld` / `BenchmarkDropProgressNew`):
  the old progress writer fell back to the standard 32 KiB copy path; the new
  writer implements `ReadFrom` with a pooled 256 KiB buffer and records progress
  every 128 KiB. The 64 MiB response is byte-for-byte the same.

The phone page also resumes an interrupted file after a page reload: it keeps
the upload id and last confirmed offset in `localStorage` for 30 minutes and
sends two files at a time while showing each active file's percentage. Those
browser-side changes are covered by the upload protocol tests and the phone
page syntax checks.

## Window, state poll and startup

Measured on the same machine on 17 December 2026:

| Path | Before | After | Change |
|---|---:|---:|---:|
| Server package init (`GODEBUG=inittrace=1`) | 64 ms | under 1 ms | registry MIME read removed |
| `/api/state` poll, 2000 received files (304) | 2.86 ms · 977 KB · 16,755 allocs | 1.16 ms · 749 KB · 1,760 allocs | **2.46× faster, 9.5× fewer allocs** |
| Window paint allocations per frame, 1000 rows (pending) | 5.84 MB | 4.23 MB | **28% less memory churn** |

- The mobile page assets are served with explicit content types instead of
  `http.FileServer`, which read the Windows registry for MIME types on every
  start. `internal/server` init went from 64 ms to 0 ms; `runServe` reaches
  `Serve` in about 44 ms on this PC.
- The masthead hand is resized once per size instead of on every frame; the
  brand resize held about 25% of the paint profile samples before and is gone
  after. Rounded panels and the brand mark reuse scratch buffers from a pool.
- `receivedPayload` and `sharedPayload` use typed structs instead of one map
  per file, which cuts the state poll cost when the history is long.
- Phone chunks reuse one 128 KiB copy buffer instead of allocating it per
  request.

Run the window and state benchmarks with:

```bash
go test ./internal/appui -run '^$' -bench 'BenchmarkReceivedPaintScale' -benchtime=50x -benchmem
go test ./internal/server -run '^$' -bench 'BenchmarkPhoneChunkNew4MiB' -benchmem
```

## Photo tiles and text paint

Measured on the same machine on 17 December 2026:

| Path | Before | After | Change |
|---|---:|---:|---:|
| Warm a received 12 MP photo (`BenchmarkPreviewAndTile12MP` → `BenchmarkTileJPEG12MP`) | 441 ms · 39.7 MB | 255 ms · 18.8 MB | **1.73× faster, 53% less memory** |
| Paint 1000 received rows, 4 visible (`BenchmarkReceivedPaintScale`) | 15.87 ms/frame | 12.30 ms/frame | **22% less CPU** |
| Paint 2000 received rows, 4 visible | 14.56 ms/frame | 11.45 ms/frame | **21% less CPU** |

- The received list only needs the 320 px tile. `TileFor` now scales the
  original straight to that tile, and the 2048 px preview is built only when a
  photo is opened (`PreviewFor`). A batch no longer encodes a large JPEG per
  photo in the background. The preview still decodes once when it is needed.
- Window text caches its UTF-16 buffer instead of converting every label on
  every frame. The text colour and background mode are set only when they
  change on the surface DC, which removes one GDI call per label per frame.

Run these with:

```bash
go test ./internal/storage -run '^$' -bench 'BenchmarkTileJPEG12MP|BenchmarkPreviewAndTile12MP' -benchtime=3x -benchmem
go test ./internal/appui -run '^$' -bench 'BenchmarkReceivedPaintScale' -benchtime=20x
```

## Running one group

Run a single group directly with `go test` while iterating:

```bash
go test ./internal/storage -run '^$' -bench 'BenchmarkSaveStaged' -benchtime=3x -count=3
go test ./internal/server -run '^$' -bench 'BenchmarkPhoneChunk|BenchmarkBeamTwoFiles' -benchtime=3x -count=3
go test ./internal/server -run '^$' -bench 'BenchmarkDropZip|BenchmarkDropProgress' -benchtime=3x -count=3
```

The benchmarks live in `internal/storage/staged_bench_test.go`,
`internal/server/transfer_bench_test.go` and
`internal/server/phone_beam_bench_test.go`.
