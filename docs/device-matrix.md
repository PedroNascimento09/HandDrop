# Device matrix

What has actually been tried, on real hardware. A row is added only after someone
ran the steps below on that device; adding one is a useful contribution.

## How to test

1. Run `./handdrop -lan` on the computer.
2. Open the desktop window and drop a photo, a PDF and a ZIP.
3. Scan the code with the phone: save the photo to the gallery, open the PDF
   with **Open**, and save the ZIP into Files/Downloads.
4. Open **Home → Send to your phone** and send a photo and a document back.
5. On the receive success page, open `/phone` and send another file without a QR; the PC should ask about the clipboard.
6. Note anything that took more than a couple of seconds or needed explaining.

## Results

| Device | OS version | Browser | PC to phone | Phone to PC | Save to gallery | Notes |
|---|---|---|---|---|---|---|
| Windows 11 desktop | 24H2 | Chrome 141 | yes | yes | n/a | development machine |
| Windows 11 desktop | 24H2 | Edge 141 | yes | yes | n/a | |

Phones are absent from the table because no phone has been connected to the
machine that builds this project. The HTTP side of the phone flow is exercised by
`internal/server/server_test.go`, which replays the requests a phone makes.

## Automated browser coverage

CI runs the Playwright suite on every push against Chromium, Firefox and WebKit
(the engine behind iPhone Safari), plus a Pixel 7 phone profile (390 px wide,
touch). It covers the drop page, the receive page, the linked phone page, the
history filter, language switching including Arabic RTL, the note composer, the
pause line and the photo/video viewer. These are emulated engines, not physical
phones: they catch layout, JavaScript and service-worker problems early, but
they do not replace a real device row in the table above.

## Known behaviours

- A batch titles itself by composition ("3 videos", "1 photo · 2 documents").
  A video or an audio file plays in the stage, a document shows a card with its
  type and size, and a photo is shown at full size. **See all** lists every
  file with a thumbnail for photos; **Open** reads a PDF or text in the phone's
  viewer, and **Save** puts any file in Files or Downloads. Where the browser
  allows it, **Save all at once** hands the whole batch to the share sheet.
- A document keeps the name it was sent with; a photo keeps the time-ordered
  name the gallery flow has always produced. Both keep their extension.
- On iPhone, a downloaded file goes to Files unless the page shows the image
  inline. The drop page shows one original at a time, so a long press always
  offers Save to Photos for a photo.
- Android 1 photo has a **Save to Gallery** button that downloads the original
  in one tap. For 2–4 there is a **Save to Gallery** link under each inline
  photo; **Download image** on a long press remains a fallback. The media index
  adds each download to the gallery.
- 5–12 photos use a guided carousel with one original at a time and a
  **Photo N of M** counter. 13+ use one ZIP and show the three-step
  Files/Extract guide for the current system.
- Above 24 MB of originals, the manual gallery shows one photo at a time so a
  phone browser does not keep four full-size decodes in memory. The carousel
  preloads only the next original and only within that budget.
- Android adds downloaded images to the gallery through the media index, which
  can take a few seconds. A ZIP still goes to Files/Downloads first and needs
  extraction.

## Still needs real hardware

- iPhone: HEIC original shown inline → press and hold → Save to Photos.
- Android: Chrome and Samsung Internet long-press menu wording, the one-tap
  **Save to Gallery** path, and gallery indexing.
- Carousel 5–12: Previous/Next on a real phone, including whether the current
  photo or the next one is the one saved after a tap.
- ZIP guide 13+: follow the three steps in iOS Files and Android Files by
  Google, then confirm EXIF dates survive. The archive stores the original
  bytes, so the server side is covered; the extraction app is the remaining
  variable.
- Networks with client isolation (hotels, airports, some universities) block
  every local transfer tool. This is the network, not the app.
