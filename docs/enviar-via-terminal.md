# Send from a terminal: curl instead of a `fotoshare send` command

There is deliberately no `fotoshare send` command or Explorer/Finder context
menu item: each would need a separate installer per OS.
Everything they would do is an HTTP POST, which `curl` can already do with no
extra install.

## Find the PC

```bash
./fotoshare discover -timeout 5s
# FotoShare  http://192.168.1.99:8778  version 0.3.0
```

The address is also shown at `http://127.0.0.1:8778/desktop/` (local route). The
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

# Optional: request a 512 px JPEG preview instead of the original.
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
A file over 2 GiB, or a batch over 1,000 files, is refused before the bytes are
written to disk.

## Share with another laptop (Access PIN)

```bash
curl -b jar.txt "$BASE/api/share"
# {"ok":true,"address":"http://192.168.1.99:8778","url":"...?t=..."}
```

Say the PIN out loud; the other laptop opens the address, enters the PIN and
downloads. Same network only: there is no cloud relay, which is what keeps the
project free.
