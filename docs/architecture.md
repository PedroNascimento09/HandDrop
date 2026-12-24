# Architecture

One process, one port, no dependencies beyond the Go standard library, a QR
encoder, an mDNS library and `golang.org/x/crypto` for the Access PIN hash.

The desktop window is native GDI, not a browser: `internal/appui` paints every
pane itself. The browser is only the phone's side of the hand-off.

```
                     ┌──────────────────────────────────────┐
   native            │            handdrop.exe             │
  window (PC)         │                                      │
  ┌───────────┐      │  ┌──────────────┐   ┌─────────────┐  │
  │  window   │◄─────┼─►│   server     │──►│   session   │  │
  └───────────┘      │  │  (net/http)  │   │ token, PIN  │  │
                     │  │              │   │ shared      │  │
  ┌───────────┐      │  │  middleware  │   │ received    │  │
  │  /        │◄─────┼─►│  localOnly   │   └──────┬──────┘  │
  │ (phone)   │      │  └──────┬───────┘          │         │
  └───────────┘      │         │                  │         │
                     │         ▼                  ▼         │
                     │  ┌──────────────┐   ┌─────────────┐  │
                     │  │  /qr.png     │   │   storage   │  │
                     │  │  qr encoder  │   │  streaming  │  │
                     │  └──────────────┘   │  sniffing   │  │
                     └──────────────────────┴─────────────┘
```

## Layers

| Package | Responsibility |
|---|---|
| `cmd/handdrop` | Flags, interface selection, listener, graceful shutdown, `doctor` |
| `internal/appui` | The native Windows window: layout, GDI painting, hotspots, drag and drop, dialogs |
| `internal/server` | Routes, headers, authorization, rate limiting, multipart streaming |
| `internal/session` | Token, salted Access PIN hash, sliding expiry, shared and received file lists |
| `internal/drops` | One 128-bit link per file batch, five minute TTL, claim, delivery acknowledgement and byte progress |
| `internal/inbox` | One-use receive codes the PC shows to ask a phone for files |
| `internal/pair` | Linked phones: hashed 32-byte tokens, sliding expiry, revocation |
| `internal/storage` | Streaming writes, preview thumbnails, magic byte detection, duplicate hashing |
| `internal/netif` | Chooses a private IPv4 address and ignores virtual adapters |
| `internal/hotspot` | Windows Mobile Hotspot lifecycle, random WPA2 credentials and the Wi-Fi QR payload |
| `internal/beam` | PC-to-PC offers in memory and hashed pairings in `beam.json`; see [PC to PC](pc-to-pc.md) |
| `internal/connection` | Transport-independent phases (`waiting`, `connected`, `transferring`, `ready`, `handoff`, `done`) |
| `internal/qr` | PNG encoding and the terminal ASCII code |
| `internal/imageconv` | HEIC to JPEG, container and EXIF orientation |
| `internal/trust` | Remembered devices, bound to the current session token |
| `internal/discovery` | mDNS announcement and browsing |
| `internal/native` | Windows tray, menu, two global hotkeys and the QR card |
| `internal/config` | JSON preferences in the user config directory |
| `internal/hotkey` | Shared parser and canonical spelling for recorded global shortcuts |
| `internal/pinauth` | PIN validation, scrypt hashing and verification |
| `internal/folderpicker` | The native Windows folder dialog |
| `internal/update` | GitHub release check, checksum-verified installer download and launch |
| `internal/localhttp` | The transport for loopback and paired-PC calls; accepts HandDrop's self-signed LAN certificate, never used for internet hosts |
| `internal/applog` | The rotating log file a double-clicked build writes for diagnosis |
| `internal/brand` | The hand mark and the icon, shared by window, tray and pages |
| `internal/version` | The single source of the displayed build number |

## Request flow

**Phone reads the QR.** The code contains `http://<ip>:<port>/?t=<token>`. The
mobile client exchanges that token at `GET /api/session?t=...` for an HttpOnly
`handdrop_session` cookie, keeps the token only in memory, and removes it from
the address bar so a screenshot of the page does not leak it. The query form
remains for compatibility; API requests use the cookie.

**Phone uploads.** `POST /api/upload` with the raw body and two headers: the
device name and the original filename. The session cookie selects the session.
The server streams the body to a temporary file while hashing it, inspects the
first sixteen bytes to decide the real extension, then renames it into place.

**Phone downloads.** `GET /api/files` returns the shared list with ready-made
URLs. `GET /f/{id}?preview=1` serves a generated JPEG thumbnail and
`GET /f/{id}` serves the original. A batch QR opens one file at a time: the
page shows the original on screen, Save hands that file to the phone and the
arrows move on. A mixed batch names its composition ("1 photo · 2 documents")
and lists every file in one sheet, so a photo goes to the gallery and a PDF to
Files without guessing. Above twelve files it is one ZIP instead — built in the
page up to 96 MB, served by `/d/{id}/zip` above that — and the page keeps a
link back to the one-at-a-time flow. `?view=1` renders a PDF, text, image,
video or audio inline for reading; everything else stays an attachment. The ZIP
carries the full-resolution JPEG for HEIC, because a phone gallery cannot open
HEIC.

**The desktop window.** It has two top tabs, **Home** and **Settings**, and
talks to loopback-only routes. Those routes also validate
`Host`/`Origin`/`Sec-Fetch-Site` and reject proxy-forwarded requests, so a page
from another origin cannot borrow the loopback address. **Send** posts the
whole selection to `/api/drop`, then shows `/d/<id>/qr.png`; **Receive** posts
to `/api/receive`, polls `/api/receive/<id>` and can cancel it. The PC page
posts to `/api/beam` and the another-Wi-Fi phone page drives the hotspot
routes. Settings saves `device_name` through `/api/settings`; mDNS advertises
only a neutral `HandDrop-<id>` instance and other HandDrop PCs resolve the
friendly name with `GET /api/peer`. `/api/state` feeds the compact arrivals strip and the settings drawer;
`/api/received/open` reveals the folder and `/api/logs/open` opens
`handdrop.log` beside `config.json`. A request from any other address gets
403, which is why the app window talks to `127.0.0.1`, not the LAN URL.

**A returning phone.** After a correct Access PIN the server sets two HttpOnly
cookies: `handdrop_session` for API authentication and `handdrop_device`, a
trusted-device cookie bound to the current session token. The next visit uses
the cookie instead of the Access PIN; a share reset or a PIN change rotates the
token and every remembered browser loses access at once. Trusted device records
are in memory and last only while HandDrop runs; a linked `/phone` browser has
its own persistent pairing cookie.

**One batch, one link.** The Windows tray or the Send tab posts the whole
selection to `POST /api/drop` over loopback. The server streams every part into
`<temp>/drops/<id>`, keeps a `drops.Drop` in memory, and answers with `/d/<id>`,
a count and `/d/<id>/qr.png`. The tray renders that URL as a QR with the
in-process encoder, so no link is ever shared between two batches. The phone
sees a compact save sheet: `/d/<id>/state` for the files and deadline,
`/d/<id>/photo?i=N` for each image (originals count towards progress; previews
do not), `/d/<id>/claim` when Save is tapped, `/d/<id>/done` when the page reaches
its save point, and `/d/<id>/discard` when it is refused. Closing the card calls
`DELETE /api/drop/<id>`, which drops the entry and removes the folder.

**The PIN gate.** With Security mode on, a drop or receive code is not enough by
itself. Opening the page calls `/d/<id>/scan` or `/r/<id>/scan` (state only,
never file names), which is what moves the PC from its QR to **QR code
scanned**. The phone posts the six-digit Access PIN to `/unlock`; each phone
gets a signed HttpOnly attempt cookie, and a wrong value counts against that
phone only. A client that keeps no cookie falls back to its source IP, so two
browsers behind one IP keep separate budgets while a cookieless client cannot
mint endless identities. The fifth wrong try gives that phone a two-minute 429
cooldown. A correct value adds that phone's device cookie to the
code's device set: any number of phones that know the PIN can join the same
drop or receive code, and one phone's failures never invalidate the PIN, lock
the code, or stop another phone. The PIN is never included in API responses,
logs, the QR, or the desktop DOM.

**A direct network.** On Windows, `POST /api/hotspot/start` asks
`internal/hotspot` to create a Mobile Hotspot through WinRT (via a hidden
PowerShell sidecar, because the WinRT async bridge is not part of Go). HandDrop
generates a fresh `HandDrop-XXXXXX` SSID and a 16-character password, waits for
Windows to expose the adapter, then pins the server's QR base URL to
`http://192.168.137.1:<port>`. `/api/state` carries the SSID/password for the
local join card and `GET /api/hotspot/wifi.png` draws the `WIFI:` QR; neither is
reachable from a phone page. `POST /api/hotspot/stop`, app shutdown, or a
detected external stop restores the last LAN URL. Requests from the hotspot
subnet are tagged `hotspot` in their drop/receive state, so the window says
**CONNECTED · HANDDROP HOTSPOT** instead of mislabelling them as LAN. Start does not answer until the direct address accepts a TCP connection, so a QR is never painted for an interface that is still coming up. A `HandDrop-*` network from a previous run is reported as stale: `Start` stops it before creating a fresh one, and `Stop` can take it down even though the current process does not own it.

**PC to PC (Beam).** Two HandDrop PCs on the same network see each other over mDNS (`beam=1` plus a stable id); the neutral instance is resolved to the chosen name by `GET /api/peer`. The To another PC page posts to `POST /api/beam`; the sender offers metadata to `POST /api/beam/offer`, waits for Accept unless already paired, then streams each original as its own encrypted request to `POST /api/beam/offer/{id}/file/{index}` — no ZIP on the wire. The old unencrypted multipart door (`POST /api/beam/offer/{id}/files`) is closed. The receiver places them with the same folder, ZIP preference and duplicate check as a phone batch. Across different Wi-Fi networks, a **Beam link** reuses the Windows hotspot: the host copies an `HDB1|…` invite, the other PC joins the private Wi-Fi, registers at `POST /api/beam/join`, and then uses the same Beam paths. Full detail in [docs/pc-to-pc.md](pc-to-pc.md).

**A receive code for the PC.** The Receive tab's **Generate a code**, the tray icon
and `Ctrl+Shift+R` post to `POST /api/receive` over loopback. The server
registers an `inbox.Request` with a 128-bit id and a five minute deadline, and
the tray draws `http://<ip>:<port>/r/<id>` as a paper card. The phone opens
`/r/<id>` (a single page that tries the gallery picker immediately) and posts
the chosen files to `POST /r/<id>/send`. Each one is streamed into the
request's staging folder with `storage.SaveInto`; the request becomes `pending`,
not saved. The card listens to `GET /api/receive/<id>/events` (Server-Sent
Events with changed-payload suppression) and falls back to polling
`GET /api/receive/<id>` (with a conditional ETag) until it sees `done`. Save
first compares each staged file with the destination by size and SHA-256 and
drops the ones whose bytes are already there (that is what stopped
`photo (1).jpg` or a second `report.pdf` from appearing on the second send),
then applies the folder and
ZIP choice, moves the originals into place, updates the request after every
successful move, and only marks it committed after the destination write
succeeded. Only then does the
native PC ask “Copy them to the clipboard?”. The phone's `/r/<id>/state` never
includes a path. The X or the countdown calls `DELETE /api/receive/<id>`, and a
second upload answers 409.

**A phone that stays linked.** The first completed receive code calls
`pair.Issue` and sets `handdrop_phone`: a 32-byte token in an HttpOnly,
SameSite=Lax cookie. Only its SHA-256 hash is written to `paired.json` in the
config directory. `GET /phone` serves the stable page; `GET /api/phone` tells
it whether the cookie is still valid; `POST /api/phone/upload` streams into the
same `storage.Save` path as the receive code and enqueues the saved paths for
the native tray. The tray polls `GET /api/phone/inbox` over loopback every 1.8
seconds, then asks the same “Copy them to the clipboard?” question. The link
slides with use, survives a session reset, and is revoked by
`DELETE /api/pairs/{id}` or `POST /api/phone/forget`. It cannot read shared
files or create codes.

**Where the codes live.** The `drops` and `inbox` stores are in memory, swept on
requests and on `/api/state`, and cleared by a session reset. A drop's files are
removed with its entry, and a download that is still reading them pins the
entry so the sweep cannot pull the directory out from under it. A receive
request owns a staging folder until Save: `inbox.File.Permanent` marks bytes
that already moved into the user's destination, so a later discard or expiry
never deletes those. A dead link never leaves a readable file behind.

## State

The session lives in memory under a mutex. Its token slides with use and is
cut off twenty-four hours after creation, so a page that never stops polling
still loses access. Nothing is written to a database.
`config.json` stores preferences plus the salted scrypt hash of the Access PIN;
`paired.json` stores linked phones as SHA-256 token hashes. Shared files sit in
a temporary directory that is emptied on reset and removed on exit. Received
files are permanent until the user deletes them.

## Why no framework

The phone page is under 40 KB including CSS and JavaScript, and it needs to load
in under a second on a five year old phone over WiFi. A build step would add
weight and a toolchain without adding a single feature.

## Why the token is not in the page source

`GET /api/session` returns the token only when the caller is loopback, carries a
valid session cookie, trusted-device cookie or `?t=` token. A phone that arrives
without any of those gets the Access PIN screen instead. This keeps the token
out of reach of anything else on the network.
