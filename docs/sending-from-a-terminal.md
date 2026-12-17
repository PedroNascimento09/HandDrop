# Send from a terminal: `handdrop send` or curl

`handdrop send` creates the same PC-to-phone batch as dropping files on the
window. HandDrop must be running on the PC.

```bash
handdrop send photo.jpg video.mp4
# prints the phone URL and a QR in the terminal
handdrop send --wait ./Trip
# waits until the phone finishes (default timeout 5m, --timeout 10m)
```

For the Explorer right-click menu, run `scripts/install-context-menu.ps1`
(user scope, no admin). Remove it with `-Remove`.

Everything below is the curl equivalent, with no extra install.

## Find the PC

```bash
./handdrop discover -timeout 5s
# HandDrop  http://192.168.1.99:8778  version 0.1.1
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
