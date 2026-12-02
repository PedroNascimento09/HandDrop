# Saving photos on the phone — design and decisions

> **Historical design note.** Current behavior and guarantees are in
> [README.md](../README.md) and [SECURITY.md](../SECURITY.md). Where this
> document disagrees, those documents win.

> This is the design and decision record. The **Current state** section
> separates what is already implemented from what still depends on real
> hardware or on a deployment decision. Date: 2026-11-28.
>
> The original plan carried a second, Portuguese wording for every phone
> label. That wording was never implemented: the app ships in English only,
> and this document now records the English copy it actually uses.

## 1. The promise

A person points the camera at the QR code, opens a page in the browser, and
gets the photos into the phone's gallery without installing an app, without an
account and without sending anything to the cloud.

HandDrop is a local binary on the PC. The QR code points at the PC's private
IP on the same Wi-Fi. There is no server to maintain, certificate to renew,
telemetry or usage limit.

## 2. The constraint that rules everything

**A web page cannot write directly into the gallery.**

There is no API, permission or trick that lets an HTTP page write into the
camera roll. The interface's job is to shorten the native gesture that already
exists:

| System | Gesture | What appears |
|---|---|---|
| iPhone | Long press on an inline image | **Save to Photos** |
| Android | Long press on an inline image | **Download image** |
| Android | One tap on `<a download>` | File in Downloads; the gallery indexes it in 1–2 seconds |
| iPhone | One tap on `<a download>` | File in **Files**; it does **not** reach Photos |
| Both, with HTTPS | Native share sheet | Photos / Gallery / Save images |

Direct consequences:

- On iPhone, a "Save to Gallery" button that downloads is a trap: it goes to
  Files. For the camera roll, the image must be **inline** and the gesture
  must be a long press.
- On Android, `<a download>` works: the file goes to Downloads and the media
  index adds it to the gallery. No long press is needed.
- The image's `Content-Disposition` must be `inline`; `attachment` sends it
  to Files on iPhone.
- The browser must receive a real, original image. A preview is only safe when
  there is an explicit step to open or download the original.

## 3. Flow by photo count

### 1 photo

**iPhone**

- Show the photo at full size, inline, in a frame that does not get in the way
  of the press.
- Instruction above or below:
  - **Press and hold the photo → Save to Photos**
- Do not show a main download button; it would only lead to Files.

**Android**

- Show the photo at full size and one large button:
  - **Save to Gallery**
- The button is an `<a download>` for the original. The file lands in
  Downloads and the gallery indexes it in 1–2 seconds.
- Keep a long press on the image working as a fallback.

### 2 to 4 photos

**Goal:** the same inline grid on both systems, with the action adapted.

- A grid of the **2–4 original images**, not thumbnails that a long press
  would save instead of the original.
- Text: **Press and hold each photo to save it to your gallery**.
- iPhone: long press each image → **Save to Photos**.
- Android: a **Save to Gallery** button under each photo (one tap downloads
  the original); the long press keeps working as an alternative.
- Under the grid, one quiet link: **Or download all as one .zip**.
- The ZIP is the fast exit, not the main road to the gallery.

### 5 to 12 photos — guided carousel (one at a time)

The ZIP is the biggest drop-off point for ordinary people: many do not know
how to open Files, extract a ZIP, select everything and save. For small
batches, the main road should be a carousel.

```
┌──────────────────────────┐
│        Photo 1 of 8      │
│  ┌────────────────────┐  │
│  │                    │  │
│  │   original image   │  │
│  │                    │  │
│  └────────────────────┘  │
│                          │
│  [ Save to Gallery ]     │  ← Android
│  Press and hold…         │  ← iPhone
│                          │
│  [ ← Previous ] [ Next → ] │
│                          │
│  Or download all (.zip)  │
└──────────────────────────┘
```

- Only one original image on screen at a time.
- Counter always visible: **Photo 1 of 8**.
- Advance with **Next →**; a swipe is optional but desirable.
- iPhone: long press the current photo → **Save to Photos**.
- Android: a **Save to Gallery** button under the current photo; one tap.
- Preload only the next image, never all eight.
- The person feels real progress: 1/8, 2/8, 3/8…
- The ZIP stays available as an escape, but it is not the main button.
- For 5–12 photos the carousel should be the default; from 13 up the
  default becomes the ZIP. The exact cut-off is a product decision, not a
  technical constant.

### 13+ photos (or 15+/30+/40+) — ZIP with a guided follow-up

Saving 30 or 50 photos one at a time is exhausting. The ZIP is mandatory,
but it cannot end on a generic "Download ready". The page switches to a
three-step visual guide, adapted to the system.

**iPhone**

1. Tap the download arrow in the Safari bar (or open the **Files** app).
2. Tap the `handdrop-N-photos.zip` file to open the folder.
3. Select the photos → **Share** → **Save Images**.

Explicit warning: on iPhone the ZIP goes to Files and **not** to the camera
roll without these steps.

**Android**

1. Open the transfer-complete notification (or the **Files** app).
2. Tap **Extract** on the `handdrop-N-photos.zip` file.
3. The extracted photos appear in the gallery.

The guide must appear immediately after the download is prepared, never
hidden behind a link. The retry button stays visible.

### Choice rule

For 5+ photos, always show both exits, with different weights:

- **5–12:** primary **Save to Gallery (one at a time)**; alternative
  **Download all (.zip)**.
- **13+:** primary **Download N photos (.zip)**; the carousel may stay
  available as a secondary option.
- Never hide the ZIP, and never force Files when the carousel solves the
  problem in seconds.

## 3b. Everything that is not a photo

The same stage serves a document: the file's extension stands in for the
picture, **Open** reads a PDF or plain text in the browser, and **Save** goes
through the share sheet to Files (iOS) or Downloads (Android). A mixed batch
titles itself by composition and lists every file behind **See all**; the
choice rule above still applies, so a batch above twelve is one ZIP.

## 4. Copy and honesty

- The system menu on iPhone says **Save to Photos**; do not promise "Save to
  Gallery" for a download button.
- On Android the long-press menu may say **Download image** or **Save image**,
  depending on Chrome or Samsung Internet. The copy has to accept both.
- **Never** say "Saved" before the system confirms. Use:
  - **Download ready** once the file has been prepared;
  - **Shared** only after `navigator.share` resolves;
  - **One last step** when the originals are on screen for the manual
    gesture;
  - an explicit error when nothing was prepared.
- A download that has started is not proof that the file was written.
  "Ready" is more honest than "started".

## 5. Memory and previews

A grid of four 15 MB photos can make Safari reload the page for running out
of memory. But using `?preview=1` in the grid has a problem: the long press
saves **what is on screen**, meaning the thumbnail, not the original.

Decisions:

- **Never** use a preview alone as the image the person will save with a long
  press. If a preview is needed, there must be an explicit **Open original**
  or **Download original** step.
- Preferred approach: inline originals for 1–4 photos, with a memory cap.
  Above **24 MB** in total, replace the grid with a viewer that shows **one
  image at a time**, with a warning and Previous/Next. On advance, clear the
  previous image's `src` so the browser can release the decode.
- `loading="lazy"` helps but does not guarantee memory: a vertical list ends
  up loading everything that was visited. The carousel is more predictable.
- The 5–12 carousel preloads **only the next image**, and only while the
  whole batch fits in 24 MB. Above that limit it preloads nothing and clears
  the previous image's `src` on every step.
- For Android with a per-photo button, the button downloads the original
  directly; the grid may use previews without losing quality, as long as the
  button is the main path.
- HEIC: iPhone opens the original; Chrome and Samsung Internet may not show
  it inline. In that case, show a JPEG preview with a warning and a
  **Download original** button; do not pretend the preview is the original.
- The server already stores the original bytes and the ZIP uses the *store*
  method. EXIF and metadata survive the archive; the extraction app is the
  remaining variable.

## 6. "Turbo mode" with HTTPS (optional)

Keep the check:

```js
if (window.isSecureContext && navigator.canShare({ files })) {
  // native share sheet: one tap to the gallery
}
```

- HTTPS is not required for the app to work.
- HandDrop does not support reverse proxies: any `Forwarded`,
  `X-Forwarded-For` or `X-Real-IP` header makes the request stop counting
  as local and the local routes refuse it. To get a secure context, use a
  private overlay network (Tailscale, for example) that preserves the source
  address, not a proxy that rewrites those headers.
- The share decision has to be taken **after** obtaining the files and
  confirming `canShare({files})`; never announce a share before that.
- Without HTTPS, the HTTP path (inline + long press + ZIP) is the normal one.
- Do not add certificates, domains or accounts to the project. A public
  domain pointing at a private IP only makes sense with its own DNS and
  certificate; that is a deployment option, not a requirement.

## 7. Session and token

Goal: every run of the program generates a new random code; the QR points at
the local PC; nothing depends on an external service.

A point to decide (the current code and the original idea disagree):

- The current code uses drop links that last **5 minutes**
  (`drop_minutes`), which is a safety measure and keeps eternal links out of
  the browser history.
- The idea "the QR never expires" should be read as **it does not expire
  through a subscription or the cloud**, not necessarily as "the link stays
  valid forever".
- If a link is wanted that is stable while the program is open, the session
  (`/` or `/phone`) has to be separated from the disposable drop
  (`/d/<token>`). Do not raise the drop TTL without thinking about who
  holds the link.
- Closing the program must kill the session and the temporary files.

## 8. Phone → PC

The reverse path must be just as simple:

- One single large button: **Choose photos or videos to send to the PC**.
- `<input type="file" multiple accept="image/*,video/*">`.
- Streaming straight into a `HandDrop` folder in Downloads/Desktop; never
  load the whole batch into memory.
- The PC shows **Save** / **Discard** and the destination chooses the
  folder.
- The `/phone` page allows a second send without a new QR, once the phone has
  been linked once.

## 9. Current state of the code

Already implemented:

- **iPhone, 1 photo:** inline original image, **Show photo** button and the
  long-press instruction → **Save to Photos**; **Download photo instead** as
  the secondary exit.
- **Android, 1 photo:** large **Save to Gallery** button (one tap downloads
  the original), with the original inline on screen and the long press as an
  alternative.
- **iOS and Android, 2–4 images:** a grid of inline **originals**. On iOS the
  path is the long press; on Android there is a **Save to Gallery** button
  under each photo. The secondary **Download all (.zip)** button stays
  available.
- **5–12 images:** a guided carousel with one original at a time, a
  **Photo N of M** counter, Previous/Next, preloading only the next one and
  a secondary ZIP button. On Android, **Save to Gallery** under the current
  photo; on iOS, the long-press instruction.
- **13+ images:** a single ZIP by default and, right after the download, a
  three-step guide adapted to iPhone (Safari/Files → Share → Save Images)
  and Android (Files → Extract → gallery), with the real file name and the
  retry visible.
- Above **24 MB:** a viewer with one image at a time, with a warning and
  Previous/Next, even inside the 2–4 grid. The images remain the originals.
- ZIP generated in the browser for small batches, with CRC32 and the *store*
  method; fallback to the server's `/zip`; large batches use the server.
- `canShare({files})` evaluated **after** obtaining the files and before
  announcing a share; fallback to the ZIP. Without HTTPS, the normal path is
  inline + long press/button + ZIP.
- Honest result: **Download ready**, **Shared**, **One last step** or an
  error; retry link. The app never says "Saved" before the system confirms.
- **Updated tests:** 251 checks in Chromium, Firefox and WebKit (with Android
  and iOS user agents), including 1/3/5/12/13 photos, per-photo buttons,
  carousel, 13+ guide, ZIP, share and the 2 × 13 MB memory case — all green.
  The seven new states were measured in 70 combinations (5 widths × 2 themes)
  without overflow, clipping, small targets or cropped images. The full
  1,182-measurement audit predates this change.

Not implemented yet / still to decide:

- Testing on real iPhone and Android hardware: HEIC, the "Save to Photos" /
  "Download image" menu, extracting the ZIP and EXIF preservation.
- HTTPS over a private overlay network for the share sheet's "turbo mode"; a
  TLS reverse proxy is not supported. The HTTP path is the normal one and
  needs no domain or certificate.
- Deciding whether the drop link should be stable while the program is open.
  Today the QR/drop expires after 5 minutes (`drop_minutes`) and an already
  open page gets a grace window; raising the TTL without separating the
  session from the drop is not free.
- A carousel as a secondary option for 13+ (the guided ZIP is the current
  path); it is not needed to meet the design, but it can be evaluated on
  real hardware.

## 10. Hardware checklist

When there is a real iPhone and a real Android phone:

1. **iPhone, HEIC:** open the link, see the original inline, long press →
   **Save to Photos**, confirm the photo appears in the camera roll with its
   original orientation and date.
2. **iPhone, 5–12 photos:** walk the carousel with Previous/Next, save one
   original with a long press and confirm the counter and the current photo
   change together; then try **Download all (.zip)**.
3. **iPhone, 13+ photos:** download the ZIP, follow the three-step guide in
   Safari/Files, select → Share → Save Images and confirm EXIF.
4. **Android, Chrome:** 1 photo with **Save to Gallery**; confirm Downloads
   and gallery indexing within 1–2 seconds.
5. **Android, Samsung Internet:** 2–4 photos, the per-photo button and the
   long press; confirm the menu wording and the indexing.
6. **Android, 5–12 photos:** the current photo's **Save to Gallery** button,
   Next, and confirm each download saves the right photo.
7. **Android, 13+ photos:** open in Files by Google, extract following the
   guide and confirm EXIF and indexing.
8. **Failures:** block the download, cancel the share sheet, drop the Wi-Fi
   halfway through the ZIP; confirm the final message does not lie.

## 11. Non-goals

- No central server, account, telemetry or cloud.
- Not requiring HTTPS for the normal flow.
- Not promising automatic saving to the gallery.
- Not using a ZIP as the only path for 5–12 photos when the carousel solves
  it.
- Not showing previews as if they were the originals the person will save.
