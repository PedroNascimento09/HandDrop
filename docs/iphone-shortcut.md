# iPhone Shortcut: send from Photos to the PC in two taps

HandDrop is open source and free. There is no paid Apple developer account,
no App Store app, no signing profile, no MDM, and no paid Google Play service.
Everything here uses only what iOS already provides.

That is also why there is no signed `.shortcut` download or automatic `share
target`: distributing one would require paying Apple/Google and would break the
"nothing to install" promise. The official path remains the camera reading the
QR. This shortcut is only for someone who sends photos every day and wants to
skip the QR.

## What you need

- iPhone and PC on the same WiFi.
- The PC running HandDrop (the Windows app, or `./handdrop -lan` on macOS and
  Linux).
- The PC's LAN address and port. Run `handdrop status` (the **LAN address**
  line) or `handdrop doctor` on the PC; the default port is 8778. If the router
  gives the PC a new address later, edit the URL in the shortcut.
- A six-digit Access PIN saved in **Settings → Security** on the PC with
  **Save PIN**. Keep the **Security mode** switch off: the shortcut sends the
  PIN in the `X-Pin` header, and that door is closed while Security mode is on.

## Six-step recipe (Shortcuts app, free on iOS)

1. Open **Shortcuts** → **+** → **Add Action**.
2. Search for **Get Contents of URL** and add it.
3. Tap the action → **Show More** → method **POST**.
4. In URL enter `http://192.168.1.99:8778/api/upload`, replacing the address
   and port with the ones `handdrop status` shows for your PC.
5. Under **Headers** add `X-Pin: 123456` (your saved Access PIN; placeholder)
   and `X-Filename: photo.jpg`.
6. Under **Request Body** choose **Shortcut Input**, then save the shortcut as
   **Send to the PC**.

Use it from Photos → Share → **Send to the PC**. The photo lands in
the configured destination folder, by default
`~/Downloads/HandDrop/YYYY-MM-DD/`.

## Honest limits

- This shortcut uses the `X-Pin` header, so it works only while **Security
  mode is off**. When Security mode is on, the server requires a trusted
  browser cookie, and an `X-Pin` header alone is intentionally not enough:
  use the QR flow or pair the browser through `/phone`.
- The shortcut uses the PC's LAN address, not a fixed hostname: HandDrop
  announces a neutral mDNS instance for discovery between HandDrop apps, not
  a `handdrop.local` name. Update the URL if the router changes the address.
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
