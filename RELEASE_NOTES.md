# HandDrop 1.3.1

**The same page at every window size.**

1.3.0 taught a maximised window to divide its extra height instead of leaving a
band of empty paper under the content. This release finishes that work at the
sizes people actually use: the centring only switched on above a certain pane
height, so the ordinary 1280×900 window still had a 216-unit band under the
Receive shelf, the code card never centred below full screen, and the Settings
columns hung from the tab bar with a dead band underneath.

## What changed

### The Receive page

- The whole block — heading, sentence, **Generate a code**, the folder line and
  the shelf — is centred at every window size, so the space above the heading and
  below the shelf are the same.
- The code card and the **Received photos** note beside it are one centred pair,
  at 1280×900 as well as full screen, instead of sitting high with a third of
  the pane empty under them.
- In the narrow column beside a live code the shelf used to cut its own heading
  to "Received pho…" to leave room for **Open folder**; the actions are measured
  first now and step aside when the band cannot hold both.

### Settings

- The two columns are centred in the room above the footer when the window is
  taller than the page needs, and left flush when it is not — a short window
  keeps the PIN row clear of the version line.

### Nothing else moved

The palette, the photo carousel on `/d/<id>`, the 16 ms animation clock, the PIN
and session hardening and the transfer paths are untouched. This is a layout
follow-up to 1.3.0.

## Install

Windows x64 installer: [handdrop-setup_1.3.1_windows_amd64.exe](https://github.com/PedroNascimento09/HandDrop/releases/download/v1.3.1/handdrop-setup_1.3.1_windows_amd64.exe)

Windows arm64 installer: [handdrop-setup_1.3.1_windows_arm64.exe](https://github.com/PedroNascimento09/HandDrop/releases/download/v1.3.1/handdrop-setup_1.3.1_windows_arm64.exe)

Portable builds: [x64 zip](https://github.com/PedroNascimento09/HandDrop/releases/download/v1.3.1/handdrop_1.3.1_windows_amd64.zip) · [x64 tray](https://github.com/PedroNascimento09/HandDrop/releases/download/v1.3.1/handdrop-tray_windows_amd64.exe)

No administrator rights are needed. An existing installation can update from the
app: **Settings → Check for updates**.

## Checksums

Every release asset is listed in `checksums.txt`; the Windows installers and tray
executables have their own `installer-checksums.txt`. Verify a download with:

```powershell
Get-FileHash .\handdrop-setup_1.3.1_windows_amd64.exe -Algorithm SHA256
```
