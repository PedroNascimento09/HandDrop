# FotoShare

**Pick a photo on your computer, press one key, point a phone camera at the screen — the photo is in the gallery. No app on the phone, no account, no cloud.**

The hotkey or the Send tab gives each photo batch its own private QR, good for five minutes. In the other direction the PC shows a disposable receive code: scan it, pick photos on the phone, tap Send, and they land on the PC. No app, no account, no cloud.

> Status: early preview (`0.3.0`). The local transfer engine, one QR per photo batch, one-use receive codes, linked phones, lossless originals, trusted devices and mDNS discovery work when the host allows mDNS. On Windows a build with `-tags native` adds the tray, a QR-only hand-off card and two global hotkeys; on every system the full app runs in the browser at `/desktop/`, with separate **Send** and **Receive** tabs and the same paper-and-ink identity.

| PC → phone: one QR per batch | Phone → PC: the picker behind a code | The PC window: settings |
|---|---|---|
| ![The Send tab with one QR for the whole batch](docs/screenshots/desktop-send.png) | ![The phone picker opened by a receive code](docs/screenshots/phone-receive.png) | ![The Settings drawer](docs/screenshots/desktop-settings.png) |

![The compact save sheet a phone opens after scanning a batch QR](docs/screenshots/phone-save-sheet.png)

---

## What works right now

| Feature | State |
|---|---|
| Send from PC to one or many phones by QR | working |
| Send from phones to PC, one queue per phone, several phones at once | working |
| Access PIN so another person can pull files onto their laptop | working |
| Duplicate detection by content hash, in both directions, while the app runs | working |
| Dangerous filenames rejected, types sniffed from bytes | working |
| Automatic retry with backoff in the phone client | working |
| Live session state in the desktop window | working |
| HEIC and HEIF kept byte for byte; JPEG preview only | working |
| Trusted browser: one Access PIN for the lifetime of the running app; linked phones use `remember_days` | working |
| Discovery on the local network with `fotoshare discover` | working when mDNS is available |
| Tray icon, one-click receive and two global hotkeys | working on Windows (`-tags native`) |
| One QR per photo batch, five minutes, deleted with its card | working |
| One-use receive QR that opens the phone gallery and sends to the PC | working |
| The first receive links that phone; `/phone` then sends without a new QR (optional Security PIN still applies) | working |
| PC asks before copying a receive to the Windows clipboard | working on Windows (`-tags native`) |
| Separate Receive tab with Generate a code, pending photos, Save/Discard and a native folder dialog | working |
| Light/dark paper theme with an instant sun/moon switch | working |
| Optional Security mode: PC PIN before saving a received batch, phone PIN for PC-to-phone saves | working |
| Scannable ASCII QR in the terminal banner | working |

## Quick start

Requires **Go 1.26 or newer**. Nothing else — no Node, no Docker, no database. HEIC preview conversion uses whichever of `heif-convert`, `magick`, `ffmpeg`, `sips` (macOS) or `convert` (macOS and Linux) is already on the machine; without one, the original HEIC is still stored and downloaded unchanged, only the browser thumbnail is skipped.

```bash
git clone https://github.com/fotoshare/fotoshare
cd fotoshare
go build -o fotoshare ./cmd/fotoshare
./fotoshare -lan
```

Then open the app window:

```
http://127.0.0.1:8778/desktop/
```

### The two basic flows

**Phone → PC (put photos on the computer)**

1. On the PC, open **Receive** and click **Generate a code**.
2. On the phone, scan that QR with the camera. The picker opens directly; the five-minute limit belongs to the QR, not to this already-open page.
3. Choose the photos and tap **Send**. They are staged on the PC, not written to your folder yet.
4. On the PC, review the pending thumbnails and click **Save**. Pick the destination with **Choose** (the native Windows folder picker; the choice is remembered) and switch on **One ZIP file** if you want a single archive. On a system without a native picker, the window asks for a full path instead. **Discard** drops the staged batch.

**PC → phone (save photos from the computer)**

1. On the PC, drop the photos in **Send** (or select them in Explorer and press `Ctrl+Shift+V` on Windows). One QR appears for the whole batch.
2. Scan it with the phone and open the save page. There is no countdown once the page is open.
3. Choose **One ZIP file** or **Share photos**, then tap **Save**. The phone's share sheet or its Files/Downloads folder finishes the save.

The QR itself lasts five minutes, in both directions. After it is opened, the already-open page gets a quiet two-hour grace period and shows no timer. This prevents a slow gallery choice or a slow save from dying halfway through.

### Limits and quality

- **Up to 1,000 files per batch.** The server also caps the whole multipart request at **2 GiB** (2,147,483,648 bytes), including form overhead. The 1,000 limit is the `MaxBatchFiles` constant in `internal/config/config.go`; the byte limit is `MaxUploadBytes` there. A larger count or size needs a code change and a rebuild, not a hidden client-only setting.
- **Originals are canonical.** Every upload is streamed to disk exactly as received: no resizing, no recompression and no metadata rewrite. The same is true for a ZIP made here; its entries are stored, not re-encoded. A 100 MP or 200 MP photo is limited by the 2 GiB batch and your disk, not by a preview transform.
- **Previews never replace originals.** Every file is saved and downloaded byte for byte. JPEG, PNG, GIF and HEIC/HEIF previews are generated lazily as 512 px JPEG thumbnails in the app's temporary cache, never beside the original in your folder. A conversion failure never replaces or deletes the original; the page falls back to a clear placeholder.
- **Phone/browser limits still count.** iOS and Android can block multiple automatic downloads or the share sheet, and a single phone browser may run out of memory on a very large selection. That is a client limitation, not a server re-encode. The app falls back to a ZIP or a button. See [docs/device-matrix.md](docs/device-matrix.md).

Flags:

| Flag | Meaning |
|---|---|
| `-lan=false` | Keep the server on this machine only (the network is open by default) |
| `-port 8778` | Change the port |
| `-dir ~/Downloads/FotoShare` | Change where received files are saved |
| `-announce` | Announce the service with mDNS (on by default) |

The network is open by default because phones need it. `-lan=false` binds to loopback, and local-only routes then refuse every other address. mDNS discovery is best effort: when another responder already owns UDP 5353, the server reports `Discovery: mDNS unavailable`; the printed QR and URL still work. On that host the discovery integration test also reports a standard skip with the bind error, rather than pretending a round trip passed; when UDP 5353 is available, the same test performs a real advertise-then-discover check.

To build the Windows tray with the global hotkeys:

```bash
go build -tags native -o fotoshare.exe ./cmd/fotoshare
./fotoshare.exe -lan
```

Select one or more photos in Explorer (or copy any print/screenshot) and press `Ctrl+Shift+V`: the whole selection is picked up and a small card appears beside the pointer with only that batch's QR, a photo count and a close button. No browser opens on the PC, no thumbnail or countdown competes with the code, and no two batches share a link. The card fades in without taking focus.

Press `Ctrl+Shift+R` to open the receive card without touching the tray. Right-click the tray for **Send clipboard**, **Receive code**, **Open received folder** and **Quit**; both shortcuts are shown in the window's settings.

- The QR lives five minutes (`drop_minutes`). Once a phone has opened the save sheet, that sheet gets the quiet two-hour grace and no countdown. The **✕**, closing the card, or another screenshot deletes the link and the temporary file; the card can be dragged anywhere by its body.
- On the phone, the link is a compact save sheet. With secure-context file sharing, **Save N photos** opens the native share sheet with the real files, but only after `canShare({files})` confirms them. On plain HTTP (the normal LAN hand-off), Android 1 photo gets **Save to Gallery** in one tap; iOS 1 and both systems with 2–4 photos show the **original** images inline for **press and hold → Save to Photos / Download image** (Android also gets a **Save to Gallery** button under each photo). 5–12 photos use a guided one-at-a-time carousel with a **Photo N of M** counter, Previous/Next and the ZIP as a secondary escape. 13+ photos download as one ZIP followed by a three-step Files/Extract guide for iPhone or Android. Above 24 MB of originals the viewer shows one image at a time to protect phone memory. **Discard** closes the link without saving. No web page can write straight to the camera roll without that OS step.
- **Phone to PC, the clean way:** open the **Receive** tab and click **Generate a code** (or left click the tray icon, or press `Ctrl+Shift+R`). The QR gets a visible five-minute timer on the PC; once the phone opens the picker, that page has no countdown. Scan it; with **Security mode** on, the phone asks for the Access PIN before the picker, while the PC changes from the QR to **QR code scanned**. Then choose photos in the phone gallery, tap **Send**. The batch is staged and the PC shows **Save** / **Discard**. **Save** opens the format choice and the native folder picker; the chosen folder is remembered for next time. If the compact tray card created the code, it saves with the remembered preference because that small card intentionally has no options. If the browser blocks the automatic gallery, the page shows one big **Choose photos** button.
- **The second send is one tap.** Completing that receive code also links the phone to the PC for `remember_days` (30 by default). The success page offers the stable `/phone` page; add it to the home screen. Opening it goes straight to the gallery and sends without a new QR, while the PC still asks before copying. With **Security mode** on, the phone asks for the Access PIN first. The QR remains the guest path and the only way to link a new phone. Revoke any phone from **Settings → Linked phones**.

Another machine on the same network can find the server without typing an address:

```bash
./fotoshare discover
FotoShare  http://192.168.1.99:8778  version 0.3.0
```

The PIN is deliberately not advertised over mDNS: knowing a service name on the
network must never hand someone the Access PIN. It is chosen in **Settings →
Security mode** and is never rendered on screen or sent to a phone. Anyone
joining by address asks the person at the PC for it.

## Configuration

Settings live in `config.json` under the user config directory (`%AppData%\FotoShare\config.json` on Windows, `~/.config/FotoShare/config.json` on Linux, `~/Library/Application Support/FotoShare/config.json` on macOS). A missing or invalid value falls back to its default, and the flags above start from these values.

| Key | Default | Effect |
|---|---|---|
| `port` | `8778` | Port the server listens on |
| `bind_lan` | `true` | Accept phones from the network; `false` keeps it on loopback |
| `hotkey` | `Ctrl+Shift+V` | Global Send shortcut; editable by pressing the new keys in Settings (Windows, `-tags native`) |
| `receive_hotkey` | `Ctrl+Shift+R` | Global Receive shortcut; editable by pressing the new keys in Settings (Windows, `-tags native`) |
| `destination` | `~/Downloads/FotoShare` | Where received files are saved |
| `receive_folder` | `""` | Folder chosen in Settings or the Save dialog; empty uses `destination` |
| `security_mode` | `false` | Ask for the Access PIN on the phone after a QR is read, and on the PC before a received batch is saved |
| `security_pin_hash` | `""` | Salted scrypt hash of the six-digit Access PIN; set through Settings, never edited by hand |
| `security_pin_salt` | `""` | Random salt paired with `security_pin_hash` |
| `receive_zip` | `false` | Remember **One ZIP file** for the next receive code |
| `session_minutes` | `10` | Idle minutes before the session expires |
| `drop_minutes` | `5` | Minutes a QR code stays valid, in either direction |
| `remember_days` | `30` | Days a linked phone stays linked before being asked to scan again. Trusted browser cookies last only while FotoShare is running |
| `device_name` | `FotoShare` | Name shown to phones and announced over mDNS |

### Logs

FotoShare is usually started by double-clicking an executable, so there is no
console to read. It writes `fotoshare.log` beside `config.json` (for example
`%AppData%\FotoShare\fotoshare.log`), keeps one previous generation as
`fotoshare.log.1` when the file passes 1 MB, and still mirrors everything to
stderr for a terminal launch. **Settings → Open logs** opens the file; the same
path appears in `/api/state` as `log_file`. Nothing is ever sent anywhere: the
file never leaves the PC unless you attach it to a bug report.

## Theme, save and security choices

- The sun/moon button in the top bar switches the whole app instantly between the paper-light and paper-dark palettes. The choice is stored in the browser (`localStorage`) and a system dark-mode preference is used only until you choose explicitly.
- **Receive → Save** is a real confirmation, not an automatic drop into a folder. The staged photos appear first with **Save** and **Discard**. **Save** shows **One ZIP file** and a folder button that opens the native Windows folder browser; on a system without a native picker, the window asks for a full path instead. The selected folder is stored in `receive_folder` and appears automatically next time. The same destination can be changed directly under **Settings → Saving to**. With no choice, the default is `destination` (`~/Downloads/FotoShare`).
- **Settings → Security mode** is off by default. The Access PIN field is always masked and always starts empty; the PIN is never rendered on screen. Choose any six digits and press **Save PIN**; that value works immediately for phone saves and PC saves, and only its salted scrypt hash is written to `config.json`. With the mode on, a phone that reads either QR is asked for the PIN there before it can continue. Changing the PIN or turning Security mode on clears old remembered browser cookies.

## How it works

```
  PC                                    Phones
  ┌──────────────────────┐              ┌──────────────┐
  │ drop a photo         │   WiFi LAN   │ camera reads │
  │ QR appears           │ ───────────► │ the code     │
  │ nothing leaves the   │              │ photo opens  │
  │  local network       │ ◄─────────── │ send back    │
  └──────────────────────┘              └──────────────┘
```

1. **PC to phones.** A hotkey send or a drop on the Send tab becomes one private batch; the QR encodes `/d/<token>`. A phone that scans it sees only that batch. The older `/` session page remains for the terminal banner and compatibility.
2. **Phones to PC.** The same page has a Send tab. Photos are streamed into a staging folder first, with a generated name and a duplicate refused by content hash; they reach the destination folder only after the PC's **Save**.
3. **Someone at another laptop.** The owner tells them the Access PIN chosen in Settings; it is never displayed. They open the address, type it and download — no account, no install.
4. **Sessions.** A session holds a token, a hashed Access PIN and a list of files. It slides forward while in use, expires when idle, and a new session invalidates the old link immediately.
5. **One batch, one link.** The hotkey posts the whole selection to `/api/drop`; the server keeps the files in a temporary folder and answers with a 128-bit `/d/<token>` URL and a count. The tray draws the QR itself, deletes the link when the card goes away, and the phone can save every file in the batch.
6. **A receive code for the PC.** The **Receive** tab's **Generate a code**, the tray icon, or `Ctrl+Shift+R` posts to `/api/receive` and gets a fresh 128-bit `/r/<token>` link. The QR is scanned within five minutes; opening the picker extends the already-open sheet to a quiet two-hour grace period with no visible countdown. The phone chooses photos and posts them to `/r/<token>/send`; each file is streamed into a staging folder under the app's temporary directory. The desktop listens to `/api/receive/<id>/events` (SSE) and falls back to polling `/api/receive/<id>`; either way it shows the pending thumbnails with **Save** / **Discard**. Save applies the remembered folder and the ZIP choice, moves the originals into place, and only then adds them to the arrivals list. Discard deletes the staged bytes. The code is one use: a second upload gets 409. With Security mode on, the desktop asks for the Access PIN before the Save dialog. The phone's page state never receives local paths.
7. **The first visit.** Every phone flow starts with a QR shown by the PC: the hotkey card, the Receive tab, the receive card, or the terminal banner. After that, the browser keeps an HttpOnly session cookie while the app is running; a linked `/phone` browser keeps its separate pairing cookie for `remember_days`. The Access PIN itself is never stored on the phone.
8. **A phone that stays.** Completing a receive code also links that browser to the PC. The server keeps only a SHA-256 hash of a 32-byte token, and the phone gets an HttpOnly cookie for `remember_days`. The stable `/phone` page then uploads into the destination folder with no QR; Security mode still asks that phone for the Access PIN. The native tray polls the loopback-only inbox and asks the same clipboard question. The link slides with use, survives a session reset, is capped at 16 phones and can be revoked from the window or from the phone.

## Security

Everything stays on your network. There is no server to trust, because there is no server — the PC is the server.

- A **128 bit random token** in the QR link. Guessing it is not viable.
- An **Access PIN** (six digits) for people who arrive by address instead of QR, limited to five attempts per address and then a two minute block. On a QR code, each phone has its own signed attempt cookie, so one phone's wrong tries do not block another phone; a client without cookies falls back to its address.
- **Session files and uploads require the token or the HttpOnly session cookie; with Security mode on they also require a trusted-device cookie obtained with the Access PIN.** A receive upload requires its own 128-bit receive token and its own PIN proof. The download-only routes never expose the received folder.
- **Names are generated by the server** and extensions are decided by reading the file's first bytes, not by trusting the client.
- **Duplicate files are rejected** by SHA-256 instead of filling the disk; the bounded duplicate set lasts while the app runs, and receive staging does not consume it.
- **Local-only routes** (window state, sharing, opening the folder or the log file, the QR images, creating and deleting screenshot drops, and creating, polling or cancelling receive codes) refuse any request that does not come from the machine itself. They also check the `Host` and `Origin` headers, reject cross-site `Sec-Fetch-Site` requests, and treat any forwarded-proxy header as remote; a malicious page open on the PC cannot borrow loopback that way. The desktop window is opened at `127.0.0.1` for exactly this reason.
- **A drop opens one batch.** Its 128-bit token reaches only the files created for it; with Security mode on, the same code also requires the Access PIN, and every phone that proves it can join the batch. A phone that fails five times waits two minutes, while other phones can still use the same QR; changing the PIN is never required. The QR dies after five minutes; once opened, the sheet has the same two-hour quiet grace and is deleted with its temporary folder afterwards.
- **A receive code is one staged upload.** Its 128-bit token reaches only the staging folder; Security mode additionally asks for the Access PIN on the phone, and every phone that proves it can open the picker. The first send spends the code (a later send gets 409), and it can only stage files — never read anything. A phone that fails five times waits two minutes without affecting the code or other phones. It dies with the five-minute QR. The PC's Save route is loopback-only; optional Security mode also asks for the six-digit Access PIN there before the route is used.
- **The clipboard is a local, confirmed action.** Only the loopback state reveals where the received files are; the phone never sees a path, and the native PC copies them only after **Yes** in the prompt.
- **A remembered device** is a 32 byte random value in an HttpOnly cookie, valid for `remember_days` days (30 by default) and bound to the session token. It dies with the token: a share reset logs every device out at once.
- **A linked phone** is a separate, upload-only trust: a 32 byte random token in an HttpOnly, SameSite=Lax cookie, stored on disk only as a SHA-256 hash in `paired.json`, valid for `remember_days` and sliding with use (at most 16 phones). It can only add files to the destination folder; it cannot read shared files, create codes or touch the session. It is created only by completing a one-use 128-bit receive code shown on the PC, and it can be revoked from **Settings → Linked phones** or from the phone. The phone's page never sees a local path.
- **HEIC conversion never touches the original.** The untouched `.heic` is always the canonical download; the JPEG exists only as a preview and is only served when it decodes.
- Traffic is plain HTTP on the local network. On a network you do not trust, that means someone on the same WiFi could inspect it. See [SECURITY.md](SECURITY.md).

## How it compares

| Tool | Model | Difference |
|---|---|---|
| LocalSend | App on every device | We ask nobody to install anything |
| PairDrop / Snapdrop | Browser on both sides | We are a local tray app plus a two-tab window, not a tab |
| qrcp | CLI, one file at a time | We keep a live session with many files and many phones |
| AirDrop / Quick Share | One ecosystem | One QR works across iOS, Android, Windows, macOS, Linux |

## Project layout

```
cmd/fotoshare        command line entry point
internal/server      HTTP routes, split by flow: server.go (wiring and the
                     route table), auth.go, handlers_desktop.go,
                     handlers_share.go, handlers_drop.go,
                     handlers_receive.go, files.go, io.go, local.go,
                     limits.go, compress.go, assets.go
internal/applog      the rotating fotoshare.log written beside config.json
internal/session     tokens, Access PIN, expiry, shared and received files
internal/storage     streaming writes, type sniffing, duplicates
internal/netif       picks the right local network interface
internal/config      config.json, defaults and normalization
internal/inbox        short-lived, one-use receive codes (phone to PC)
internal/pair         linked phones, hashed tokens and sliding expiry
internal/qr           QR images and the terminal ASCII code
internal/imageconv   HEIC to JPEG plus orientation repair
internal/trust       remembered devices, bound to the session token
internal/discovery   mDNS announcement and the discover command
internal/native      Windows tray, menu and two global hotkeys (-tags native)
assets.go            embeds frontend/ into the binary
packaging/           winget, Homebrew and Flatpak manifests, plus the
                     desktop entry, AppStream metadata and icon
packaging/packaging_test.go
                     fails when those files drift from the script or from
                     each other
scripts/             update-packaging.sh renders them from the checksums
docs/                architecture, device matrix, iPhone shortcut (no paid
                     signing) and terminal sending
scripts/             update-packaging.sh, screenshot watchers (PS1/sh),
                     phone-over-HTTP smoke test
testdata/            sample.heic and oriented.heic
tools/heifedit       builds the oriented HEIC fixture
frontend/desktop     the window on the PC
frontend/mobile      the page on the phone
frontend/drop        the compact save sheet behind a batch QR
frontend/receive     the gallery picker behind a receive code
frontend/phone       the stable one-tap page for a linked phone
```

## Development

```bash
make check   # gofmt, vet (both build tags), tests, build, native build, script syntax
make race    # go test ./... -race, the run CI repeats on three systems
```

Without `make`, the same steps are in [CONTRIBUTING.md](CONTRIBUTING.md).

`go test ./...` also guards the packaging. `packaging/packaging_test.go` renders the Homebrew, winget and Flatpak manifests with `scripts/update-packaging.sh` into a temporary directory and fails if the committed files differ by a byte. It checks the same files for internal coherence too: one main category in the desktop entry, the AppStream metadata matching `LICENSE` and the desktop file, the icon name matching both, and the version, the six release artifacts and their hashes agreeing across the three manifests and `dist/checksums.txt` when it exists.

The binary the packaging launches is not taken from this README: the test reads `builds[].binary` in `.goreleaser.yaml` (with its `id` and `main`, whose directory must declare `package main`), requires the desktop `Exec`, the Flatpak `command:` and the name installed into `/app/bin/` to be that binary, and, when `dist/` holds release archives, opens every `.zip` and `.tar.gz` and requires that same name inside (`fotoshare.exe` on Windows).

It needs the repository, `bash` for the byte-for-byte render and `git` for the tag. Without `bash` on `PATH` the render test skips with that reason and the other eight still run; in a shallow clone without tags the tag check skips with its reason. Nothing here needs `flatpak`, `desktop-file-validate` or `appstreamcli`, and the CI matrix runs the whole suite on `ubuntu-latest`, `macos-latest` and `windows-latest`.

The whole frontend is embedded in the binary, so a rebuild is all it takes to ship a change to the phone page.

See [CONTRIBUTING.md](CONTRIBUTING.md) for the details, [SECURITY.md](SECURITY.md) for the threat model, [docs/architecture.md](docs/architecture.md) for how the packages fit together, [docs/device-matrix.md](docs/device-matrix.md) for what has been tested where, [docs/atalho-iphone.md](docs/atalho-iphone.md) for the free iPhone shortcut (no paid signing, open-source only) and [docs/enviar-via-terminal.md](docs/enviar-via-terminal.md) for the curl equivalent of send.

## Platform support

Windows, macOS and Linux build from the same source. The tray, menu and two global hotkeys are Windows only and live behind the `native` build tag; on the other systems the same binary serves the app at `/desktop/` and the command line stays identical.

The release workflow also builds and attaches `fotoshare-tray_windows_amd64.exe`
and `fotoshare-tray_windows_arm64.exe` with the `native` tag, so Windows users
can download the tray build directly instead of compiling it themselves.

## License

MIT. See [LICENSE](LICENSE).
