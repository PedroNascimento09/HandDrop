# HandDrop 1.3.2

**The answer appears where the question was asked.**

Settings reports what it just did — "HandDrop is up to date.", "PIN saved.", an
error from choosing a folder — on the window's footer line. That line has a
notice at its left end and the standing promise at its right, so the message
about the link you had just pressed turned up at the opposite corner of the
screen from the link itself.

This release puts it directly under **Check for updates**: on the Settings page
the message takes the right end of the footer, and the slogan steps aside while
it is showing. Nothing else moved — the pane's own footer line is 24 units tall
and the PIN row reaches it on a short window, which is why the message lives in
the window's footer band rather than inside the pane.

- **Settings**: the result of an action is drawn at the right end of the footer
  line, under the link that ran it, in the accent colour (or the error colour
  when it failed).
- **Other panes**: unchanged — their notices keep the left end of the footer.
- A test now holds the message to the footer band *and* to the right half of the
  line, so it cannot drift back to the far corner or into the pane.

## Install

Windows x64 installer: [handdrop-setup_1.3.2_windows_amd64.exe](https://github.com/PedroNascimento09/HandDrop/releases/download/v1.3.2/handdrop-setup_1.3.2_windows_amd64.exe)

Windows arm64 installer: [handdrop-setup_1.3.2_windows_arm64.exe](https://github.com/PedroNascimento09/HandDrop/releases/download/v1.3.2/handdrop-setup_1.3.2_windows_arm64.exe)

Portable builds: [x64 zip](https://github.com/PedroNascimento09/HandDrop/releases/download/v1.3.2/handdrop_1.3.2_windows_amd64.zip) · [x64 tray](https://github.com/PedroNascimento09/HandDrop/releases/download/v1.3.2/handdrop-tray_windows_amd64.exe)

No administrator rights are needed. An existing installation can update from the
app: **Settings → Check for updates**.

## Checksums

Every release asset is listed in `checksums.txt`; the Windows installers and tray
executables have their own `installer-checksums.txt`. Verify a download with:

```powershell
Get-FileHash .\handdrop-setup_1.3.2_windows_amd64.exe -Algorithm SHA256
```
