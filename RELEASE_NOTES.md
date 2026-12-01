# HandDrop 1.3.3

**One photo, then the next, then the end.**

The phone no longer hands you a sheet of buttons and hopes. It shows the photo
at the size it will be saved, **Save** puts that one in the gallery and the next
one takes its place. When there is nothing left to save, **Finish** ends the
hand-off and the PC says so with a short toast over the window — the two ends of
the transfer finally agree on when it is over.

Above twelve photos the page still hands over one ZIP, because a phone browser
will not start twenty downloads; it now keeps a quiet link back to the
single-photo flow for anyone who wants the control.

- **Save is a rhythm, not a wall.** Arrows move through the batch, the counter
  stays honest, and the hint names the gesture the device actually has: press
  and hold on iOS, **Save** on Android.
- **HEIC inside the archive is a JPEG.** A large iPhone batch used to arrive on
  Android as files the gallery could not open. The archive now carries the same
  full-resolution JPEG the single-photo path serves.
- **The fifth upload waits, then says so.** Four batches are written at once;
  a fifth gets a clear retryable answer after a short wait instead of making
  every transfer slower.
- **Discarding the last photo is an end, not an error.** Reloading that code
  shows "Nothing left to save" instead of a phantom photo, and the photo route
  answers 410 where it used to index an empty batch.
- **A session token ends after twenty-four hours**, even while it is in use.
- **Smaller fixes:** the Finish note says what Finish does; the direct-link
  dialog explains a missing network connection in words; CI now analyses the
  Windows-only code and tests the ZIP writer.

## Install

Windows x64 installer: [handdrop-setup_1.3.3_windows_amd64.exe](https://github.com/PedroNascimento09/HandDrop/releases/download/v1.3.3/handdrop-setup_1.3.3_windows_amd64.exe)

Windows arm64 installer: [handdrop-setup_1.3.3_windows_arm64.exe](https://github.com/PedroNascimento09/HandDrop/releases/download/v1.3.3/handdrop-setup_1.3.3_windows_arm64.exe)

Portable builds: [x64 zip](https://github.com/PedroNascimento09/HandDrop/releases/download/v1.3.3/handdrop_1.3.3_windows_amd64.zip) · [x64 tray](https://github.com/PedroNascimento09/HandDrop/releases/download/v1.3.3/handdrop-tray_windows_amd64.exe)

No administrator rights are needed. An existing installation can update from the
app: **Settings → Check for updates**.

## Checksums

Every release asset is listed in `checksums.txt`; the Windows installers and tray
executables have their own `installer-checksums.txt`. Verify a download with:

```powershell
Get-FileHash .\handdrop-setup_1.3.3_windows_amd64.exe -Algorithm SHA256
```
