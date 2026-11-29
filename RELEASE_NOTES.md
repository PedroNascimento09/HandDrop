# HandDrop 0.1.1

**The release that works when there is no shared router.**

HandDrop 0.1.1 adds a Windows **direct link**: a private Wi-Fi network created by the PC, with a random name and password, for the guest network, the different room, or the place with no router at all. It also makes the transport visible, recovers from a hotspot left behind by a crash, and waits for the network to be reachable before it shows the first QR.

## Highlights

### Direct link

**Settings → Direct link → Create direct link** starts a Windows Mobile Hotspot with a random WPA2 SSID and password, draws a Wi-Fi QR for the phone, and points every new Send or Receive code at `192.168.137.1`. The phone joins that network and scans the normal HandDrop code; it does not need your router or an internet connection.

The link is explicit: HandDrop never starts a hotspot in the background. **Stop direct link** restores the LAN address, and quitting the app does the same.

### A transport you can read at a glance

The connection strip now names the path the photos are using. A code opened over the direct network says **CONNECTED · HANDDROP HOTSPOT** (or **READY · DIRECT LINK** before the scan), while the shared-Wi-Fi flow keeps **READY TO CONNECT** and **CONNECTED**. The shared phases live in `internal/connection`, so both directions speak the same language.

### Recovery after a crash

A `HandDrop-*` hotspot from a previous run is recognised as stale. **Create direct link** stops it and creates a fresh network with a new password; **Stop direct link** can take it down directly, instead of sending you to Windows Settings. Shutdown also cleans up a link the app owns.

### Readiness before the first scan

`POST /api/hotspot/start` now waits until the new address actually accepts a TCP connection before it reports the network as ready. The first QR scan cannot open a page that times out. If the network does not come up, the hotspot is stopped, the LAN base is restored, and the API returns `409` with a clear error.

### Delivery progress that stays honest

The phone's save page acknowledges the download, the share sheet, or the gallery load. The PC card shows byte progress while the originals are served, then **READY ON PHONE** and **HAND-OFF COMPLETE**. It never claims that the phone's Photos app has indexed the file.

## Everything since 0.1.0

- Direct link on Windows, with a Wi-Fi QR, random WPA2 credentials and LAN restoration.
- Honest transport states in both UI directions (`internal/connection`).
- Stale-hotspot detection, recovery and cleanup.
- A TCP readiness probe before the direct link is announced as ready.
- Visible delivery progress and completion on the PC card.
- A redesigned README led by the HandDrop mark, new desktop and phone screenshots, and the detailed configuration and limits moved into `docs/`.
- The generated visual-audit frames are no longer tracked, so a fresh checkout stays small; the full history still contains them, and a shallow clone avoids downloading that history.

## Install

Windows, one command in PowerShell once the winget package is merged:

```powershell
winget install HandDrop.HandDrop
```

Until then, use the installer from the release page:

- `handdrop-setup_0.1.1_windows_amd64.exe` for Intel and AMD PCs
- `handdrop-setup_0.1.1_windows_arm64.exe` for Windows on Arm
- `handdrop_0.1.1_windows_amd64.zip` / `handdrop_0.1.1_windows_arm64.zip` for a portable copy

macOS and Linux run the same server from the release archives (`handdrop_0.1.1_darwin_*` and `handdrop_0.1.1_linux_*`); they have no native PC window yet.

Upgrading from 0.1.0 keeps `config.json`, linked phones and the chosen folder. There is no migration step.

## Verify the download

The release page includes `checksums.txt` for the archives and `installer-checksums.txt` for the Windows installers. On Windows:

```powershell
Get-FileHash .\handdrop-setup_0.1.1_windows_amd64.exe -Algorithm SHA256
```

Compare the value with the matching line in `installer-checksums.txt`.

## Notes

- The direct link is WPA2 at the radio layer. It is not end-to-end encryption: HandDrop still speaks HTTP inside that private network, and the PC is the access point. Stop the link when the hand-off is done.
- The winget package for this release is generated in `packaging/winget/` and follows the published installer hashes.
- The macOS and Linux builds are server builds. The Windows build is the full app: Win32 window, tray icon and both global hotkeys.
