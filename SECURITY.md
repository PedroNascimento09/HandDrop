# Security

HandDrop moves files between devices on the same local network. There is no
server to trust and no telemetry. On Windows, a phone without the shared Wi-Fi
can join a temporary direct network created by the PC. This document says
exactly what is protected and what is not.

## Reporting a problem

Open a private report through [GitHub Security Advisories](https://github.com/PedroNascimento09/HandDrop/security/advisories/new), or email the address listed on the repository profile. Please do not open a public issue for something that lets another device read files it should not. That keeps the vulnerability report private until a fix ships.

Include the version, the operating system, and the smallest reproduction you can manage. We treat vulnerability reports as confidential until the disclosure note ships with the fix, and we aim to acknowledge a report within three days.

## Threat model

| Who | What they can do | What stops them |
|---|---|---|
| Someone on the same WiFi who saw the QR on screen | Read the shared files | This is intended without Security mode: seeing the screen is the permission. With Security mode on, that person still needs the Access PIN. |
| Someone who photographs a QR while Security mode is on | Try to open the batch or receive code | The PIN is never in the QR or on screen; any phone that knows it can join, and five wrong tries block only that phone for two minutes |
| Someone on the same WiFi who guesses the address | Nothing | The root page has no listing; every file route needs the token |
| Someone who tries tokens | Nothing practical | 128 bit random token, compared in constant time |
| Someone who tries Access PINs | A few attempts | Five attempts per phone attempt-cookie (or source address when cookies are unavailable), then a two minute block for that identity only; a shared ceiling of forty wrong PINs from any mix of phones in ten minutes pauses every PIN door for one two-minute cooldown; the PIN itself does not change |
| A linked phone | Upload files into the destination folder | A revocable 32-byte cookie, upload-only, with a sliding expiry |
| A malicious website open on the PC | Nothing useful | State, sharing, folder and QR routes require a loopback peer, a loopback/known `Host`, a same-origin `Origin` when the browser sends one, and no proxy-forwarded headers |
| Someone sniffing the WiFi | Read the traffic | Nothing on a normal LAN. On a direct link, WPA2 protects the radio between the phone and the PC; the HTTP traffic inside that private network is not additionally encrypted |
| A nearby device without the direct-link password | Join the private network or read its traffic | WPA2 with a random 16-character password generated for that session. The password is shown only in the PC's loopback-only state/dialog |
| A phone that knows the direct-link password | Reach the same HandDrop pages as a LAN phone | The same 128-bit code tokens, optional Access PIN and local-only PC routes apply; the direct link adds a network boundary, it does not bypass the application checks |
| An unknown PC offers files (Beam) | Save anything on this PC | Nothing is saved until someone clicks Accept; accepting pairs that PC with a 128-bit token stored only as a SHA-256 hash |
| A PC that joined a Beam link | Send without a click | Joining alone saves nothing: the host validates the invite against its live hotspot, and the usual Accept and pairing rules still apply |
| Someone who copies a Beam invite code | Join the private link | The code carries the WPA2 password, so treat it like the direct-link password; it stops working when the host stops the link |

## Plain HTTP is a deliberate trade

The QR must be readable by any phone camera without installing a certificate,
so the default is HTTP. On a home network this is the same trust you already
give the router. On shared or public networks it is not enough.

The **Direct link** is different at the Wi-Fi layer: Windows Mobile Hotspot uses
WPA2, so a device that is not on that private network cannot read the radio
traffic without the random password. That is link encryption, not end-to-end
encryption: the PC is the access point and terminates the HTTP connection. Turn
the direct link off when the hand-off is finished; HandDrop does that itself
when you quit.

If you need encryption on the wire on a normal LAN, use a private overlay network
so the traffic never touches the WiFi. HandDrop does not trust reverse-proxy forwarding
headers: any `Forwarded`, `X-Forwarded-For` or `X-Real-IP` header makes the
request look remote, and the local-only routes reject it. Running it behind a
proxy is therefore unsupported rather than quietly insecure.

## Verifying a download

A signature proves the installer came from this project and was not modified
after signing; the release checksums prove the bytes match the published list.
Check the signature before running an installer that did not come straight from
the release page:

```powershell
Get-AuthenticodeSignature .\handdrop-setup_<version>_windows.exe | Format-List Status, SignerCertificate
```

`Status` must be `Valid`. An unsigned build looks the same as one whose
signature was stripped, so treat an unexpected `NotSigned` as a reason to
download again from the release page rather than a warning to click through.

The in-app update path checks the installer twice. It compares the SHA-256 with
the release's `installer-checksums.txt`, and on Windows it also asks
`WinVerifyTrust` whether the signature is trusted; a signature that exists but
does not verify aborts the update before the installer starts. Because current
builds are unsigned, an update from these releases still rests on the checksum,
which is why the release page is the only supported source for an update.

Hashes and build-provenance attestations cover the bytes even while a release
is unsigned; `scripts/verify-download.ps1` checks all three signals at once and
[docs/verifying-a-download.md](docs/verifying-a-download.md) explains what each
one proves. The project is eligible for free signing through SignPath
Foundation, and [docs/internal/code-signing.md](docs/internal/code-signing.md) records the exact
status of that application.

## What the server refuses

- File names containing path separators or parent references.
- Extensions outside the allowlist, and extensions that disagree with the actual first bytes of the file.
- Bodies larger than 32 GiB and batches above 1,000 files.
- Requests with a missing or expired token.
- Uploads from a phone whose pairing cookie is missing, expired or revoked.
- Inline serving of active content such as HTML or SVG as a top-level document;
  those files are forced to download, while images, audio and video may be
  displayed inline.
- Requests to local-only routes from any address that is not loopback, including the QR image, which encodes the session token.
- Local-only requests with a foreign `Host` or `Origin`, a cross-site
  `Sec-Fetch-Site`, or any `Forwarded` / `X-Forwarded-For` / `X-Real-IP`
  header.
- The mDNS announcement deliberately omits the Access PIN, the session URL and the chosen PC name: it advertises a neutral `HandDrop-<id>` instance with `private=1`. `/health` carries no PC name, and `/api/session` returns it only to a known client. Other HandDrop PCs read the friendly name from `GET /api/peer` (`app`, `id`, `name`). Discovering the service never hands anyone a credential or a personal device name.
- The direct-link password and Wi-Fi QR are served only by loopback routes.
  A phone page never receives the password, and the QR URL itself carries only
  the usual 128-bit code token.
- A Beam offer from an unpaired PC is never auto-accepted, and its upload secret never appears in the local state payload. Pairing tokens are 128 bits, compared in constant time, and expire after `remember_days` without use.
- A Beam link join is refused unless the invite matches the live owned hotspot (SSID, password, host and port). Joining a link never bypasses Accept or pairing.
- A direct hotspot is created only by an explicit PC action. HandDrop refuses to
  stop a Mobile Hotspot it did not start, and stops its own on normal shutdown.
- A QR token or session cookie alone does not open shared files, uploads or a
  drop/receive code while Security mode is on: each also needs a trusted-device
  cookie obtained with the Access PIN (and each code needs its own PIN proof).
  Changing the PIN, enabling Security mode or resetting the session revokes
  every remembered browser.

Every local-only route is registered through one helper that records its
pattern, and a test walks that list: each route must answer 403 to a LAN peer, a
foreign `Host`, a foreign `Origin`, a forwarded header and a cross-site fetch. A
new local route fails the test until all five hold, so the rule cannot be
forgotten in a future handler.

## What the server keeps

With HTTPS on, every cookie the server sets (session, trusted device, linked
phone, attempt and language) carries `Secure`, so a browser never sends it
over plain HTTP. The window, tray, CLI and Beam accept HandDrop's own
self-signed LAN certificate through a dedicated local transport; the release
check and installer download keep the standard transport and verify GitHub's
TLS. `/api/state` reports the saved HTTPS preference and whether the running
listener is actually on TLS (`https_active`).

Sessions live in memory. A session token expires ten idle minutes after its
last use and, whatever happens, twenty-four hours after it was created, so a
page that is polled forever still loses access. Shared files live in a
temporary folder that is deleted when the session is reset or the process exits. Trusted browser
identifiers live in memory only, last for the lifetime of the process and die
with the session token. The six-digit Access PIN is persisted only as a salted
scrypt hash in `config.json`; a legacy plaintext `security_pin` is migrated on
load and cleared. Linked-phone hashes live in `paired.json` under the user
config directory: one SHA-256 hash per phone, sliding with use and revocable,
with the token itself never written there. Received files stay in the
destination folder until you delete them.

## Outbound requests and Windows entries

The only outbound request is the release check to GitHub (`internal/update`),
and it runs on the standard TLS transport. **Update checks** in Settings turns
the background check off; the manual **Check for updates** link still asks
once. **Start with Windows** writes one value (`HandDrop`) under the current
user's `Run` key and needs no administrator rights; turning it off deletes
that value. **Close to the tray** only hides the window; nothing new is
written to disk.

## What is not implemented

- There is no cloud rendezvous, TURN server, relay or internet P2P fallback.
  A QR works when both devices are on the same LAN, or when the Windows direct
  link is carrying the phone. Two Windows PCs on different networks use the same
  private link (Beam link) instead of any relay. HandDrop does not silently route a failed LAN
  transfer through a third party.
- There is no application-layer end-to-end encryption. On a normal LAN the
  files travel as plain HTTP. The Windows direct link adds WPA2 on the radio;
  the PC is the access point and terminates the HTTP connection, so this is
  link encryption, not E2E.

## Supported versions

The latest release receives fixes. Older releases are not maintained.
