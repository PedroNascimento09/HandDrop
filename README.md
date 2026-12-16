<p align="center">
  <img src="frontend/icon.svg" width="112" height="112" alt="HandDrop">
</p>

<h1 align="center">HandDrop</h1>

<p align="center">
  <strong>Send any file between your phone and PC — and between PCs too. No app on the phone, no account, no cloud.</strong><br>
  Scan once. The originals arrive byte for byte, over your own Wi-Fi — or straight to another PC nearby.
</p>

<p align="center">
  <sub>NO INTERNET REQUIRED &nbsp;·&nbsp; NO APP ON THE PHONE &nbsp;·&nbsp; ORIGINALS PRESERVED</sub>
</p>

<p align="center">
  <a href="https://github.com/PedroNascimento09/HandDrop/releases/latest"><img src="https://img.shields.io/github/v/release/PedroNascimento09/HandDrop?style=flat-square&color=2148A8&label=release" alt="Latest release"></a>
  <a href="https://github.com/PedroNascimento09/HandDrop/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/PedroNascimento09/HandDrop/ci.yml?branch=main&style=flat-square&label=ci" alt="CI status"></a>
  <img src="https://img.shields.io/badge/go-1.26-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.26">
  <a href="LICENSE"><img src="https://img.shields.io/github/license/PedroNascimento09/HandDrop?style=flat-square&color=56607A" alt="MIT license"></a>
</p>

<p align="center">
  <img src="docs/screenshots/desktop-home.png" alt="The HandDrop window on Windows with five Home cards for each situation" width="100%">
</p>

> **Works offline — no internet connection required.**
> On the same Wi-Fi, HandDrop transfers directly between the phone and the PC. On Windows, **Settings → Direct link** goes one step further: it creates a private WPA2 Wi-Fi network on the PC, so the phone can join it even when the two devices are on different networks — no shared router needed. There is no cloud, no account and no upload to a third party either way.

HandDrop turns your PC into a small, private file server. The phone is only a browser: scan the code on screen, choose photos, videos, documents or any other file, and they travel straight to your PC. The originals arrive byte for byte — no recompression and no detour through someone else's computer. Two PCs can do the same between themselves — see [PC → PC](#pc--pc).

---

## What's new in 0.1.5

- **A Home that asks one question.** Five cards cover each situation — **Send to your phone**, **To another PC**, **PC on another Wi-Fi**, **Phone on another Wi-Fi** and **Receive from your phone** — and each opens its own organised page. The top bar keeps only **Home** and **Settings**; when a code is already open, its card says **Continue where you left off**.
- **Rename this PC privately.** Settings → **PC name** changes the name shown on your phone pages and to other HandDrop PCs. The name never goes on mDNS or `/health`; the mDNS instance is the neutral `HandDrop-<id>` and another HandDrop PC asks `GET /api/peer` for the friendly name.
- **A guide only when you want it.** After a code appears, **Show tutorial** explains the batch in a few illustrated steps; **Not now** stays one click away, and the **?** button in the header brings the guide back. The window and the phone pages share a new ink-blue palette on cool paper, light and dark.
- **PC to PC (Beam).** Open **Home → To another PC**, click a nearby PC by name, then choose the files — done. The first contact asks for one **Accept** on the other PC; after that the same pair needs no click again, even after restarts. Send to several PCs at once with **Choose…**; each PC gets its own independent job. Folders arrive as folders, and received video opens in the loopback viewer.
- **Beam link across Wi-Fi networks.** No shared Wi-Fi? One Windows PC starts a private **Beam link** and copies one invite code; the other PC pastes it, joins, and appears on the PC page. Several PCs can join one link — files stay direct, with no cloud and no relay. See [Beam link between PCs](#beam-link-between-pcs) and [docs/pc-to-pc.md](docs/pc-to-pc.md).
- **The updater accepts the newest release.** A newer release is offered even when its version number is lower than an older build's.
- **Any file, both ways.** PDFs, videos, audio, archives, documents and photos travel phone → PC and PC → phone, and the originals stay byte-for-byte.
- **Whole folders keep their shape.** The phone sends the tree; the PC rebuilds every subfolder and refuses paths that try to escape the destination.
- **A history that survives a restart.** `/history` lists what arrived, from disk, with open and copy-path actions.
- **Fifteen languages, in the window too.** The phone pages, `/history` and the native window share one catalogue; the window's footer button repaints it in place.
- **Any batch, one clear title.** Mixed batches name their composition, list every file, and offer one ZIP or the share sheet.
- **Pause, tray and shortcuts.** Pause every path from Settings or the tray, and start Send, Receive or Settings with <kbd>Ctrl</kbd>+<kbd>1</kbd>/<kbd>2</kbd>/<kbd>3</kbd>.

## One code. Both directions.

### Phone → PC

1. **Home → From your phone → Generate a code** (or <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>R</kbd>). The PC shows a QR with a five-minute timer.
2. **Scan it with the camera.** The phone opens the file picker directly; no app to install.
3. **Save on the PC.** Review the staged files, then **Save** into the folder you picked. **Discard** drops the batch, and above twelve files one ZIP is offered.

### PC → phone

1. **Home → Send to your phone**, then drop or pick the files — or select them in Explorer and press <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>V</kbd>. The QR appears once the files are added.
2. **One QR for the whole batch.** Scan it with the phone; there is no countdown once the page is open.
3. **Save to the phone.** Each file opens full size; **Save** hands it to the phone and the next one appears. A mixed batch is titled by composition and lists every file behind **See all**, and **Open** reads a PDF in the phone's viewer. Above twelve files HandDrop hands over one ZIP, with a link back to saving them one at a time. The native share sheet is used where a browser allows it — that means HTTPS or `localhost`, so a plain `http://` LAN page cannot offer it and says so instead.

Every batch gets its own 128-bit link. The QR lives for five minutes; an already-open page gets a quiet two-hour grace period so a slow gallery pick never kills the transfer halfway through.

### PC → PC

1. **Open Home → To another PC on both PCs running HandDrop.** The other PCs on the same network appear by name.
2. **Click one nearby PC — or Choose… for several at once.** The first contact asks for one **Accept** on the other PC; after that the same pair needs no click again, even after restarts. You can also drop files straight onto a PC's name: they upload and leave at once.
3. **The receiver saves it like a phone batch:** its own folder, its ZIP preference, duplicates checked, folders kept in shape. Video arrives ready to preview in the loopback viewer. If the Wi-Fi drops mid-file, the transfer **resumes from the byte already received** — up to eight short retries per file.

No PC on this Wi-Fi? **Home → PC on another Wi-Fi** (or **Different Wi-Fi? Beam link** on the PC page) creates a private HandDrop network on one Windows PC and pastes the invite on the other, so two — or more — PCs talk directly with no shared router and no relay. The deep dive is [docs/pc-to-pc.md](docs/pc-to-pc.md).

<p align="center">
  <img src="docs/screenshots/phone-save.png" width="310" alt="The phone save page for a batch of three photos">
  &nbsp;&nbsp;
  <img src="docs/screenshots/phone-receive.png" width="310" alt="The phone picker opened by a receive code">
</p>

<p align="center">
  <sub>The phone save page for a three-photo batch, and the picker a receive code opens.</sub>
</p>

## No shared router? Use the direct link.

On Windows, **Home → Phone on another Wi-Fi** (or **Settings → Direct link**) creates a private network with a random name and password, shows a Wi-Fi QR, and points the next HandDrop code at that network; its page then offers **Send files** or **Receive files** in one click. The phone does not need your router, the same network as the PC, or an internet connection. Stop the link — or quit the app — and the normal LAN address is restored.

This is the answer for a hotel, a venue or an isolated PC: connect the phone to the HandDrop network shown on screen, scan the HandDrop code, and send. Nothing is relayed through the internet.

A link left behind by a crash is recognised on the next run: you can stop it or replace it with a fresh network, without opening Windows Settings.

### Beam link between PCs

Windows PCs use the same private network for PC-to-PC: **Home → PC on another Wi-Fi** (or **To another PC → Different Wi-Fi? Beam link**) creates the link and copies one invite code; the other PC pastes it and joins, so several PCs can send directly across different networks. Files stay direct — no internet, no relay, no ZIP on the wire. Joining never saves anything by itself; the normal Beam **Accept** and pairing rules still apply. See [PC → PC](#pc--pc).

<p align="center">
  <img src="docs/screenshots/direct-link.png" alt="The direct-link dialog with a Wi-Fi QR, network name and password" width="86%">
</p>

## Install

### Windows

```powershell
winget install HandDrop.HandDrop
```

The winget package is still in review (PR [microsoft/winget-pkgs#491946](https://github.com/microsoft/winget-pkgs/pull/491946), open since 28 Nov 2026, validated and waiting for a moderator). Until it lands, use the installer from the [latest release](https://github.com/PedroNascimento09/HandDrop/releases/latest):

- [Windows x64 installer](https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.5/handdrop-setup_0.1.5_windows_amd64.exe)
- [Windows arm64 installer](https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.5/handdrop-setup_0.1.5_windows_arm64.exe)
- [Portable x64 zip](https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.5/handdrop_0.1.5_windows_amd64.zip) · [Portable arm64 zip](https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.5/handdrop_0.1.5_windows_arm64.zip)

No administrator rights are needed. You get a Start menu entry, an entry in **Settings → Apps**, the app's own Win32 window, a tray icon and both global hotkeys — no browser engine, no Electron, no second process.

| Download | What it is |
|---|---|
| `handdrop-setup_<version>_windows_<arch>.exe` | The full Windows app: window, tray icon and the two global hotkeys. |
| `handdrop-tray_windows_<arch>.exe` | The same app as one portable executable, attached to every release. |
| `handdrop_<version>_windows_<arch>.zip` | The same app as a console program: no GUI subsystem, so a terminal stays attached. |
| `checksums.txt` | SHA-256 of every archive and portable binary. |
| `installer-checksums.txt` | SHA-256 of both setup programs and both tray binaries. |
| `handdrop-v0.1.5-sbom.spdx.json` | SPDX software bill of materials for the release. |
| `handdrop-packaging_0.1.5.tar.gz` | Homebrew, winget and Flatpak manifests rendered for this version. |

### Verify a download

Current releases are unsigned, so Windows shows its usual "unknown publisher" prompt. Trust does not depend on that prompt:

- **SHA-256** against `installer-checksums.txt` proves the bytes are the published ones.
- **Build provenance** (`gh attestation verify <file> --repo PedroNascimento09/HandDrop`) proves this repository's workflow built them, from a specific commit.
- **Authenticode** names the publisher and proves the file was not changed after signing, once the free signing certificate is approved.

```powershell
.\scripts\verify-download.ps1 .\handdrop-setup_0.1.5_windows_amd64.exe
```

That one command prints the hash, compares it with a published list beside the file, reports the signature, and asks the GitHub CLI for the attestation. The full explanation, including why SmartScreen still warns about a signed binary with no reputation, is in [docs/verifying-a-download.md](docs/verifying-a-download.md); the free signing route is in [docs/code-signing.md](docs/code-signing.md).

### macOS and Linux

The same server and phone pages build from source and run on macOS and Linux. They currently have no native PC window: the command line prints the address, and the phone page is the way in. Use [Go 1.26+](https://go.dev/dl/) and the two commands in [Build from source](#build-from-source).

## Private by construction

- **The PC is the server.** There is no HandDrop cloud, no account and no telemetry. Files move over your local network and stay there.
- **The link is unguessable.** Each batch uses a 128-bit random token. An optional six-digit Access PIN is stored as a salted scrypt hash and required only when you turn on Security mode.
- **The originals are canonical.** Uploads are streamed to disk exactly as received. Previews are separate files in a temporary cache and never replace what you saved.
- **Local routes stay local.** Creating codes, opening folders and reading window state are loopback-only and check `Host`, `Origin` and `Sec-Fetch-Site`.
- **The PC name is for HandDrop only.** The name you choose in Settings appears on your phone pages and to other HandDrop PCs (`GET /api/peer`). mDNS advertises only a neutral `HandDrop-<id>` instance, and `/health` and unauthenticated `/api/session` never carry it.
- **The direct link is WPA2 at the Wi-Fi layer.** It is not end-to-end encryption: inside that private network HandDrop still speaks HTTP, and the PC terminates it. On a LAN you do not trust, treat it accordingly.

Read the full threat model in [SECURITY.md](SECURITY.md).

## Why HandDrop

| Tool | Its model | What is different here |
|---|---|---|
| LocalSend | An app on every device | Nobody installs anything on the phone |
| PairDrop / Snapdrop | A browser on both sides | A native Windows app with organised Home cards, not another tab |
| LocalSend (PC to PC) | An installed app on both PCs | Both PCs run HandDrop; no phone app, no account, no cloud |
| qrcp | CLI, one file at a time | A live batch with many files and many phones |
| AirDrop / Quick Share | One ecosystem | One QR works across iOS, Android, Windows, macOS and Linux |

## Screenshots

| Home | Optional tutorial |
|---|---|
| <img src="docs/screenshots/desktop-home.png" alt="The Home tab with five cards: Send to your phone, To another PC, PC on another Wi-Fi, Phone on another Wi-Fi and Receive from your phone" width="460"> | <img src="docs/screenshots/desktop-tutorial.png" alt="The tutorial dialog for a mixed batch with one photo, two videos and one document" width="460"> |
| <sub>Five cards, one click to the right page.</sub> | <sub>The guide follows the batch; Not now skips it.</sub> |

| Send to your phone | Phone on another Wi-Fi |
|---|---|
| <img src="docs/screenshots/desktop-send.png" alt="The phone Send page with a live batch and its QR code" width="460"> | <img src="docs/screenshots/desktop-direct.png" alt="The private Wi-Fi page with the Wi-Fi QR, credentials, Send files and Receive files" width="460"> |
| <sub>Files for the phone get one QR; other PCs live on their own page.</sub> | <sub>Private Wi-Fi, Wi-Fi QR and the HandDrop code in one place.</sub> |

| To another PC | Sending to a PC |
|---|---|
| <img src="docs/screenshots/desktop-pc.png" alt="The To another PC page listing nearby PCs with Choose and Beam link" width="460"> | <img src="docs/screenshots/desktop-send-pc.png" alt="The PC page showing a transfer in progress to a nearby PC" width="460"> |
| <sub>Nearby PCs by name — one click opens the file picker.</sub> | <sub>Progress per PC on the same page; several PCs at once.</sub> |

| Choose several PCs | Incoming offer |
|---|---|
| <img src="docs/screenshots/desktop-pc-choose.png" alt="The PC chooser with several PCs ticked" width="460"> | <img src="docs/screenshots/desktop-pc-incoming.png" alt="An incoming PC-to-PC offer with Accept and Refuse" width="460"> |
| <sub>Pick one or many; Linked PCs ask no more.</sub> | <sub>One Accept pairs the two PCs for good.</sub> |

| Beam link, another Wi-Fi | Received video |
|---|---|
| <img src="docs/screenshots/desktop-beam-link.png" alt="The Beam link card ready to copy an invite" width="460"> | <img src="docs/screenshots/desktop-received-video.png" alt="Received files with a Preview action on a video" width="460"> |
| <sub>Copy one invite; the other PC pastes it.</sub> | <sub>Preview opens the loopback video viewer.</sub> |

| Receive on the PC | Settings |
|---|---|
| <img src="docs/screenshots/desktop-receive.png" alt="The Receive tab with a generated code and countdown" width="460"> | <img src="docs/screenshots/desktop-settings.png" alt="Settings with PC name, folder, ZIP, PIN and linked phones" width="460"> |
| <sub>Generate a code, scan it, review the batch.</sub> | <sub>PC name, folder, ZIP preference, Security mode and linked phones.</sub> |

## Roadmap

HandDrop is deliberately focused: any file, with the same private, QR-first flow as the foundation.

- [x] **Any file type.** Send PDFs, videos, audio, archives and documents — not only photos. See [docs/any-file.md](docs/any-file.md) for the iPhone and Android matrix.
- [x] **Folder transfers.** Keep a folder and its structure intact instead of selecting files one by one.
- [x] **PC to PC (Beam) and Beam link.** Drop files, click the other PC — even across different Wi-Fi networks. See [docs/pc-to-pc.md](docs/pc-to-pc.md).
- [x] **`handdrop send` CLI and Explorer context menu.** See [docs/sending-from-a-terminal.md](docs/sending-from-a-terminal.md).
- [x] **Installable phone page.** The linked `/phone` page is a PWA with a service worker; add it to the home screen.
- [x] **Byte-level phone resume.** The linked phone sends each file in chunks through `POST /api/phone/chunk`; a dropped Wi-Fi continues from the last byte the PC holds.
- [x] **Share into HandDrop from the phone.** The PWA is a share target (`/phone/share`), so text and links from the system share sheet open in the note box ready to send.
- [x] **End-to-end encrypted Beam transfers.** File bytes travel in authenticated AES-256-GCM frames with a per-transfer session key from an authenticated ephemeral X25519 exchange tied to the existing pairing identity; a peer without the encrypted protocol is refused with a clear message.
- [ ] **More direct-link platforms.** Bring the no-router path to macOS and Linux.
- [ ] **Background transfers on the phone.** Keep a transfer running with the page closed, without adding a native app.

The best way to shape the roadmap is to [open an issue](https://github.com/PedroNascimento09/HandDrop/issues) with the file type or workflow you need.

## Good to know

- **Up to 1,000 files and 2 GiB per batch.** Both limits are enforced by the server, not hidden in the page.
- **QR codes last five minutes.** An opened page keeps its two-hour grace period; after that the temporary files are removed.
- **Originals are byte-for-byte.** No resize, no recompression, no metadata rewrite: an animated GIF stays animated, a video is not transcoded, and the ZIP stores its entries. HEIC is the one exception — the phone shows and saves a full-resolution JPEG because galleries cannot open HEIC, and the untouched HEIC stays on the PC (with a **Keep the original HEIC** action).
- **The window works from the keyboard.** On Home, <kbd>Tab</kbd> or the arrow keys move the focus ring, <kbd>Enter</kbd> or <kbd>Space</kbd> opens a card and <kbd>Esc</kbd> clears it. With Windows' reduce-motion setting, cards and the tutorial appear without animation.
- **Fifteen languages, switched in place.** Every phone page, the PC's
  `/history` and the native window carry English, Português, Español, Français,
  Deutsch, Italiano, Nederlands, Polski, Русский, Türkçe, العربية, हिन्दी,
  日本語, 한국어 and 中文. A change repaints without a reload, the window's footer
  button cycles the catalogues in place, and the language chosen on the PC is
  what the next scanned phone opens in.
- **Folders keep their shape.** Dropping a folder on a PC sends its tree to the other PC; the phone path does the same. Each receiver rebuilds the subfolders under its own destination and refuses paths that try to escape it.
- **A history that survives a restart.** `http://127.0.0.1:8778/history` lists
  what arrived, from disk, with open and copy-path actions.
- **Picking is sending.** On the phone, choosing files starts the upload after a four-second countdown you can stop; the linked phone page needs no extra tap. Text and links travel as a `.txt` note.
- **HEIC stays HEIC.** The original is always stored unchanged. On iPhone, Save and the archive use that original; Android gets a full-resolution JPEG because its gallery cannot open HEIC. A JPEG preview is generated when one of `heif-convert`, `magick`, `ffmpeg`, `sips` or `convert` is available; without one, the HEIC still downloads and a placeholder is shown.
- **Phones still have browser limits.** iOS and Android can block automatic downloads or a share sheet on a very large selection; HandDrop falls back to a ZIP or a button. See [docs/device-matrix.md](docs/device-matrix.md).
- **Windows is the app; macOS and Linux are the server.** The direct hotspot and Beam link are Windows-only today.
- **A phone that cannot connect has an answer.** Run `handdrop doctor` from a terminal: it prints the config path, the save folder and whether it is writable, the port, the LAN address that would go in the QR, and the log path — without starting the server or changing a setting.
- **Two requests leave your network, and both are updates.** Every fifteen minutes the app asks GitHub for the latest release. When a newer release exists, it downloads the signed-off installer and its checksum list to verify the hash. No file, name or usage data is sent, and with no internet the check stays quiet while everything else keeps working.

The full limits, preview cache rules and keyboard behaviour are in [docs/limits.md](docs/limits.md).

## Build from source

Requires **Go 1.26 or newer**. No Node, Docker or database.

```bash
git clone https://github.com/PedroNascimento09/HandDrop
cd HandDrop
go build -o handdrop ./cmd/handdrop
./handdrop -lan
```

On Windows, the app opens its own window. Add `-browser` to use a tab instead, or `-window=false` to run as a headless server. For the tray build with the two global hotkeys:

```bash
go build -tags native -ldflags "-H=windowsgui" -o handdrop.exe ./cmd/handdrop
./handdrop.exe -lan
```

`make check` runs formatting, vet on both build tags, the tests, both builds and the script checks. See [CONTRIBUTING.md](CONTRIBUTING.md) for the full development workflow.

### Unreleased local builds

Public releases use `vX.Y.Z` tags and are built only from a tagged commit. For testing before a release, the build can be labelled with a fourth number without changing the public source version. The number is local: it does not get a tag, a GitHub release or a public installer.

`internal/version/version.go` holds the number a plain `go build` reports, so the window, `/health` and the installer never disagree. To stamp another one:

```bash
scripts/build-installer.sh 1.2.9.1 amd64
```

The installer is written to `dist/handdrop-setup_1.2.9.1_windows_amd64.exe` and its window shows **1.2.9.1**. A newer public tag still replaces the local build through the normal updater; the local label is never published as a release.

## Documentation

| | |
|---|---|
| [Architecture](docs/architecture.md) | How the packages and flows fit together |
| [Configuration](docs/configuration.md) | Flags, `config.json`, logs, theme and security choices |
| [Limits](docs/limits.md) | Batch size, previews, cache and phone-side limits |
| [Any file](docs/any-file.md) | Every file type, and how each one behaves on iPhone and Android |
| [PC to PC](docs/pc-to-pc.md) | Beam: drop files, click the other PC, zero clouds |
| [Device matrix](docs/device-matrix.md) | What has been tested on which phone and browser |
| [Security](SECURITY.md) | Threat model and the trust boundaries |
| [Changelog](CHANGELOG.md) | Every release, in order |
| [Verifying a download](docs/verifying-a-download.md) | Hash, signature and build provenance, and what each one proves |
| [Code signing](docs/code-signing.md) | The free SignPath Foundation route, and where it stands |
| [Saving to the gallery](docs/saving-to-the-gallery.md) | Where a received photo lands on the phone, and how to keep the original |
| [Terminal sending](docs/sending-from-a-terminal.md) | The `curl` equivalent of a send |
| [iPhone shortcut](docs/iphone-shortcut.md) | A free Shortcuts workflow, no paid signing |

## License

MIT. See [LICENSE](LICENSE).

<p align="center">
  <sub>Made for the files that should never leave your Wi-Fi.</sub><br><br>
  <strong>If HandDrop replaces a cable for you, a star helps someone else find it.</strong><br>
  <a href="https://github.com/PedroNascimento09/HandDrop/stargazers">★ Star HandDrop on GitHub</a>
</p>
