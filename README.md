<p align="center">
  <img src="frontend/icon.svg" width="88" height="88" alt="HandDrop">
</p>

<h1 align="center">HandDrop</h1>

<p align="center">
  <strong>Send anything. Keep it local.</strong><br>
  Your phone and your PC, across your own Wi-Fi. Two PCs too.<br>
  No app on the phone. No account. No cloud.
</p>

<p align="center">
  <a href="https://github.com/PedroNascimento09/HandDrop/releases/latest"><img src="https://img.shields.io/github/v/release/PedroNascimento09/HandDrop?style=flat-square&color=2148A8&label=release" alt="Latest release"></a>
  <a href="https://github.com/PedroNascimento09/HandDrop/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/PedroNascimento09/HandDrop/ci.yml?branch=main&style=flat-square&label=ci" alt="CI status"></a>
  <img src="https://img.shields.io/badge/go-1.26-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.26">
  <a href="LICENSE"><img src="https://img.shields.io/github/license/PedroNascimento09/HandDrop?style=flat-square&color=56607A" alt="MIT license"></a>
</p>

<p align="center">
  <img src="docs/marketing/hero.png" alt="The HandDrop window on Windows next to the phone page saving a photo" width="100%">
</p>

<p align="center">
  <sub><strong>Windows</strong> &nbsp;·&nbsp; Free &amp; open source &nbsp;·&nbsp; Works offline</sub>
</p>

<p align="center">
  <a href="https://github.com/PedroNascimento09/HandDrop/releases/latest"><strong>Download for Windows</strong></a> &nbsp;·&nbsp; or <code>winget install HandDrop.HandDrop</code>
</p>

<p align="center">
  <img src="docs/marketing/demo.gif" alt="HandDrop in motion: open Receive on the PC, pick three photos on the phone, save the originals on the PC" width="100%">
</p>

## Install

[Download the Windows installer](https://github.com/PedroNascimento09/HandDrop/releases/latest/download/handdrop-setup_windows.exe) &nbsp;·&nbsp; [All releases, including portable builds](https://github.com/PedroNascimento09/HandDrop/releases/latest)

One installer covers every supported PC: Setup detects Intel/AMD (x64) or ARM64 and installs the matching build. HandDrop updates itself from inside the window: it downloads the new setup, checks its checksum and restarts into the new version. The [winget package](https://github.com/microsoft/winget-pkgs/pull/491946) is still in review; once it lands, `winget install HandDrop.HandDrop` installs the same app.

No administrator rights. No browser engine, no Electron, no second process. A native window, a tray icon and two global shortcuts. Current builds are unsigned, so Windows shows its usual prompt; `.\scripts\verify-download.ps1` checks the hash, the build provenance and the signature in one go ([how verification works](docs/verifying-a-download.md)).

macOS and Linux run the same server from source, with the phone page as the way in. See [Build from source](#build-from-source).

## Three ways to move a file

### Phone → PC. Three steps. One scan.

<p align="center">
  <img src="docs/marketing/flow-phone.png" alt="Three steps: scan the code on the PC, pick files on the phone, keep the original on the PC" width="100%">
</p>

The phone stays a phone. Scan the code with the camera, pick photos, videos, folders or any file, and they land on your PC in the folder you chose. Up to 32 GB and 1,000 files per batch. The originals arrive byte for byte — no resize, no recompression, no detour through someone else's server. Every file type and both phone families are covered in [docs/any-file.md](docs/any-file.md).

### PC → PC. One click. Encrypted end to end.

<p align="center">
  <img src="docs/marketing/flow-beam.png" alt="PC to PC: pick a nearby PC, accept once, or create a Beam link across Wi-Fi networks" width="100%">
</p>

Open **To another PC** on both machines, click the other PC by name, pick the files. The first send asks for one **Accept**; after that the pair never asks again, even after restarts. Send to several PCs at once, drop folders straight onto a PC's name, and keep every subfolder intact. Each transfer negotiates a fresh session key with an authenticated X25519 exchange tied to the pairing, and file bytes travel in AES-256-GCM frames. If Wi-Fi drops mid-file, the transfer resumes from the block already received. The full protocol is in [docs/pc-to-pc.md](docs/pc-to-pc.md).

### Offline by design.

<p align="center">
  <img src="docs/marketing/flow-offline.png" alt="Offline mode: create a private Wi-Fi on the PC, scan the two codes, send both ways" width="100%">
</p>

No router? **Phone on another Wi-Fi** creates a private WPA2 network straight from your PC, shows a Wi-Fi QR and points the next HandDrop code at it. **PC on another Wi-Fi** creates a Beam link: copy one invite, paste it on the other PC, and several PCs can send directly across networks. Hotel, venue, isolated desk — nothing is relayed through the internet.

## Private by construction

<p align="center">
  <img src="docs/marketing/privacy.png" alt="HandDrop by the numbers: 32 GB per batch, 15 languages, 0 bytes to the cloud, 256-bit encrypted Beam" width="100%">
</p>

- **The PC is the server.** No account, no telemetry, no cloud. Files move over your own network and stay there.
- **Unguessable links.** Each batch uses a 128-bit random link. An optional six-digit Access PIN is stored as a salted scrypt hash and only asked for when Security mode is on.
- **Originals are canonical.** Uploads stream to disk exactly as received. Previews live in a temporary cache and never replace what you saved.
- **Local routes stay local.** Creating codes, opening folders and reading window state are loopback-only and check `Host`, `Origin` and `Sec-Fetch-Site`. Your PC name is shared only with HandDrop pages and paired HandDrop PCs.
- **One honest note.** PC-to-PC Beam is encrypted end to end. The private direct-link Wi-Fi is WPA2 at the network layer, not end-to-end encryption: inside it HandDrop still speaks HTTP to your PC.

The full threat model is in [SECURITY.md](SECURITY.md).

## Why HandDrop

| Tool | Its model | What is different here |
|---|---|---|
| LocalSend | An app on every device | Nobody installs anything on the phone |
| PairDrop / Snapdrop | A browser on both sides | A native Windows app with organised Home cards, not another tab |
| qrcp | CLI, one file at a time | A live batch with many files and many phones |
| AirDrop / Quick Share | One ecosystem | One QR works across iOS, Android, Windows, macOS and Linux |

## Also in the box

- **`handdrop send`** — send files or a text note (`--text "a link"`) from a terminal with a QR code in the console, plus an optional Explorer context menu. **`handdrop receive`** makes a receive code and saves the phone batch into a folder. **`handdrop beam "Ana PC" ./Trip`** sends to another HandDrop PC from the terminal. `handdrop help` lists every command, `handdrop version` prints the build number and `handdrop completion bash` (or `zsh`, `fish`, `powershell`) prints a shell completion script.
- **Text, links, menu and history in the app** — the Send pane turns a typed note or pasted link into a phone drop; Settings has the **Explorer right-click menu** switch and **Copy diagnostics**; `/history` can export JSON, remove one row or clear the list without touching the files on disk.
- **Installable phone page** — the linked `/phone` page is a PWA: add it to the home screen, share text and links into it, and see a history of what the PC received.
- **Fifteen languages** — window, phone pages and history, switched in place from the chip beside the version in the window, or from the selector on the phone pages and history.
- **Fast by default** — chunked phone uploads resume from the last byte; PC-to-PC resume is per block; server-side gzip keeps pages light.
- **Quiet updates** — the only two requests that leave your network are the release check and the installer download, both to GitHub.

## Good to know

- **Up to 1,000 files and 32 GiB per batch**, enforced by the server.
- **QR codes last five minutes.** An opened page keeps its two-hour grace period.
- **Originals stay untouched.** HEIC is the one exception on Android: it gets a full-resolution JPEG because galleries cannot open HEIC, while the original HEIC stays on the PC.
- **Windows is the app; macOS and Linux are the server.** The direct hotspot and Beam link are Windows-only today.
- **Something not connecting?** `handdrop doctor` prints the config path, save folder, port, LAN address, log path and whether Windows Firewall lets HandDrop through on Private networks, without changing anything. `handdrop status` prints what the running app is doing: LAN address, save folder, pause state, received count, linked phones and the open code. `handdrop history` lists what arrived, newest first (`--limit`, `--json`).

Limits, cache rules and keyboard behaviour are in [docs/limits.md](docs/limits.md).

## Build from source

Requires **Go 1.26 or newer**. No Node, Docker or database.

```bash
git clone https://github.com/PedroNascimento09/HandDrop
cd HandDrop
go build -o handdrop ./cmd/handdrop
./handdrop -lan
```

`make check` runs formatting, vet on both build tags, the tests, both builds and the script checks. See [CONTRIBUTING.md](CONTRIBUTING.md) for the full workflow.

## Documentation

| | |
|---|---|
| [Architecture](docs/architecture.md) | How the packages and flows fit together |
| [Configuration](docs/configuration.md) | Flags, `config.json`, logs, theme and security choices |
| [Limits](docs/limits.md) | Batch size, previews, cache and phone-side limits |
| [Performance](docs/performance.md) | Benchmarks for storage, phone chunks, Beam, ZIP and downloads |
| [Any file](docs/any-file.md) | Every file type, and how each one behaves on iPhone and Android |
| [PC to PC](docs/pc-to-pc.md) | Beam, Beam link and the encrypted transfer protocol |
| [Device matrix](docs/device-matrix.md) | What has been tested on which phone and browser |
| [Security](SECURITY.md) | Threat model and trust boundaries |
| [Changelog](CHANGELOG.md) | Every release, in order |
| [Verifying a download](docs/verifying-a-download.md) | Hash, signature and build provenance, and what each one proves |
| [Saving to the gallery](docs/saving-to-the-gallery.md) | Where a received photo lands on the phone, and how to keep the original |
| [Terminal sending](docs/sending-from-a-terminal.md) | `handdrop send`, `curl` and the Explorer menu |
| [iPhone shortcut](docs/iphone-shortcut.md) | A free Shortcuts workflow, no paid signing |

## License

MIT. See [LICENSE](LICENSE).

<p align="center">
  <sub>Made for the files that should never leave your Wi-Fi.</sub><br><br>
  <strong>If HandDrop replaces a cable for you, a star helps someone else find it.</strong><br>
  <a href="https://github.com/PedroNascimento09/HandDrop/stargazers">★ Star HandDrop on GitHub</a>
</p>
