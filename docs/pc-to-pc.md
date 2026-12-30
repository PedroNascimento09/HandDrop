# PC to PC: Beam

HandDrop already moves files between a PC and a phone. Beam is the same door
between two PCs that both run HandDrop. The goal is the fewest actions
possible: drop the files, click the other PC. Done.

## The idea

1. **Both PCs run HandDrop on the same Wi-Fi.** Each one announces itself
   with mDNS (already on by default) and with a small UDP beacon, and browses
   for other HandDrop PCs in the background. The list is live: the window asks
   once a second and a new PC appears within a moment, with no click or
   restart. If one PC is already on the Send page of the phone it is still
   found, because discovery runs on the Home page of every window.
2. **Open Home → To another PC on PC A.** The nearby PCs appear as rows on
   the PC page; while the list is empty the page says "Looking for PCs on this
   Wi-Fi…". If automatic discovery is off on that network, copy the other
   PC's address and press **Add PC by address**: HandDrop checks it and lists
   the PC like a discovered one.
3. **Click a nearby PC, or pick several PCs with "Choose…".** HandDrop opens
   the file picker and sends the batch. **Or drag files, folders or a ZIP
   file anywhere on the PC page**: with one PC the batch goes at once, with
   several the chooser keeps those files and sends them on **Send**. PC B
   receives the batch, verifies nothing changed, and saves it into its own
   receive folder. No QR, no PIN, no browser on PC B.

The first time PC A sends to PC B, PC B asks once:

- **PC B shows:** "Office PC wants to send 3 files (12 MB). [Accept] [Refuse]"
- **Accept** pairs the two PCs. Every later send from PC A is accepted on
  PC B with zero clicks, even after both apps restart.
- **Refuse** ends the offer and PC B's folder stays untouched.

After the first pairing, the whole flow is: **drop files → one click**.

## Same Wi-Fi or not

| Situation | Path |
| --- | --- |
| Both PCs on the same Wi-Fi / LAN | mDNS discovery + direct HTTP beam on the LAN |
| Different networks, Windows PCs | **Beam link**: on one PC open **Home → PC on another Wi-Fi → Create link → Copy invite** (or **Different Wi-Fi? Beam link** on the PC page); on the other PC open **Beam link → Paste invite**. HandDrop joins the private Wi-Fi and both PCs appear on the PC page. Several PCs can join the same link (up to 32) and the host can send to all of them. |
| Different networks with no private network | There is no relay. HandDrop never sends files through a server on the internet. |

Beam does not add a cloud relay on purpose: a relay would break the promise
that files stay on your network.

### Beam link across Wi-Fi networks

A **Beam link** is the existing Direct link hotspot plus one copy-paste invite
code. The code packs the network name, the WPA2 password and the host's direct
address and port as `HDB1|<ssid>|<password>|<host>|<port>`. No secret goes to a
third party.

1. Host PC: **Home → PC on another Wi-Fi → Create direct link**, then copy
   the invite from the same page or from **PC → Different Wi-Fi? Beam link →
   Create link → Copy invite**. Windows creates the private `HandDrop-XXXXXX`
   network; the card shows the SSID, password and **Copy invite**. The invite
   works only while that link is on.
2. Other PC: **Home → PC on another Wi-Fi** (or **To another PC → Different
   Wi-Fi? Beam link**) and **Paste invite**. HandDrop adds a Windows WLAN
   profile from the code, connects, then registers itself with the host
   (`POST /api/beam/join`). The host checks the code against its live hotspot
   before listing the PC.
3. Both PCs immediately show each other as a normal Beam row on the PC page.
   Click the PC and pick the files; if the pair is new the host still asks
   **Accept** once.
4. **Leave link** removes the WLAN profile HandDrop created and only
   disconnects when that PC is still on the `HandDrop-` network. **Stop link**
   on the host ends the network and forgets every joined PC.

The path is direct HTTP over the private Wi-Fi: no re-encode, no ZIP on the
wire, no internet relay. The host and joined PCs talk over `192.168.137.x`.
The invite is validated against the live hotspot state, and the usual Beam
Accept and pairing rules still apply, so joining a link alone never lets a PC
save files.

## Why no ZIP on the wire

None of the paths zip the files during the transfer:

- **HTTP streams the bytes already.** Photos, videos and documents are
  compressed formats; deflating them again costs CPU and saves almost nothing.
- **Each original is sent as its own streaming request**, in the same order
  as the offer. The receiver streams it to a staging file and never loads the
  whole batch in memory, and a cut connection can continue from the bytes
  already on disk.
- **ZIP is a save choice, not a transport choice.** By default the batch
  lands as loose originals in the receive folder, with folders rebuilt as
  folders. The receiving PC's **Settings → One ZIP file** (`receive_zip`)
  still decides for batches that arrive without a choice (CLI, older
  senders, tests): on builds one `handdrop-received-<time>.zip` with stored
  entries, so the bytes inside are unchanged.
- **The sender can ask for one ZIP per batch.** The tick **Send as ZIP** on
  the PC page's transfers card sends `zip:true` with that batch; the receiver
  wraps it in one `handdrop-received-<time>.zip` even if its own setting is
  off. With the tick off (the default) the receiver gets `zip:false` and the
  files land loose even if its setting is on; folders keep their tree.
- **A ZIP file stays that ZIP file.** When the batch is already one `.zip`
  and the receiver would wrap it, the file lands under its own name with
  the same bytes: never a ZIP inside a ZIP.

## Behind the scenes

Packages and routes:

- `internal/beam` holds incoming offers in memory and pairings in
  `beam.json` beside `config.json`. Pairing tokens are stored as SHA-256
  hashes on the receiver; the raw token stays only on the sender.
- `internal/discovery` carries extra mDNS TXT fields: `id=<stable id>`,
  `beam=1` and, for current builds, `private=1`. The id is generated once and
  saved in `beam.json`, so a pairing survives restarts. Private advertisements
  use the neutral instance `HandDrop-<first 8 id characters>` with no `name`
  TXT field; HandDrop clients resolve the chosen PC name through
  `GET /api/peer` (public, returns `app`, `id`, `name`). Older builds without
  these fields are ignored.
- `internal/discovery/beacon.go` adds a UDP beacon next to mDNS: every
  PC broadcasts `HANDDROP-BEACON-1?` every 2 s to the limited broadcast and
  to each interface's subnet broadcast, on UDP port equal to the HandDrop
  port. Any PC answers with `{app:"HandDrop", id, port, https}` from its
  real address; the answer is kept for 12 s and the name is resolved through
  `/api/peer`, so the name never travels in the broadcast. This door does
  not need Bonjour or the Windows mDNS service, so the other PC is still
  found when UDP 5353 is blocked. `discovery.Merge` joins the mDNS list and
  the beacon list with one entry per stable id.
- `internal/server/beam.go` adds the local and LAN routes; `WatchPeers` asks
  the finder once a second without overlapping lookups, so the window sees a
  new PC within a moment.

Local (loopback only, like every PC action):

| Route | What it does |
| --- | --- |
| `GET /api/peers` | Nearby HandDrop PCs with `name`, `ip`, `url` and `paired` flag, paired first, one entry per stable id |
| `POST /api/peers/add` | `{address}` (IP, `host:port` or URL) is probed on `/api/peer`; a HandDrop PC that answers is listed and remembered by address |
| `GET /view` | Loopback received-video viewer page (scrubber, carousel, original Download) |
| `POST /api/beam` | `{dropId, peerId}` or `{dropId, peerIds:[...]}`, plus optional `zip` (`true` one ZIP, `false` loose originals, absent leaves it to the receiver's setting), starts one independent delivery per PC in the background |
| `POST /api/beam/link/join` | Join the Wi-Fi named in `{invite}`, register with the host and list it on the PC page |
| `POST /api/beam/link/leave` | Disconnect and remove the WLAN profile HandDrop created |
| `GET /api/beam` | Incoming offers and outgoing progress (also in `/api/state` as `beam`) |
| `POST /api/beam/offers/{id}/accept` | Accept once; pairs the sender |
| `POST /api/beam/offers/{id}/refuse` | Refuse the offer |

LAN:

| Route | What it does |
| --- | --- |
| `POST /api/beam/join` | Beam link registration: `{invite, id, name, port}` from a PC on the private Wi-Fi. The host checks the invite against its live hotspot and adds the PC to its peer list. |
| `POST /api/beam/offer` | Offer metadata plus `fromId`, sender name, optional `zip` delivery choice and optional pairing proof. A valid proof is auto-accepted; otherwise the offer waits as `pending`. A stale proof is refused with `401`, and the sender then drops its token and offers again without one, so the pair heals with a single Accept. |
| `GET /api/beam/offer/{id}` | Sender polls while PC B waits for the Accept click. Returns the upload secret once accepted. |
| `POST /api/beam/offer/{id}/file/{index}?offset=N` | Streams the bytes of one file from byte N, header `X-Beam-Token`. The receiver checks the secret, appends to `<temp>/beam/<offer>/parts/` and answers how many bytes it holds. |
| `GET /api/beam/offer/{id}/progress` | How many bytes of each file the receiver already has, so a retry continues from the exact byte. |
| `POST /api/beam/offer/{id}/finish` | Every file is whole: the receiver applies the sender's `zip` choice for this batch, else its own ZIP setting, places a single `.zip` as that same file, records history and clears the staging folder. |
| `POST /api/beam/offer/{id}/files` | Closed: the old unencrypted multipart door is refused with `426`; current builds use `file/{index}`. |

Placing uses the same `placeReceived` as a phone batch: the receiver's folder,
ZIP preference, duplicate check by size and SHA-256, Received list, previews
and history (source = sender PC name). A failed placement marks the offer
`failed` and removes the staging folder.

### Wire flow

```
PC A                                        PC B
 |-- POST /api/beam/offer {e2e:"v2", eph:S, nonce:Cs, auth?} -->|  verifies auth; pending or accepted
 |<-- {id, accepted, e2e:"v2", eph:R, nonce:Cr, authAck?} -------|
 |    (both derive the session key with X25519 + HKDF)            |
 |-- GET /api/beam/offer/{id} (poll) ---------------------------->|  waiting for Accept
 |   (user clicks Accept on PC B)                                 |
 |<-- {state:"accepted", grant} ---------------------------------|  grant = pairing token encrypted
 |-- POST /api/beam/offer/{id}/file/0 ---------------------------->|  encrypted frames (kept as partial plaintext)
 |   (Wi-Fi drops mid-file)                                       |
 |-- GET /api/beam/offer/{id}/progress -------------------------->|  how many plaintext bytes arrived
 |<-- {received:[...]} -------------------------------------------|
 |-- POST /api/beam/offer/{id}/file/0?offset=N ------------------>|  continue from byte N
 |-- POST /api/beam/offer/{id}/finish ---------------------------->|  place, record, done
 |<-- {ok:true, saved, folder} -----------------------------------|
```

**Encrypted transfers.** Every file travels in AES-256-GCM frames, each one
`[4-byte length][ciphertext + 16-byte tag]`. The session key comes from an
authenticated ephemeral X25519 exchange, never from a value sent on the wire:

- **Pair identity.** Beam already shares a 128-bit pairing token: the receiver
  stores `sha256(token)` (`Device.Hash`), the sender stores the raw token
  (`Known.Token`). Both derive the pair authentication key with
  `HKDF-SHA256(sha256(token), "handdrop-beam-pair-v1")`. The raw token is not
  sent again; existing pairs work with no migration.
- **Offer.** The sender sends a fresh ephemeral public key `S`, a 16-byte
  nonce and, when paired, an HMAC with the pair key over the sender id,
  receiver id, `S`, nonce and file-list digest. The receiver verifies the HMAC
  before auto-accepting; a forged one is refused (`401`).
- **Answer.** The receiver sends its own ephemeral key `R`, a nonce and, when
  paired, an HMAC with the pair key over the full transcript. The sender
  verifies it before sending any byte, so an impostor cannot harvest the file.
- **Session key and upload token.** Both derive
  `HKDF-SHA256(X25519(ephemeral keys), transcript hash)`. The upload bearer
  token is derived one-way from that session key, so it cannot be turned back
  into the key. A passive observer sees only public keys, nonces, MACs and
  the one-way bearer token.
- **First Accept.** The receiver issues the new pairing token and sends it
  encrypted under the session key (`grant`), so the raw token never travels in
  clear either.
- **Frames.** The nonce binds a frame to its file index and chunk number, the
  key is unique per transfer, and the additional authenticated data binds it
  to the offer id. A flipped byte, a reordered frame, a frame from another
  offer or a wrong key fails authentication before any plaintext is written.
  A tampered frame ends the offer and the receiver deletes the staged bytes.
  The staged part is the decrypted original, so resume offsets stay plaintext
  byte counts and the saved file is byte-for-byte identical to the source.

**No silent downgrade.** An offer must announce `e2e:"v2"`. A new sender
refuses to upload when the receiver does not confirm it, and a new receiver
refuses an offer without it (`426`, with a clear message telling the person
to update HandDrop on the other PC). The old multipart door
(`/api/beam/offer/{id}/files`) and any upload without `X-Beam-E2E: v2` are
closed too.

**Resuming a cut transfer.** Each original travels as its own request. The
receiver keeps the partial bytes under `<temp>/beam/<offer>/parts/` and
reports how many bytes of each file it holds. When the connection drops or a
request ends short, the sender retries up to eight times with a short backoff,
asks the receiver where it stopped, and continues from that exact offset. The
first file is never sent again because the last one was cut. When every file
is whole, `finish` places them. A file the receiver refuses (wrong token,
expired offer) stops at once instead of retrying.

The 128-bit offer id is the capability for polling; the separate random
upload secret is required before any byte is accepted. A pending offer expires
after five minutes. An accepted offer gets two hours for a slow, large
transfer. Pausing the receiver refuses new offers (`503 paused`).

## Security

- Unknown senders cannot save anything until someone on the receiving PC
  clicks **Accept**.
- A pairing token is 128 bits, compared in constant time, and bound to the
  sender's stable id. Pairings expire after `remember_days` without use.
- Upload secrets are separate from pairing tokens and never appear in the
  local state payload.
- File content is authenticated and encrypted end to end on the wire
  (`X-Beam-E2E: v2`, AES-256-GCM per 1 MiB frame). The session key is
  negotiated by an authenticated ephemeral X25519 exchange whose HMACs use a
  key derived from the existing pairing identity; no secret that can derive
  the session key travels in clear. Old peers that cannot speak the encrypted
  protocol are refused instead of receiving clear bytes.
- The receiver still enforces the same batch limits: 1,000 files and 32 GiB.

## In the window

The top bar has only **Home** and **Settings**. **Home → To another PC**
opens the same-Wi-Fi PC page. A drop there is always meant for a PC, never
for the phone: over a nearby PC row it addresses that PC at once; anywhere
else on the page, one nearby PC takes the batch at once and several PCs open
the chooser with those files kept for **Send**. With no PC nearby the page
says "No HandDrop PC nearby yet." and keeps the batch out of the phone page.
Files, folders and `.zip` files all take this road. A drop on any other page
opens the usual QR card.

- **To another PC page:** eyebrow "PC TO PC · SAME WI-FI", title "Send to
  another PC" and lead "Choose the PC, then the files." The left card
  "NEARBY PCs" lists one whole-row button per nearby HandDrop PC
  (`beam:peer:<id>`), with **Choose…** (`beam:choose`) when several are
  present, **Different Wi-Fi? Beam link** (`beam:link:open`) and **Add PC by
  address** (`beam:add`, reads the address from the clipboard) at the foot.
  A PC added by address or paired while offline shows its address on the row.
  With no nearby PC it says "No HandDrop PC nearby yet.", "Looking for PCs
  on this Wi-Fi…" while the search keeps running, and either the discovery
  note (when automatic discovery is off) or "Another PC? Open HandDrop there
  on the same Wi-Fi." Clicking a row with no live batch opens the file
  picker and sends straight to that PC. The right card "SEND TO ANOTHER PC"
  explains the flow or lists the outbound jobs (sending percent, waiting for
  Accept, sent, refused, failed) newest first; at its foot the tick **Send as
  ZIP** (`beam:zip`, off by default) switches the next PC batches between
  loose files with folders and one ZIP archive.
- **Phone Send page:** reserved for the phone. It says "Files for your
  phone" and draws its QR once a batch exists; it has no PC rows, Beam link
  or Direct link controls. Other Wi-Fi paths live on their own Home cards.
- **Phone on another Wi-Fi page:** eyebrow "DIRECT LINK", title "Share
  without a router." It explains the private WPA2 Wi-Fi, starts it
  (`hotspot:start`), then shows the Wi-Fi QR and credentials with
  "1 · JOIN THIS WI-FI", and "2 · OPEN HANDDROP" with whichever HandDrop code
  is open. **Send files** (`direct:send`) and **Receive files**
  (`direct:receive`) route to the phone Send/Receive pages; **Stop direct
  link** (`hotspot:stop`) ends the network.
- **Beam link card:** three faces share one modal (`beam-link` region).
  Off: "Send to a PC on another network" with **Create link**
  (`beam:link:create`), **Paste invite** (`beam:link:join`) and **Close**.
  Ready: SSID and password in a quiet two-row panel, steps for the other PC,
  "Waiting for the other PC to join…" or "1 PC joined the link. Pick it on
  the PC page.", **Stop link**, **Close** and **Copy invite** (`beam:link:copy`,
  copies the `HDB1|…` code to the clipboard). Joined: "Linked to <PC>" with
  **Leave link** (`beam:link:leave`) and **Done**. Paste invite reads the
  clipboard, refuses text that is not an invite in plain words, joins the
  Wi-Fi, registers, closes the card and announces "Joined the link. Pick the
  PC below." on the PC page. The chooser with no nearby PCs offers the same
  Beam link action.
- **Paired PCs stay paired.** The pairing token belongs to the pair, not to an
  address: a paired PC that moves to a new DHCP lease is still accepted with
  no click and its new address is remembered. If the other PC no longer knows
  the pair (a reinstall, a reset `beam.json` or Forget), the sender drops its
  stale token and offers again, so that PC asks for one Accept instead of
  every send failing.
- **Several PCs at once:** **Choose…** opens a modal card "PC TO PC · NEARBY
  PCS — Send to which PC?". Every row shows the PC name, its network address
  and a **Linked** pill when it is already paired. Ticking a row toggles it
  (`beam:toggle:<id>`); selection survives pages, **Select all** ticks or
  clears every PC, and the primary button reads **Send to 2 PCs** for the
  current count. Five PCs fit per page, with **‹ Previous / Next ›** and a
  "6–8 of 8 PCs" counter. Two PCs with the same name stay distinguishable by
  address everywhere, including the quick chips. One PC that answers on Wi-Fi
  and Ethernet is listed once. Each ticked PC gets its own job and its own
  accept/refuse, so one refusal never stops the others.
- **Send, live drop card:** the phone QR card shows the composition of the
  batch from the server summary: "1 photo", "5 photos", "1 ZIP archive",
  "Folder “Trip” · 12 photos", or "5 photos · 1 video" for a mixed batch. A
  PC batch switches to the To another PC page after upload, where the
  transfers card keeps its progress and result; if a ticked PC vanished
  before Send, the window says "Those PCs are no longer nearby."
- **Folders keep their shape.** Dropping a folder walks it on the PC and sends
  each file with a `path` field ("Trip/day2/a.jpg"). The receiver rebuilds the
  tree in its staging folder, so a folder arrives as that folder, even when
  the receiver wants one ZIP file.
- **Receive, incoming offer:** a modal card over the pane shows "PC TO PC ·
  INCOMING", the sender name, what is inside (the same composition line plus
  total size), where it will be saved, and **Accept** / **Refuse**
  (`beam:accept:<id>`, `beam:refuse:<id>`). The window raises itself and
  switches to Receive when a pending offer arrives. Accept pairs the PC and
  the files land in Received like any phone batch.
- **Received photos and videos:** a photo or video row gets its own **Preview**
  action next to Reveal and Open. It opens HandDrop's loopback viewer
  (`/view?id=<id>`), a clean card with a big play target for video or the large
  preview for a photo, a draggable scrubber with live time (video),
  fullscreen, filename/date/size, and the original **Download**, **Open in
  player** and **Show in folder** actions. When the batch has several videos,
  floating **‹ ›** buttons, a "2 / 5 videos" counter and a rail of video chips
  walk from one to the next, wrapping around; a photo batch walks only its
  photos the same way. Keyboard ← → scrubs 5 s on a video and steps photos,
  ↑ ↓ switches items, Space plays or pauses video, and Space or F toggles
  fullscreen on a photo. The viewer streams the original file with HTTP Range
  support, so scrubbing is instant and nothing is re-encoded or copied; a
  codec the browser cannot play still offers Download and Open in player with
  the bytes untouched.

The engine, routes and window blocks are tested: end to end in
`internal/server/beam_test.go`, the viewer routes in
`internal/server/view_test.go`, and layout proofs for the panes, PC chooser,
incoming card and video row in
`internal/appui/appui_windows_beam_test.go`.
