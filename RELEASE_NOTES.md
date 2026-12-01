# HandDrop 1.3.0

**One product, two rooms — and a scan that opens on the design it promised.**

HandDrop 1.3 makes the window look like the phone pages it belongs to: forest green on warm paper in daylight, the same green lifted on warm charcoal after dark. The messy parts of the layout are gone — a maximised window now divides its extra height instead of leaving a wide empty band, and Settings uses the width of the window it is in.

The page a QR code opens is rebuilt as a photo stage: one photo at a time, a counter, arrows over the image, the press-and-hold hint, the batch size and **Discard this photo**. No second tap, no thumbnail grid.

## What changed

### The page behind the QR

- One photo at a time, at the size it will be saved at, with `1 / 2` and round arrows over the frame. A direction that does not exist is hidden, so the photo is never covered by a dead control.
- The press-and-hold note is on the page, next to the photo it applies to, and the batch size sits under the actions.
- **Discard this photo** replaces **Discard**, and the share sheet, ZIP, PIN and expired paths are unchanged.
- Only one original is decoded at a time: a 12-photo drop uses the memory of a single photo.

### The window

- A maximised window centres the Send, Receive and Settings blocks and gives the receive code card a partner column instead of pinning it to the left edge. An ordinary 1280×900 window is unchanged to the pixel.
- One palette with the phone pages in both rooms; the dark room keeps the same green instead of switching to brass.
- One 16 ms animation clock for the tab slide, the success beat and the loading shimmer, and it honours the Windows "show animations" setting.
- The empty shelf, the folder line and the code card are one left-aligned block, and a finished transfer can reach the notification centre.

### Under the hood

- A coverage gate keeps `pinauth` and `session` at or above 90%, with new hardening tests for the PIN budget and session tokens.
- `qr.Modules` lets any surface draw the code without a bitmap.
- Design proofs are rendered at 1280×900 and are reproducible with `make proofs`.

## Install

Windows x64 installer: [handdrop-setup_1.3.0_windows_amd64.exe](https://github.com/PedroNascimento09/HandDrop/releases/download/v1.3.0/handdrop-setup_1.3.0_windows_amd64.exe)

Windows arm64 installer: [handdrop-setup_1.3.0_windows_arm64.exe](https://github.com/PedroNascimento09/HandDrop/releases/download/v1.3.0/handdrop-setup_1.3.0_windows_arm64.exe)

Portable builds: [x64 zip](https://github.com/PedroNascimento09/HandDrop/releases/download/v1.3.0/handdrop_1.3.0_windows_amd64.zip) · [x64 tray](https://github.com/PedroNascimento09/HandDrop/releases/download/v1.3.0/handdrop-tray_windows_amd64.exe)

No administrator rights are needed. An existing installation can update from the app: **Settings → Check for updates**.

## Checksums

Every release asset is listed in `checksums.txt`; the Windows installers and tray executables have their own `installer-checksums.txt`. Verify a download with:

```powershell
Get-FileHash .\handdrop-setup_1.3.0_windows_amd64.exe -Algorithm SHA256
```
