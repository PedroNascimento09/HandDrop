# Limits and quality

HandDrop keeps every original byte for byte. These are the boundaries around that promise.

## Batch limits

- **Up to 1,000 files per batch.** The server also caps the whole multipart request at **32 GiB** (34,359,738,368 bytes), including form overhead.
- The count is `MaxBatchFiles` and the byte limit is `MaxUploadBytes` in `internal/config/config.go`. A larger limit needs a code change and a rebuild, not a hidden client-only setting.
- Phone browsers have their own limits. iOS and Android can block multiple automatic downloads or the share sheet, and a single browser may run out of memory on a very large selection. That is a client limitation, not a server re-encode; HandDrop falls back to a ZIP or a button. See [device-matrix.md](device-matrix.md).

## Originals and previews

- **Originals are canonical.** Every upload is streamed to disk exactly as received: no resizing, no recompression and no metadata rewrite. A ZIP made here stores its entries; it does not   re-encode them. A 100 MP or 200 MP photo is limited by the 32 GiB batch and your disk, not by a preview transform.
- **Any file type keeps its name.** The extension the phone sent is preserved, so `report.docx` arrives as `report.docx` and an unknown `.obj` stays `.obj`; a name with no extension becomes `.bin`, and an active document (`.html`, `.svg`, `.js`) is stored inert. Serving never guesses: media can render, everything else is an attachment with `X-Content-Type-Options: nosniff`.
- **Open is not execute.** `?view=1` renders a PDF, plain text, an image, video or audio inline for reading; HTML, SVG, archives, Office documents and unknown bytes stay attachments.
- **Previews never replace originals.** JPEG, PNG, GIF and HEIC/HEIF previews are generated lazily in the app's temporary cache, never beside the original: a 2048 px JPEG for the viewer and a separate 320 px tile for the Received photos list. The list falls back to the large preview if a tile cannot be built, and a missing tile is never replaced by the original.
- **HEIC stays HEIC.** A HEIC photo also gets a full-resolution JPEG for the phone's display and gallery, so Android does not save the embedded thumbnail; the `.heic` original stays untouched. A conversion failure never replaces or deletes the original; the page falls back to a clear placeholder.
- **One photo is decoded at a time.** The drop page shows the original on screen and decodes only that one, so a twenty-photo batch costs the phone no more than a single photo. Above twelve photos the page hands over one ZIP instead, with a **Save them one at a time instead** link back to the stage; the archive is built on the phone up to 96 MB and served by the PC above that. A HEIC original is replaced by its full-resolution JPEG inside the archive, because a phone gallery cannot open HEIC.
- **The confirm grid decodes at tile size.** Before sending, the phone decodes each pick once at 256 px and crops it to the square instead of painting a full-resolution frame per tile: six 12 MP photos hold about 1.6 MB of bitmaps instead of 290 MB. The crop is the same one `object-fit: cover` produced, and a browser without scaled decoding falls back to the plain element.

## The window

- **Home is the first screen.** The five cards (**Send to your phone**, **To another PC**, **PC on another Wi-Fi**, **Phone on another Wi-Fi**, **From your phone**) open their own page, and the top bar keeps only **Home** and **Settings**. The Send page is for the phone only and draws its QR once files are added; PC and another-Wi-Fi pages carry their own steps. When a code or a request is already open, its card says **Continue where you left off**.
- Each card works from the keyboard: <kbd>Tab</kbd> or the arrow keys move the focus ring, <kbd>Enter</kbd> or <kbd>Space</kbd> opens the card, and <kbd>Esc</kbd> clears it.
- **The tutorial is optional for each code.** After a code appears, choose **Show tutorial** for a short illustrated guide that follows the batch, or **Not now**. The **?** button in the header brings the guide back until the code is replaced. The Receive guide explains the phone side.
- **Motion follows Windows.** With Settings → Accessibility → Visual effects → Animation effects off, cards and the tutorial settle on their first frame instead of animating.

## The Received files list

- Click a row or use <kbd>Up</kbd>/<kbd>Down</kbd> to move one row, <kbd>PageUp</kbd>/<kbd>PageDown</kbd> to move a page, and <kbd>Home</kbd>/<kbd>End</kbd> for the ends.
- The selected row always scrolls into view. <kbd>Enter</kbd> opens the selected file; <kbd>R</kbd> reveals it in its folder. Both call the same per-ID actions as the row buttons.
- Selection is tied to the file ID and clears when that file leaves the list.
- On a large batch the selected row is promoted first, then the visible rows and a four-row margin in the direction you are scrolling. A loading row shows a quiet shimmer (a stable failure mark if an attempt fails) and keeps its size and scroll position. A repeated request for a tile already decoding joins that one completion instead of starting another decode.
- `GET /api/diagnostics` exposes path-free queue, build, cache-hit, failure and coalescing counters for local troubleshooting.

## Preview cache

- Tiles and large previews are keyed by the cleaned source path plus its modification time and size, so replacing a file at the same path produces a new preview instead of a stale one.
- Every 32 preview writes, entries older than six hours are removed and the cache is capped at 1,200 files. Deleting a source cannot grow the cache without bound. The whole temporary preview directory is removed at shutdown.

## Timing

- A QR code lives for **five minutes** (`drop_minutes`), in both directions.
- An already-opened save or receive sheet gets a **two-hour quiet grace period** with no visible countdown. This prevents a slow gallery choice or a slow save from dying halfway through.
- A receive code is one use. A second upload gets `409 Conflict`.
- Phone-to-PC batches are staged first and reach the destination folder only after the PC's **Save**.

[Back to the README](../README.md)
