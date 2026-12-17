# Configuration

HandDrop reads `config.json` from the user config directory:

| System | Path |
|---|---|
| Windows | `%AppData%\HandDrop\config.json` |
| Linux | `~/.config/HandDrop/config.json` |
| macOS | `~/Library/Application Support/HandDrop/config.json` |

A missing or invalid value falls back to its default. Command-line flags start from these values and override them for that run.

## Flags

| Flag | Meaning |
|---|---|
| `-lan=false` | Keep the server on this machine only. The network is open by default because phones need it. |
| `-port 8778` | Change the HTTP port. |
| `-dir ~/Downloads/HandDrop` | Change where received files are saved. |
| `-announce` | Announce the service with mDNS. On by default. |
| `-browser` | Open the app in the default browser instead of its own Win32 window. |
| `-window=false` | No window at all: serve and print the address. Useful for a headless server or a remote shell. |

The network is open by default because that is the point of the app. `-lan=false` binds to loopback, and the local-only routes then refuse every other address.

## Settings

| Key | Default | Effect |
|---|---|---|
| `port` | `8778` | Port the server listens on. |
| `bind_lan` | `true` | Accept phones from the network; `false` keeps it on loopback. |
| `hotkey` | `Ctrl+Shift+V` | Global Send shortcut. Editable by pressing the new keys in Settings (Windows, `-tags native`). |
| `receive_hotkey` | `Ctrl+Shift+R` | Global Receive shortcut. Editable the same way. |
| `destination` | `~/Downloads/HandDrop` | Where received files are saved. |
| `receive_folder` | `""` | Folder chosen in Settings or the Save dialog; empty uses `destination`. |
| `security_mode` | `false` | Ask for the Access PIN on the phone after a QR is read. The PC's local Save is loopback-only and does not ask again. |
| `security_pin_hash` | `""` | Salted scrypt hash of the six-digit Access PIN. Set through Settings; never edit by hand. |
| `security_pin_salt` | `""` | Random salt paired with `security_pin_hash`. |
| `receive_zip` | `false` | Remember **One ZIP file** for the next receive code. |
| `session_minutes` | `10` | Idle minutes before the session expires. |
| `drop_minutes` | `5` | Minutes a QR code stays valid, in either direction. |
| `remember_days` | `30` | Days a linked phone stays linked before it must scan again. Trusted browser cookies last only while HandDrop is running. |
| `device_name` | `HandDrop` | Name shown inside HandDrop only: on phone pages and to other HandDrop PCs (1–32 characters, edited in Settings → PC name). Never announced over mDNS or returned by `/health`. |

## Logs

HandDrop is usually started by double-clicking an executable, so there is no console to read. It writes `handdrop.log` beside `config.json` (for example `%AppData%\HandDrop\handdrop.log`), keeps one previous generation as `handdrop.log.1` when the file passes 1 MB, and still mirrors everything to stderr for a terminal launch.

**Settings → Open logs** opens the file. The same path appears in `/api/state` as `log_file`. Nothing is sent anywhere: the file leaves the PC only if you attach it to a bug report.

## The only outbound request

Everything HandDrop does happens on your network. The one exception is the update check: every fifteen minutes the server asks GitHub for the latest release, and when a newer release has its installer and checksum, it downloads and verifies that installer in the background so the update card only asks to restart. No file, phone name or usage data is sent, and without internet the check fails quietly while every other feature keeps working. Nothing is uploaded for you and there is no telemetry.

## Theme, save and security

- The **sun/moon switch** changes the whole app between the cool-paper light and deep-ink dark palettes, both with the same ink-blue accent. The choice is stored in `config.json` and mirrored to every phone page through `/theme.js`. A phone's own toggle still overrides it for that visit; a reload follows the PC again.
- **Receive → Save** is a real confirmation. Staged files appear first with **Save** and **Discard**. **Save** opens the native folder picker with the remembered folder as its starting point; the selected folder is stored in `receive_folder`. With no choice, the default is `destination`.
- **Settings → Security mode** is off by default. The Access PIN field is masked and always starts empty; the PIN is never rendered on screen. Choose six digits and press **Save PIN**. Only its salted scrypt hash is written to `config.json`. With the mode on, a phone that reads either QR is asked for the PIN before it can continue. The PC's Save is local-only, so it does not ask again. Changing the PIN or turning Security mode on clears old remembered browser cookies.

## mDNS discovery

`-announce` is on by default. Another machine on the same network can find the server without typing an address:

```bash
./handdrop discover
HandDrop  http://192.168.1.99:8778  version 0.1.1
```

The mDNS instance is the neutral `HandDrop-<first 8 id characters>` and its TXT record carries `private=1`, `version` and `id` — never the chosen PC name. Other HandDrop PCs ask `GET /api/peer` (`app`, `id`, `name`) for the friendly name, which is why only HandDrop clients show it. `/health` no longer carries `pc`, and `/api/session` returns `pc` only to a known client (local window, trusted device or valid session).

Discovery is best effort. If another responder already owns UDP 5353, the log and `/api/state` say that the port is probably held by Bonjour/Windows, another HandDrop or a VPN, and point to the QR code or the direct LAN URL as the working alternative. The PIN is never advertised over mDNS.

[Back to the README](../README.md)

## HTTPS and watched folders

- `"https": true` in `config.json` serves the same pages over TLS with a self-signed certificate generated beside `config.json` (`handdrop.crt`, `handdrop.key`). The QR points at `https://`. Phones show a one-time warning for the self-signed cert. Off by default.
- `"watch_folders": ["/path/to/folder"]` sends new stable files to the phone as a drop every 4 seconds. Files younger than 2 seconds or still growing are skipped.
