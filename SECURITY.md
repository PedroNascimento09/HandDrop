# Security

FotoShare moves files between devices on the same local network. There is no
server to trust and no telemetry. This document says exactly what is protected
and what is not.

## Reporting a problem

Open a private report through GitHub Security Advisories, or email the address
listed on the repository profile. Please do not open a public issue for
something that lets another device read files it should not.

Include the version, the operating system, and the smallest reproduction you
can manage.

## Threat model

| Who | What they can do | What stops them |
|---|---|---|
| Someone on the same WiFi who saw the QR on screen | Read the shared files | This is intended without Security mode: seeing the screen is the permission. With Security mode on, that person still needs the Access PIN. |
| Someone who photographs a QR while Security mode is on | Try to open the batch or receive code | The PIN is never in the QR or on screen; any phone that knows it can join, and five wrong tries block only that phone for two minutes |
| Someone on the same WiFi who guesses the address | Nothing | The root page has no listing; every file route needs the token |
| Someone who tries tokens | Nothing practical | 128 bit random token, compared in constant time |
| Someone who tries Access PINs | A few attempts | Five attempts per phone attempt-cookie (or source address when cookies are unavailable), then a two minute block for that identity only; the PIN itself does not change |
| A linked phone | Upload photos into the destination folder | A revocable 32-byte cookie, upload-only, with a sliding expiry |
| A malicious website open on the PC | Nothing useful | State, sharing, folder and QR routes require a loopback peer, a loopback/known `Host`, a same-origin `Origin` when the browser sends one, and no proxy-forwarded headers |
| Someone sniffing the WiFi | Read the traffic | Nothing. Traffic is plain HTTP; do not use FotoShare on a network you do not trust |

## Plain HTTP is a deliberate trade

The QR must be readable by any phone camera without installing a certificate,
so the default is HTTP. On a home network this is the same trust you already
give the router. On shared or public networks it is not enough.

If you need encryption on the wire, use a private overlay network so the traffic
never touches the WiFi. FotoShare does not trust reverse-proxy forwarding
headers: any `Forwarded`, `X-Forwarded-For` or `X-Real-IP` header makes the
request look remote, and the local-only routes reject it. Running it behind a
proxy is therefore unsupported rather than quietly insecure.

## What the server refuses

- File names containing path separators or parent references.
- Extensions outside the allowlist, and extensions that disagree with the actual first bytes of the file.
- Bodies larger than 2 GiB and batches above 1,000 files.
- Requests with a missing or expired token.
- Uploads from a phone whose pairing cookie is missing, expired or revoked.
- Inline serving of active content such as HTML or SVG as a top-level document;
  those files are forced to download, while images, audio and video may be
  displayed inline.
- Requests to local-only routes from any address that is not loopback, including the QR image, which encodes the session token.
- Local-only requests with a foreign `Host` or `Origin`, a cross-site
  `Sec-Fetch-Site`, or any `Forwarded` / `X-Forwarded-For` / `X-Real-IP`
  header.
- The mDNS announcement deliberately omits the Access PIN and the session URL.
  Discovering the service name never hands anyone a credential.
- A QR token or session cookie alone does not open shared files, uploads or a
  drop/receive code while Security mode is on: each also needs a trusted-device
  cookie obtained with the Access PIN (and each code needs its own PIN proof).
  Changing the PIN, enabling Security mode or resetting the session revokes
  every remembered browser.

## What the server keeps

Sessions live in memory. Shared files live in a temporary folder that is
deleted when the session is reset or the process exits. Trusted browser
identifiers live in memory only, last for the lifetime of the process and die
with the session token. The six-digit Access PIN is persisted only as a salted
scrypt hash in `config.json`; a legacy plaintext `security_pin` is migrated on
load and cleared. Linked-phone hashes live in `paired.json` under the user
config directory: one SHA-256 hash per phone, sliding with use and revocable,
with the token itself never written there. Received files stay in the
destination folder until you delete them.

## Supported versions

The latest release receives fixes. Older releases are not maintained.
