# HandDrop 0.1.2

**Updates you can watch, then choose to restart.**

HandDrop 0.1.2 makes the built-in updater visible. When a newer release is available, the app downloads the installer with a live progress bar, verifies its SHA-256 checksum, and waits for you at **READY TO RESTART**. Clicking **Restart now** starts the verified installer, closes the old window and relaunches the new build. A failed download says why and offers **Try again**.

## What changed

### A visible update

- The update card names the release and shows the bytes received against the installer size, for example **1.0 MB of 5.2 MB**, with a progress bar.
- The installer is downloaded to the user's cache and checked against the release's `installer-checksums.txt` before the restart button is enabled.
- **READY TO RESTART** means the verified file is on disk. **Restart now** starts the silent installer with `/CLOSEAPPLICATIONS` and `/RELAUNCH`; the new build opens without a separate download.
- The card distinguishes checking, downloading, verifying, ready and failed states, and shows the checksum or download error instead of claiming success.

### A smaller checkout, with honest history

- The generated visual-audit frames are untracked, so a fresh checkout is small. The full history still contains them; a shallow clone avoids downloading that history.

## Install

Windows x64 installer: [handdrop-setup_0.1.2_windows_amd64.exe](https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.2/handdrop-setup_0.1.2_windows_amd64.exe)

Windows arm64 installer: [handdrop-setup_0.1.2_windows_arm64.exe](https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.2/handdrop-setup_0.1.2_windows_arm64.exe)

Portable builds: [x64 zip](https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.2/handdrop_0.1.2_windows_amd64.zip) · [arm64 zip](https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.2/handdrop_0.1.2_windows_arm64.zip)

No administrator rights are needed. Existing installations can update from the app: open **Settings → Updates**, or wait for the release card.

## Checksums

Every release asset is listed in `checksums.txt`; the Windows installers have their own `installer-checksums.txt`. Verify a download with:

```powershell
Get-FileHash .\handdrop-setup_0.1.2_windows_amd64.exe -Algorithm SHA256
```
