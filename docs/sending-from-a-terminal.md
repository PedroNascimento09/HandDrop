# Send from a terminal: `handdrop send` or curl

`handdrop send` creates the same PC-to-phone batch as dropping files on the
window. HandDrop must be running on the PC.

```bash
handdrop send photo.jpg video.mp4
# prints the phone URL and a QR in the terminal
handdrop send --wait ./Trip
# waits until the phone finishes (default timeout 5m, --timeout 10m)
handdrop send --text "https://example.com"
# sends a text note or link as a .txt file
handdrop send --text "do not forget the charger" ./Trip
# a note and files in the same batch
```

## Version, help and shell completion

```bash
handdrop --version          # or: handdrop version
handdrop help               # every command and the run flags
handdrop completion bash    # also: zsh, fish, powershell
```

`handdrop completion bash` prints the script on stdout; add it to your shell
profile from there (for example `handdrop completion bash > ~/.local/share/bash-completion/completions/handdrop`).

For the Explorer right-click menu, run `scripts/install-context-menu.ps1`
(user scope, no admin). Remove it with `-Remove`.

## Receive from a terminal

```bash
handdrop receive                       # code + QR, saves to the app's receive folder
handdrop receive --folder D:\Photos\Trip
handdrop receive --zip --timeout 20m   # one archive instead of loose files
```

HandDrop must be running on the PC. The command prints a receive code and a
QR, waits for one phone batch, and saves it when the phone finishes. If
**Auto-save** is on, the server already saved the batch and the command just
reports where it landed. Ctrl+C cancels the code.

## PC to PC from a terminal

```bash
handdrop beam "Ana PC" photo.jpg ./Trip
handdrop beam HandDrop-7f3a photo.jpg   # the id works too
```

The other PC must run HandDrop on the same Wi-Fi (or be paired from an
earlier session, even when discovery cannot see it now). Someone accepts the
offer once on that PC. The command shows `Waiting for Ana PC to accept…`,
then percentage and bytes, and exits non-zero on a refusal, a failure or the
timeout (`--timeout 3m` by default).

## See what arrived

```bash
handdrop history            # newest 20 rows: time, size, source, name
handdrop history --limit 5
handdrop history --json     # the raw answer from /api/history
```

A row whose file was moved or deleted on disk is marked `(missing)`.

`status`, `history`, `send --wait` and `watch` find the server even when the
port fell back, and they work on plain HTTP and on HTTPS: the loopback probe
tries HTTPS first and falls back to HTTP.

Everything below is the curl equivalent, with no extra install.

## Find the PC

```bash
./handdrop discover -timeout 5s
# HandDrop  http://192.168.1.99:8778  version 0.1.6
```

The address the window is talking to is `http://127.0.0.1:8778/` (local route). The
Access PIN is never advertised; its owner chooses it in **Settings → Security
mode**.

## PC shares a file (same as dropping it on the window)

```bash
# loopback only; another machine gets a deliberate 403
curl -F "file=@photo.jpg" http://127.0.0.1:8778/api/share/upload
curl http://127.0.0.1:8778/api/state
```

## Phone / laptop downloads (same as the QR + PIN flow)

```bash
BASE=http://192.168.1.99:8778
PIN=123456   # placeholder: use the PIN chosen on the PC

# 1. Exchange the PIN for HttpOnly session and trusted-device cookies.
#    Five wrong attempts trigger a two-minute block for that client.
curl -c jar.txt -H 'Content-Type: application/json' \
  -d "{\"pin\":\"$PIN\"}" "$BASE/api/pin"

# 2. List what the PC shared. The session cookie authenticates this request.
curl -b jar.txt "$BASE/api/files"

# 3. Download a file by the id returned in file.url. The cookie travels too.
curl -b jar.txt -O "$BASE/f/<id>"

# Optional: request a 1024 px JPEG preview instead of the original.
curl -b jar.txt -o preview.jpg "$BASE/f/<id>?preview=1"
```

## Phone uploads to the PC (same as the Send tab)

```bash
# One file per request: raw body, filename in X-Filename (URL-encoded).
curl -b jar.txt --data-binary @IMG_2231.jpg \
  -H 'Content-Type: image/jpeg' \
  -H 'X-Device: Android' \
  -H 'X-Filename: IMG_2231.jpg' \
  "$BASE/api/upload"
```

A duplicate inside the same shared batch answers `409 {"error":"duplicate"}`.
A file over 32 GiB, or a batch over 1,000 files, is refused before the bytes are
written to disk.

## Share with another laptop (Access PIN)

```bash
curl -b jar.txt "$BASE/api/share"
# {"ok":true,"address":"http://192.168.1.99:8778","url":"...?t=..."}
```

Say the PIN out loud; the other laptop opens the address, enters the PIN and
downloads. Same network only: there is no cloud relay, which is what keeps the
project free.
