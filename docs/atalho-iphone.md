# iPhone Shortcut: send from Photos to the PC in two taps

FotoShare is open source and free. There is no paid Apple developer account,
no App Store app, no signing profile, no MDM, and no paid Google Play service.
Everything here uses only what iOS already provides.

That is also why there is no signed `.shortcut` download or automatic `share
target`: distributing one would require paying Apple/Google and would break the
"nothing to install" promise. The official path remains the camera reading the
QR. This shortcut is only for someone who sends photos every day and wants to
skip the QR.

## What you need

- iPhone and PC on the same WiFi.
- The PC running `./fotoshare -lan` (the shortcut uses
  `fotoshare.local:8778`; the iPhone resolves it over mDNS, so it keeps working
  when the router changes the PC's IP).
- A six-digit Access PIN chosen in **Settings → Security mode** on the PC.
  The PIN is never displayed; ask the owner or set it yourself. Security mode
  itself does **not** need to be on for this shortcut.

## Six-step recipe (Shortcuts app, free on iOS)

1. Open **Shortcuts** → **+** → **Add Action**.
2. Search for **Get Contents of URL** and add it.
3. Tap the action → **Show More** → method **POST**.
4. In URL enter `http://fotoshare.local:8778/api/upload`.
5. Under **Headers** add `X-Pin: 123456` (replace with your chosen Access PIN)
   and `X-Filename: photo.jpg`.
6. Under **Request Body** choose **Shortcut Input**, then save the shortcut as
   **Send to the PC**.

Use it from Photos → Share → **Send to the PC**. The photo lands in
the configured destination folder, by default
`~/Downloads/FotoShare/YYYY-MM-DD/`.

## Honest limits

- This shortcut uses the `X-Pin` header, so it works only while **Security
  mode is off**. When Security mode is on, the server requires a trusted
  browser cookie, and an `X-Pin` header alone is intentionally not enough:
  use the QR flow or pair the browser through `/phone`.
- The Access PIN can be changed or a reset can invalidate a previous value.
  If the shortcut starts returning 401, update the `X-Pin` header.
- Without HTTPS, iOS does not expose the shortcut everywhere as a system share
  sheet; it still works from the Shortcuts app and from a manually configured
  Share menu item.
- With no paid account there is no signed iCloud link. If a volunteer with a
  paid account ever publishes one, it can be linked here; until then the recipe
  above is the supported method.
- On Android, the free equivalent is **Add to Home screen** after the first
  successful send. A real `share target` needs HTTPS and an installed app,
  which would require a domain and a paid Play Console, so it is out of scope.
