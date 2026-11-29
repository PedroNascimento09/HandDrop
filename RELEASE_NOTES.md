# HandDrop 0.1.0

**Your phone and your PC. One QR code. Nothing leaves your Wi-Fi.**

HandDrop turns the PC into a tiny local file server and the phone into its
browser. No account, no cloud, no app to install, no cable. Scan a code and the
photos are already moving.

This is the first public release: the complete hand-off, from the native
Windows window to the phone page, is in one small binary.

---

## Two directions, both one scan

- **Phone → PC.** Open **Receive** on the PC and generate a code. On the phone,
  scan it, pick the photos and tap **Send**. The batch waits on the PC with
  thumbnails and filenames; **Save** puts the originals in the folder you chose,
  or **Discard** throws the staged copy away.
- **PC → phone.** Select photos in Explorer and press `Ctrl+Shift+V`. A small
  card appears with one QR for the whole batch. Scan it and save from the
  phone's share sheet, gallery or Files app.

The QR is private to one batch, lasts five minutes and can be used once. The
already-open page gets a quiet two-hour grace period, so a slow gallery choice
does not kill a transfer that has already started.

## Why it feels different

- **No upload step.** The PC is the server. Photos go directly over the local
  network; there is nowhere else for them to go.
- **No phone app.** iPhone, Android, Windows, macOS and Linux only need a camera
  and a browser.
- **Originals stay canonical.** Files are streamed to disk byte for byte. HEIC
  stays HEIC; previews are separate and never replace the original.
- **No duplicate litter.** SHA-256 duplicate detection refuses the same photo
  twice instead of leaving `photo (1).jpg` behind.
- **The phone can come back.** Completing a receive code links that browser to
  the PC for 30 days, so the next send is one tap on `/phone`.
- **It remembers where you save.** The native Windows folder picker is used for
  the first save; the choice is reused for the next batch. ZIP is a remembered
  option, not a hidden mode.

## The details that make it dependable

- Up to **1,000 files** or **2 GiB** per batch, streamed rather than loaded into
  memory.
- Interrupted uploads are detected as interruptions, not silently accepted as
  complete batches. A receive code reopens for a clean retry, and a linked
  phone keeps the complete files that arrived before the break.
- Retrying a linked-phone batch is safe: files already saved are recognised by
  content and are not duplicated.
- Disk-full and permission failures return an actionable message instead of a
  generic error. The phone UI explains what happened and what to try next.
- Temporary staging is cleaned after failed uploads, expiry, shutdown or a
  crash, so a bad connection does not leave invisible half-batches behind.
- Memory stays flat for large Explorer batches: files stream from disk into the
  multipart request instead of being copied into a second in-memory buffer.

## Privacy and trust, by construction

- **Local HTTP only.** There is no relay, account or telemetry. On a network you
  do not trust, treat the traffic as visible to that network; this release does
  not pretend plain HTTP is encryption.
- **Server-generated names.** Extensions are chosen from the file's bytes, not
  from a client-supplied name.
- **Optional six-digit Access PIN.** Stored as a salted scrypt hash, never
  rendered back to the screen and never advertised over mDNS.
- **Local-only routes are actually local.** Host, Origin and `Sec-Fetch-Site`
  are checked, proxy headers are not trusted, and a web page open on the PC
  cannot borrow loopback access.
- **Phone pages never receive local paths.** Only the native PC sees where a
  received file lives.

## Built for Windows, ready beyond it

The Windows build is a native Win32/GDI window with a tray icon, two editable
global hotkeys, a real installer and no WebView or bundled browser engine.
macOS and Linux build from the same source and serve the same phone pages; they
currently run headless or in browser mode.

## Install

Windows, from PowerShell:

```powershell
winget install HandDrop.HandDrop
```

The winget package is in review. Until it is accepted, use the Windows installer
on the [releases page](https://github.com/PedroNascimento09/HandDrop/releases),
or the portable zip. Builds for Windows, macOS and Linux are also attached to
the release.

The PC needs Go 1.26+ only if you build from source. The released Windows app is
self-contained.

## Under the hood

- Go server and embedded frontend, one static binary.
- Streaming multipart uploads, atomic writes and SHA-256 duplicate detection.
- Native Windows app drawn with GDI: no Chromium, no renderer process.
- HEIC/HEIF previews when a local converter is available; the original is kept
  even when conversion is not.
- CI covers Go tests, race detection, vet, static analysis, packaging manifests
  and native builds on Windows, macOS and Linux.

## A small, honest first release

HandDrop is deliberately narrow: it moves files between your own devices on your
own network, and tries to be excellent at that. It does not sync folders, keep a
cloud history or ask for an account. If that is the tool you wanted, welcome.

**Scan once. Keep the original. Stay local.**
