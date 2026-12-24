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

`handdrop help` lists every command and run flag, `handdrop version` (or `handdrop --version`) prints the build number, and `handdrop completion bash` (also `zsh`, `fish` or `powershell`) prints a shell completion script. The subcommands are covered in [sending from a terminal](sending-from-a-terminal.md).

## Settings

| Key | Default | Effect |
|---|---|---|
| `schema_version` | `1` | Layout number of the file, written on every save so a future migration can tell an old file from a new one. |
| `port` | `8778` | Port the server listens on. |
| `bind_lan` | `true` | Accept phones from the network; `false` keeps it on loopback. A saved value is kept across restarts; pass `-lan` to override it for one run. |
| `hotkey` | `Ctrl+Shift+V` | Global Send shortcut. Editable by pressing the new keys in Settings. |
| `receive_hotkey` | `Ctrl+Shift+R` | Global Receive shortcut. Editable the same way. |
| `destination` | `~/Downloads/HandDrop` | Where received files are saved. |
| `receive_folder` | `""` | Folder chosen in Settings or the Save dialog; empty uses `destination`. |
| `phone_folders` | `{}` | Per-phone folders: maps a linked phone's id to the folder its batches and chunked uploads save into. Empty or missing keeps `receive_folder` (or `destination`). Edited in Settings → Phones (**Change** / **Reset**); forgetting the phone removes its entry. |
| `security_mode` | `false` | Ask for the Access PIN on the phone after a QR is read. The PC's local Save is loopback-only and does not ask again. |
| `security_pin_hash` | `""` | Salted scrypt hash of the six-digit Access PIN. Set through Settings; never edit by hand. |
| `security_pin_salt` | `""` | Random salt paired with `security_pin_hash`. |
| `receive_zip` | `false` | Remember **One ZIP file** for the next receive code. |
| `auto_save` | `false` | **Auto-save** in Settings: save each finished phone batch straight into the receive folder without waiting for Save. A failed save leaves the batch pending. |
| `disable_update_check` | `false` | **Update checks** off in Settings: the background question to GitHub is skipped. The manual **Check for updates** link still asks on demand. |
| `start_with_windows` | `false` | **Start with Windows**: a current-user `Run` entry (`HKCU\Software\Microsoft\Windows\CurrentVersion\Run`, value `HandDrop`) opens the app at sign-in. No administrator rights are needed. |
| `close_to_tray` | `false` | **Close to the tray**: the X button hides the window and the server keeps running in the notification area, so open phone links stay up. Tray → Quit still exits. |
| `context_menu` | `false` | **Explorer right-click menu**: writes a current-user entry at `HKCU\Software\Classes\*\shell\HandDropSend` labeled "Send to phone via HandDrop", running `"handdrop.exe" send "%1"`. No administrator rights are needed; a refused registry write leaves the switch where it was. |
| `session_minutes` | `10` | Idle minutes before the session expires. |
| `drop_minutes` | `5` | Minutes a QR code stays valid, in either direction. |
| `remember_days` | `30` | Days a linked phone stays linked before it must scan again. Trusted browser cookies last only while HandDrop is running. |
| `device_name` | this PC's name | Name shown inside HandDrop only: on phone pages and to other HandDrop PCs (1–32 characters, edited in Settings → PC name). Never announced over mDNS or returned by `/health`. |

## Logs

HandDrop is usually started by double-clicking an executable, so there is no console to read. It writes `handdrop.log` beside `config.json` (for example `%AppData%\HandDrop\handdrop.log`), keeps one previous generation as `handdrop.log.1` when the file passes 1 MB, and still mirrors everything to stderr for a terminal launch.

**Settings → Open logs** opens the file. The same path appears in `/api/state` as `log_file`. Nothing is sent anywhere: the file leaves the PC only if you attach it to a bug report.

## The only outbound request

Everything HandDrop does happens on your network. The one exception is the update check: every fifteen minutes the server asks GitHub for the latest release, and when a newer release has its installer and checksum, it downloads and verifies that installer in the background so the update card only asks to restart. No file, phone name or usage data is sent, and without internet the check fails quietly while every other feature keeps working. Nothing is uploaded for you and there is no telemetry.

## Theme, save and security

- The **sun/moon switch** changes the whole app between the cool-paper light and deep-ink dark palettes, both with the same ink-blue accent. The choice is stored in `config.json` and mirrored to every phone page through `/theme.js`. A phone's own toggle still overrides it for that visit; a reload follows the PC again.
- **Receive → Save** is a real confirmation. Staged files appear first with **Save** and **Discard**. **Save** opens the native folder picker with the remembered folder as its starting point; the selected folder is stored in `receive_folder`. With no choice, the default is `destination`.
- **Settings → Phones** lists every linked phone with where its files go: **Saves to** shows the default (**Same as this PC**, meaning the receive folder) or the phone's own folder. **Change** opens the folder picker without changing the default receive folder; **Reset** (only shown when a folder of its own is set) returns the phone to the default. Uploads from that phone, including chunked large files, land in its folder with the same permanent duplicate check.
- **Send text or a link** sits at the right end of the line under the Send sheet. It opens a card with one field: type a note or paste a link (Paste or Ctrl+V), then press Enter or **Send to phone**. The note becomes a timestamped `.txt` drop with the same QR, lifetime and phone page as a file batch, and the phone page shows it with its copy-text action. The limit is 4,000 characters.
- **Copy diagnostics** in Settings → App puts a plain-text report on the clipboard: version, platform, the switches and the preview counters. It never carries file names, paths, device ids or addresses, so it is safe to paste into a public issue.
- **Settings → Security mode** is off by default. The Access PIN field is masked and always starts empty; the PIN is never rendered on screen. Choose six digits and press **Save PIN**. Only its salted scrypt hash is written to `config.json`. With the mode on, a phone that reads either QR is asked for the PIN before it can continue. The PC's Save is local-only, so it does not ask again. Changing the PIN or turning Security mode on clears old remembered browser cookies.

## mDNS discovery

`-announce` is on by default. Another machine on the same network can find the server without typing an address:

```bash
./handdrop discover
HandDrop  http://192.168.1.99:8778  version 0.1.1
```

The mDNS instance is the neutral `HandDrop-<first 8 id characters>` and its TXT record carries `private=1`, `version` and `id` — never the chosen PC name. Other HandDrop PCs ask `GET /api/peer` (`app`, `id`, `name`) for the friendly name, which is why only HandDrop clients show it. `/health` no longer carries `pc`, and `/api/session` returns `pc` only to a known client (local window, trusted device or valid session).

Discovery is best effort. If another responder already owns UDP 5353, the log keeps the technical detail (Bonjour/Windows, another HandDrop or a VPN), while the window, the terminal banner and `/api/state` say in plain words that automatic discovery is off and point to the QR code or the typed address as the working alternative. The PIN is never advertised over mDNS.

[Back to the README](../README.md)

## HTTPS and watched folders

- `"https": true` in `config.json` (or the **HTTPS** switch in Settings) serves the same pages over TLS with a self-signed certificate generated beside `config.json` (`handdrop.crt`, `handdrop.key`). The QR points at `https://`. Phones show a one-time warning for the self-signed cert, and the certificate is renewed when the PC's LAN address changes. The switch takes effect on the next start; `/api/state` reports `https` (the saved choice) and `https_active` (whether this listener is really on TLS), and the Settings row says which one you have. With HTTPS on, cookies carry `Secure`, and the window, tray, CLI and Beam accept the local certificate through their own transport while the release check still verifies GitHub's TLS. Off by default.
- `"watch_folders": ["/path/to/folder"]` sends new stable files to the phone as a drop every 4 seconds. Files younger than 2 seconds or still growing are skipped.
