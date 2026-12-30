# Changelog

All notable changes to this project are documented here. This project follows
semantic versioning.

## [0.1.7] - 2026-12-30

### Added

- **Nearby PCs show up on their own.** Besides mDNS, every HandDrop PC now answers a small UDP beacon (`HANDDROP-BEACON-1?`, every 2 s on the HandDrop port), so the other PC is still found when Bonjour or the Windows mDNS service is missing or blocked. Discovery runs on the Home page too, and the window refreshes the list once a second: a PC that opens HandDrop appears within a moment, with no click or restart.
- **Add PC by address.** On a network where automatic discovery is off, the PC page's **Add PC by address** reads an address from the clipboard (an IP, `host:port` or a URL), asks `/api/peer` who it is and lists the PC like a discovered one. A remembered address stays pickable even when discovery cannot see it, and is saved on this PC only (`beam.json`).
- **Drop files on the PC page.** Drag files, folders or a ZIP file anywhere on the PC page: with one nearby PC the batch goes at once, with several the chooser keeps those files and sends them on **Send**, and with none the page says why. A drop on that page is meant for a PC, never for the phone.
- **Send as ZIP per batch.** A **Send as ZIP** tick on the PC page's transfers card asks the receiving PC for one `handdrop-received-<time>.zip`; with the tick off the files land loose even if the receiver's own **One ZIP file** setting is on. A batch already sent as one `.zip` lands under its own name with the same bytes: never a ZIP inside a ZIP. Batches with no choice (CLI, older senders) keep following the receiver's setting.
- **A Settings page with a category sidebar.** Settings is now a sidebar of categories with their own icons — Transfers, Security, This PC, Phones, App, Shortcuts — and one column of grouped cards under the big title of the category in view. A click on a sidebar category brings its card to the top; the column, the hairline rules inside each card, the rounded scrollbar and the pinned footer share one rhythm in the light and dark rooms. Phones now sits above App so linked phones are one scroll away, and the keyboard walks the single column in that order.
- **Cleaner window controls.** The theme toggle's hover is now a perfect disc in both rooms (the sun used to repaint a square over it), the icons turn accent blue under the pointer, minimise sits centred with round stroke ends, maximise and restore are rounded outlines, and the close cross has real weight and sits exactly in the middle of the red disc. Every glyph is rasterised with antialiasing at the display scale instead of a 1 px GDI pen.

### Fixed

- **Beam accepts empty files and repeated finishes.** A zero-byte file no longer fails the batch that carries it (a note or a marker file). A `finish` whose reply was lost on a flaky link answers OK on retry instead of turning a saved batch into a failed send.
- **A stale pairing heals itself.** When the other PC no longer knows the pair (HandDrop was reinstalled or `beam.json` was reset), the sender drops its old token and offers again without it, so one Accept restores the pair. A paired PC that moved to a new address keeps its pair.
- **Second PC deliveries no longer overwrite each other.** A second job for the same drop (another PC, or a retry while one is in flight) gets its own key, and the remembered address follows a PC that changed its IP.
- **Phone pages on touch screens.** Hover styles now apply only on devices with a fine pointer, so a tap no longer leaves a button stuck in its hover state; a press answers at once with `:active` feedback.
- **No accidental text selection on the drop page.** Dragging a photo or pressing near a button no longer starts a text selection or a "copy text" gesture; real text fields keep selection so a PIN can still be pasted or corrected.
- **The drop gallery shows the next photo at once.** The next image is preloaded while the current one is on screen (up to 24 MB of batch), and the arrows, thumbnails and jumps animate in the direction of travel.

### Changed

- **`docs/pc-to-pc.md`** now documents the beacon, **Add PC by address**, dropping files on the PC page and the per-batch ZIP choice.
- **New strings** for the PC page are translated in all fifteen languages.

## [0.1.6] - 2026-12-24

### Added

- **Send text or a link from the window.** The Send pane now has a **Send text or link** button beside the shortcut hint. It opens a small card with one field: type a note or paste a link (Paste button or Ctrl+V), Enter or **Send to phone** sends it, Escape closes it. The server turns the text into a timestamped `.txt` drop with the same QR, lifetime and phone page as a file batch; the phone page previews it and offers one-tap copy. Empty or oversized notes are refused on the card in place, and a server refusal keeps the typed text so it can be shortened.
- **Copy diagnostics in Settings.** The App card has a **Copy diagnostics** row that puts a short plain-text report on the clipboard: build, platform, switches, hotspot state and preview counters. It carries no file names, paths, device ids or addresses, so it is safe to paste into a public issue.
- **Explorer right-click menu switch.** The App card has an **Explorer right-click menu** switch (`context_menu`). On writes the current-user entry at `HKCU\Software\Classes\*\shell\HandDropSend` for "Send to phone via HandDrop" pointing at the running `handdrop.exe`; off removes it. No administrator rights; a refused registry write returns 409 and leaves the switch unchanged.
- **History actions.** `/history` can **Export JSON** (the full list as a downloaded `handdrop-history-YYYY-MM-DD.json`), **Clear history** (asks for confirmation first, then empties the list) and **Remove** one row. Removing or clearing only forgets the list entries; the received files stay on disk. A short notice confirms each action, and every new string is in all fifteen languages.
- **`handdrop --version`, `help` and shell completions.** `handdrop --version` and `handdrop version` print the build number, `handdrop help` lists every command and every run flag, and `handdrop completion bash` (also `zsh`, `fish` and `powershell`) prints a completion script built from the same command list. `handdrop --help` and `-h` show the same help, so the bug report template's `./handdrop --version` now works.
- **A 192 px app icon.** Both web manifests list a 192×192 PNG beside the 512 px one, served at `/icon-192.png`, so Android and iOS home screens get the full icon set.
- **The CLI finds the app on a fallback port again.** `send`, `receive`, `beam` and watched-folder drops used to probe only the configured port, so a busy port that made HandDrop fall back left them saying it was not running. They now check the same ten ports as `status` and `history`.
- **`handdrop send --text`.** A note or link from the terminal goes to the phone as a timestamped `.txt` file, alone or beside files in the same batch; the drop page shows it with its copy-text action like any other note.
- **Keyboard focus in Settings.** Tab, Shift+Tab, the arrow keys and PageUp/PageDown move a visible accent ring across the Settings controls in reading order — left column, right column, then the footer links. A control below the fold scrolls into view instead of being skipped. Enter or Space runs the focused control, Escape drops the ring, a pointer click hands focus back to the mouse, and a control that disappears (like Reset after it ran) cannot be activated. The ring is drawn from the same rectangle as the click target, so keys never land on something that is not on screen.
- **More browser checks.** The Playwright suite now also covers the photo carousel in the loopback viewer (photos and videos never mix, the counter and arrows stay inside the photo set), the history filter and its "No matches." state, the Open folder / Show in folder buttons, the note composer on receive pages (live count, Ctrl+Enter, empty note ignored) and the share-target prefill on the linked phone page.
- **Per-phone folders.** Settings → Phones now shows where each linked phone saves: **Saves to** the default (**Same as this PC**) or a folder of its own. **Change** picks a folder for that phone only and leaves the PC's receive folder alone; **Reset** returns it to the default, and forgetting the phone drops its choice. Uploads from that phone, including chunked large files, are saved into its folder with the same permanent duplicate check (`phone_folders` in `config.json`).
- **Transfer status in the tab row.** While a phone is pulling a batch, a receive upload is running or a Beam job is in flight, the right side of the tab row shows one live line instead of the direction hint: progress, smoothed speed, a short ETA (`~12 s`, `~3 min`, `~1 h 5 min`) and **Cancel** for sends and receives; a Beam job waiting for the other PC says so. An idle window keeps the normal tab row, and a paused transfer keeps the pause line. The Cancel link sits beside the tabs, never over them, and fits the minimum window in all fifteen languages.
- **App card in Settings.** Three switches for the whole app: **Update checks** (stop the background question to GitHub; the manual link still works), **Start with Windows** (a current-user `Run` entry, no administrator rights) and **Close to the tray** (the X button hides the window and keeps the server and phone links up; Tray → Quit still exits). A refused registry write returns an error and leaves the switch where it was.
- **Phone pages show a lock.** When the page really came over HTTPS, the footer shows a small lock and “Secure connection” in all fifteen languages. On plain HTTP it stays hidden.
- **`handdrop receive` and `handdrop beam`.** `receive` makes a receive code, prints the URL and QR, waits for one phone batch and saves it (`--folder`, `--zip`, `--timeout`). `beam` sends files to another HandDrop PC by name or id, follows the job with percentage and bytes, and exits non-zero on a refusal or failure. Both work over plain HTTP and HTTPS.
- **A Settings page that reads like a page.** Settings is now two columns of cards (Transfers, Security, This PC, Phones, Shortcuts) with one rhythm per row, a clear title above each group, and a pinned footer under the content. A short window or a long translation scrolls the page with the wheel and a slim scrollbar instead of stacking rows on top of each other; rows outside the fold draw no text and no click target. The HTTPS row now says whether the running app is on plain HTTP or already serving its local certificate.
- **`handdrop history`.** Prints what HandDrop received, newest first, from the loopback history endpoint: time, size, source, name and whether the file is still on disk. `--limit N` sets how many rows, `--json` prints the raw answer. It finds the server even when the port fell back, and works on plain HTTP and on HTTPS.
- **`handdrop doctor` checks Windows Firewall.** The report now says whether an enabled inbound rule on Private networks lets HandDrop through (by port or by program), the most common reason a phone cannot connect.
- **Auto-save for phone batches.** A new **Auto-save** switch in Settings (under **One ZIP file**, `auto_save` in `config.json`) saves each finished phone batch straight into the receive folder, without waiting for the Save card. The copy runs off the phone's request so a large batch does not hold the response open; a failed save leaves the batch pending with every staged byte, so nothing is lost. The phone page sees the code finish on its own, the arrivals list and history update, and a second Save answers "already saved" instead of duplicating files. Off by default.
- **`handdrop status`.** Prints what the running app is doing from the loopback state: PC name, version, LAN address, save folder, pause state, received count, linked phones, open code and any discovery note. It finds the server even when the preferred port fell back to the next free one, and it never changes a setting.
- **History filter.** `/history` and `/phone/history` have a search field that filters by name, source, relative path or type as you type, in every shipped language, with a clear "No matches." state.
- **Language switch on the scan page.** The page that opens from the legacy `?t=` link now mounts the same language selector as every other page, so its header is no longer the one place without one.
- **PWA shortcuts.** The installed phone app offers Send files and History from the icon long-press menu; its theme colours match the current cool-paper and ink-blue tokens.
- **Photo preview in the received viewer.** A received photo now gets a **Preview** action next to Reveal and Open, just like a video. It opens the same loopback viewer (`/view?id=<id>`): the photo fills the stage from its large preview (so HEIC works), a batch of photos becomes a carousel with arrows and a counter, the fullscreen button and Space/F stay available, and Download hands over the original file. Opening a video still walks only videos, and opening a photo walks only photos.
- **History page: open the folder and spot the kind.** `/history` has an **Open folder** button beside Refresh and labels every row IMG / VID / AUD / ZIP / extension, matching the phone history page.
- **A way back from PC to phone.** The saved screen of a PC-to-phone drop now links **Send files to this PC**, which opens the linked phone page (or its one-step link instructions) so the phone can answer without scanning a new code.
- **Text and links on the linked-phone page.** The `/?t=<token>` page that the PC barcode opens now has the same **Send text or a link** composer as `/phone` and `/receive`: it turns a note or pasted link into a `.txt` file, counts characters, supports Ctrl+Enter and Paste, and pre-fills from a share target.
- **Language picker in the window top bar.** The language left Settings and became a small bordered rectangle beside the version, in the masthead. A click drops the list of all fifteen languages (each by its own name, current one ticked); a click on a row switches the window and the phone pages at once, and Escape or a click outside closes the list. The choice still saves to `config.json` for the next scanned phone. The list also works from the keyboard: Up/Down move the highlight, Enter or Space picks it, and Tab stays inside the list. Settings keeps its footer for the version and the updates/log links.

- **A cleaner README, product cards and a demo GIF.** The README top is a short, premium overview with six rendered cards in `docs/marketing/` (hero, three flows, a light private-by-construction card and a social preview) plus a 15-second demo GIF cut from the real window and phone pages. The desktop captures now come straight from the window code at 2x with real QR codes and real sample photos (`docs/marketing/source/`), refreshed by `scripts/capture-marketing.sh`; `scripts/build-marketing.sh` renders the cards and `tools/marketing/render-gif.js` assembles the GIF.
- **End-to-end encrypted Beam transfers.** PC-to-PC file content travels in authenticated AES-256-GCM frames (1 MiB chunks). Each transfer negotiates a fresh session key with an authenticated ephemeral X25519 exchange (protocol `e2e: v2`): the offer and answer carry HMACs made with a key derived from the existing pairing identity, the receiver proves the pairing back before any byte is sent, and the first-Accept pairing token is sent encrypted under the session key. No value that can derive the session key travels in clear, and two transfers never share a key. Tampered frames, reordered frames, wrong keys and unproven receivers are rejected and the staged bytes are deleted. An old peer that cannot speak the encrypted protocol is refused with a clear message instead of receiving plaintext, and the old multipart Beam door is closed.
- **Byte-level phone resume.** The linked phone sends each file in 4 MiB chunks through `POST /api/phone/chunk`. A dropped Wi-Fi or a closed page continues from the last byte the PC holds, not from zero. The pending copy is staged in a temporary folder and removed after saving or after 30 idle minutes.
- **Share into HandDrop from the phone.** The PWA manifest registers a share target (`/phone/share`), so text and links from the system share sheet open in the note box, ready to send. The page also recovers by itself when Wi-Fi comes back.
- **History on the phone.** The linked `/phone` page links to `/phone/history`: newest first, with kind, name, time, size, source and whether the file is still on the PC. Served by `GET /api/phone/history`, which requires the linked-phone cookie and never returns a PC path or folder.

- **Clean paper, no grain.** Removed the dotted paper-grain background (`feTurbulence`) from the phone pages, turned dashed card borders solid, and dropped `background-attachment: fixed`. The pages are cleaner and scroll smoother.
- **Optional HTTPS.** Set `"https": true` in `config.json` and HandDrop serves the same pages over TLS 1.2+ with a self-signed certificate generated on first use (`handdrop.crt`/`handdrop.key` beside `config.json`). HTTP stays the default.
- **Watched folders.** Set `"watch_folders": ["C:\Photos\Inbox"]` in `config.json` and new stable files are sent to the phone as a drop automatically.
- **Upload speed and ETA on the phone.** Receive and linked phone pages show MB/s and seconds left during upload, and a browser notification when permission is granted and the batch finishes.
- **Faster gzip.** Text responses now compress at BestSpeed: slightly larger, noticeably faster on old phones.

- **`handdrop send` CLI.** `handdrop send [--wait] <file...>` creates a PC-to-phone batch through the loopback server, prints the phone URL and a terminal QR, and with `--wait` polls until the phone finishes. Folders expand like a window drop.
- **Explorer context menu (optional).** `scripts/install-context-menu.ps1` adds "Send to phone via HandDrop" to the right-click menu, user scope, no admin.
- **Installable phone page.** `/phone` now ships a service worker (`/phone/sw.js`) and registers it, so Add to Home Screen installs a real PWA shell. Uploads are never cached.
- **Paste clipboard into the note box.** Receive and linked phone pages have a Paste button that fills the text box from the clipboard where the browser allows it.
- **Winget 0.1.6 ready.** Manifests use schema 1.10 with silent switches and elevation none; `scripts/update-packaging.sh` renders them. See `docs/internal/winget-pr.md` to move PR #491946 from 0.1.0 to 0.1.6.

- **Five Home cards, each with its own page.** Home is now the first screen
  and the top bar keeps only **Home** and **Settings**. The cards cover every
  situation — Send to your phone, To another PC, PC on another Wi-Fi,
  Phone on another Wi-Fi and Receive from your phone — and open dedicated,
  organised pages: the same-Wi-Fi PC page lists nearby PCs, transfers and the
  Beam link; the another-Wi-Fi phone page shows the private Wi-Fi QR and
  credentials with Send files / Receive files; the Send page is for the
  phone only and shows its QR once files are added. A card whose code is
  still open says Continue where you left off, and the cards work from the
  keyboard with a visible focus ring.
- **Rename this PC privately in Settings.** Settings → PC name edits the
  name shown on phone pages and to other HandDrop PCs (inline editor,
  1–32 characters). The name never goes on mDNS — the service advertises the
  neutral `HandDrop-<id>` instance with `private=1` — and `/health` and
  unauthenticated `/api/session` no longer return it; HandDrop clients resolve
  it through `GET /api/peer`.
- **An optional tutorial, and a ? to reopen it.** After a code appears,
  Show tutorial offers a short illustrated guide that follows the batch;
  Not now skips it for that code. The ? button in the header brings the guide
  back. The Receive guide explains the phone side.
- **Beam resumes a transfer cut mid-file.** Each original travels as its own
  request and the receiver keeps the partial bytes. If the Wi-Fi drops, the
  sender asks how much arrived and continues from that exact byte instead of
  starting the batch again. Up to eight short retries per file; every file is
  still placed byte for byte.
- **Drop files on a nearby PC by name.** On the To another PC page, releasing
  a drag over a PC row addresses the new batch to that PC, so it uploads and
  leaves at once with no second click. Dropping anywhere else keeps the
  normal QR flow.

### Fixed

- **The Windows installer updates and reopens the app.** The installer check for a local build read the `{app}` folder before Setup had resolved it, so Setup stopped with an internal error before copying any file; a silent update then closed the old app and left the previous version asking for an update again. The check now runs in `PrepareToInstall`, Setup waits for the closing app before it writes and ends a stuck old process, and `Restart now` starts the installer through a small helper copy of HandDrop only after the old process has fully exited, so the new build opens by itself.
- **No empty `HandDrop` folder in Downloads.** The default receive folder is created by the first file save, not when the app opens, a receive code is generated, **Open folder** is placed or `handdrop doctor` runs. **Open folder** falls back to the nearest existing folder (usually Downloads), and `handdrop doctor` probes the nearest existing parent for write access.
- **Documentation matches the app again.** `CONTRIBUTING.md` no longer points at the removed `/desktop/` page, the pull request template no longer names a deleted script, `SECURITY.md` uses the universal installer name, and the iPhone shortcut recipe uses the PC's LAN address from `handdrop status` and explains the `X-Pin` door correctly. The unused `-tags native` build tag is gone from the Makefile, CI, release workflow and contributor guide.
- **The phone service worker caches only the page shell.** API answers, error pages and transferred files never enter the cache, and an old cache is removed when a new build installs.
- **The mobile manifest follows the current palette.** The legacy `/` page now carries the cool-paper and ink-blue colours used by every other page.
- **HTTPS no longer weakens the whole process.** Turning HTTPS on used to switch off certificate checks on Go's global transport, which also covered the release check and the installer download. The window, the tray, the CLI and Beam now use a dedicated local transport that accepts only HandDrop's self-signed LAN certificate; the update path keeps normal TLS verification. The saved certificate is renewed when the PC moves to a different Wi-Fi, `/api/state` reports both the saved preference and whether the running listener is really on TLS (`https_active`), cookies carry `Secure` whenever the listener serves TLS, and `handdrop status`, `send`, `watch`, `history` and `doctor` probe HTTPS first so they keep working after the switch.
- **`bind_lan: false` is kept.** Launching without the `-lan` flag no longer forces phone access back on and rewrites `config.json`; a saved `false` now stays on loopback, and `-lan` overrides it for one run only.
- **"Invite a phone" copied a link with no token.** The scan page now copies the share URL (with its token) instead of the bare base address, so the other phone opens with access instead of landing on an expired-link screen.
- **Abandoned chunked uploads are swept without waiting for another chunk.** The periodic state sweep now removes resume sessions older than 30 minutes, so a phone that disconnects mid-upload leaves no staged bytes until restart.
- **Broken documentation links.** The code-signing guide is linked at its real path (`docs/internal/code-signing.md`) from the README-adjacent docs, and the configuration reference no longer mentions the removed `native` build tag or the old device-name default.
- **Every static UI label is translated.** Added `Paste`, `History` and the
  history subtitle to Portuguese and all 13 other catalogues, keeping the Node
  translation test green in every language.

### Changed

- **Browser checks run on three engines.** The Playwright suite now covers Chromium, Firefox and WebKit (iPhone Safari) plus a Pixel 7 phone profile, and CI installs all three engines. The frontend checks also cover the history pages, the viewer and the service worker.
- **PIN guesses have a shared ceiling.** Beyond five tries per phone, forty wrong PINs from any mix of phones inside ten minutes now pause every PIN door for one two-minute cooldown, then the count starts again. Spreading guesses across many addresses no longer stretches the budget forever.
- **`config.json` carries `schema_version`.** New saves write the file layout number (currently 1) so a later migration can tell an old file from a new one.
- **The translation catalogue test runs in CI and `make frontend`.** `frontend/i18n.test.js` was not wired into either, so a missing label in one of the fifteen languages could pass unnoticed. Stray winget manifests for versions 1.3.0–1.3.3, which never matched the app version, are gone.
- **Phone uploads resume after a reload, two files at once.** The linked phone
  remembers each upload id and the last confirmed offset in `localStorage`
  for 30 minutes, so picking the same file again continues from that byte
  after closing or reloading the page. Two files upload in parallel, and the
  sending screen names the active files with a percentage for each. The chunk
  endpoint streams each 4 MiB block to disk through a small buffer and drops a
  partial block on a cut or oversized body; Beam reuses its frame and
  plaintext buffers per file part instead of allocating them per frame.
  Benchmarks run with one command (`bash scripts/bench.sh`); see
  [docs/performance.md](docs/performance.md).
- **32 GB batches and faster transfers.** A phone send can now carry up to 32 GB
  (1,000 files), with the limit shown from the server in every language. The
  linked phone sends 4 MiB chunks instead of 1 MiB, and the server hashes and
  renames the staged file instead of writing every byte a second time. Staged
  uploads skip the disk flush until the final Save, downloads keep the
  operating system's fast send path, the drop ZIP copies with 256 KiB blocks
  and no pre-download disk flush, Beam sends two files at once with 1 MiB
  encrypted frames, and the request timeout allows 24 hours for a large send.
  Measured on this PC (medians of three runs, `bash scripts/bench.sh`, see
  [docs/performance.md](docs/performance.md)): a 32 MiB staged save went from
  87.6 ms to 29.6 ms (383 to 1,132 MB/s), 32 MiB of phone chunks from 216.5 ms
  to 103.2 ms (155 to 325 MB/s), two 16 MiB Beam files from 81.6 ms to 54.7 ms
  (411 to 614 MB/s), a 64 MiB drop ZIP from 197.7 ms to 104.0 ms (339 to
  645 MB/s), and a 64 MiB progress download from 17.9 ms to 12.6 ms (3,746 to
  5,321 MB/s, with eight times fewer writes).
- **QR codes you can size and enlarge.** The Send and Receive code cards now
  carry a quiet `− 260 px +` row and an expand button. The code switches between
  220, 260 and 300 px, hides sizes the window cannot fit, and opens a clean
  full-window view on click or expand, closed with Escape or the cross. The two
  direct-link codes grew from 116 to 156 px, the QR images are sharper (768 px),
  and the code card headings follow the sentence-case style in all languages.
- **One-click save for received files.** The Save card shows the destination
  folder and a **Change** button before saving, so one press on **Save** copies
  the batch with no second confirmation. The Home shortcut hint now says to
  select files in Explorer before pressing Ctrl+Shift+V, which matches what
  the shortcut does.
- **A calmer, more elegant window.** The native UI now uses Segoe UI Variable
  throughout instead of the condensed signage face and tracked labels. The
  window sits on warm paper with flat hairline cards (no block shadows),
  single-colour line icons, a plain ink wordmark and quiet underline tabs. Home
  drops the section captions and hero badge; each card is just an icon, a
  title, one sentence and a thin arrow. Light stays warm and quiet, dark follows
  the same restrained palette, and all fifteen languages still fit.
- **A quieter Home.** The background dots are gone, the Home cards use a
  heavier title and clearer description, and the shortcut hint lives in the
  Home hero instead of a first-run toast over the page. The Receive page shows
  its shortcut as keycaps beside the button.
- **Ink-blue palette on cool paper.** The window and the phone pages share a
  new light and dark palette: cool paper with an ink-blue accent, and deep ink
  with a lighter sky accent after dark. The old cream and green is gone.
- **The phone Send page lost the PC controls.** Nearby PCs, the multi-PC
  chooser, Beam link and Direct link now live on their own Home pages, so
  Send is only about the phone and its QR. The Beam link card says the other
  PC joins on the PC page, and PC transfers report their state there.
- **Every pane fits every language.** A permanent test lays out every window
  pane in all fifteen languages, including the new Home cards and tutorial.
- **Updates download in the background.** When a published release has its
  installer and checksum, HandDrop downloads and verifies it right away; the
  update card opens with the progress bar already moving and changes to
  **Restart now** when the file is verified. The hash check and the
  unsigned-build policy are unchanged.
- **One setup for every Windows PC, and updates that restart into it.** The
  0.1.6 release carries one universal `handdrop-setup_0.1.6_windows.exe` (also
  at the stable `handdrop-setup_windows.exe` link) with both the Intel/AMD
  (x64) and ARM64 builds inside; Setup installs the matching one. Copies under
  the old `_windows_amd64.exe` and `_windows_arm64.exe` names stay in the
  release and in `installer-checksums.txt`, so an installed HandDrop 0.1.5
  finds the update, downloads the same verified setup and restarts into 0.1.6
  from the window.

## [0.1.5] - 2026-12-15

### Added

- **PC to PC (Beam).** Two HandDrop PCs on the same network see each other by
  name over mDNS. Drop files in Send and click a nearby PC — done. The first
  contact asks for one Accept on the receiving PC; accepting pairs the two
  PCs (128-bit token, stored as a SHA-256 hash), so every later send needs no
  click, even after both apps restart.
- **Send to several PCs at once.** Choose… ticks one or many nearby PCs; each
  PC gets its own independent job and its own Accept, so one refusal never
  stops the rest. Two PCs with the same name stay distinguishable by address.
- **Folders keep their shape PC to PC.** Dropping a folder walks it and sends
  each file with its relative path; the receiver rebuilds the tree in its own
  folder, under the same ZIP preference and duplicate check as a phone batch.
- **Beam link across different Wi-Fi networks.** One Windows PC starts a
  private HandDrop network and copies one invite code (`HDB1|…`); the other PC
  pastes it, joins the Wi-Fi, registers with the host, and appears in Send as
  a normal chip. Several PCs can join one link (up to 32). Joining never saves
  anything by itself: the host validates the invite against its live hotspot,
  and the usual Accept and pairing rules still apply. No cloud, no relay.
- **Received video preview.** A received video gets a Preview action that
  opens the loopback viewer (`/view`): scrubber, carousel across the batch,
  fullscreen, and the original Download / Open in player / Show in folder.
  The viewer streams the original with HTTP Range — nothing is re-encoded.
- **Every content kind says what it is.** Live batches and incoming offers
  name their composition ("5 photos · 1 video", "Folder “Trip” · 12 photos");
  received tiles are labelled IMG / VID / AUD / ZIP by kind.

### Fixed

- **The updater accepts the newest release even when its version number is
  lower.** The newest published release by date is offered, not the highest
  version number, so a lower-numbered newer build is never skipped.
- **Faster file copies.** Uploads and PC-to-PC sends stream through a larger
  buffer, so a transfer is bounded by the network, not by copy calls.


## [0.1.4] - 2026-12-02

### Added

- **Any file, not only photos.** The pickers accept documents, video, audio,
  archives and unknown formats; a document keeps the name it was sent with,
  and a photo keeps the gallery's time-ordered name. Serving stays media-only:
  an SVG or an HTML file is a download, never a page.
- **A mixed batch says what it is carrying.** The drop page titles a hand-off
  by composition ("1 photo · 2 documents"), lists every file in one sheet, and
  gives each one the door it needs: press and hold a photo for the gallery,
  Open a PDF, text or video in the phone's viewer, Save anything into Files or
  Downloads, or take the whole batch as one ZIP.
- **The stage changes shape with the file.** A video or an audio file plays in
  place, a document shows a card with its type, name and size, and the sheet
  gives every photo a thumbnail. A homogeneous batch names itself ("3 videos",
  "2 documents") instead of calling everything a file.
- **Save all at once.** Where the browser can share several files, one tap sends
  the whole batch to the share sheet (Files, Photos, Drive) with the ZIP one row
  below for everything else.
- **The native window speaks the fifteen languages too.** A button beside the
  version cycles the catalogues and repaints every label in place; the choice is
  the one a scanned phone opens in. Relative times and "Sending 3 files…" take
  the language's plural rules, and the brand survives every catalogue.
- **Fifteen languages, switched without a reload.** English, Portuguese,
  Spanish, French, German, Italian, Dutch, Polish, Russian, Turkish, Arabic,
  Hindi, Japanese, Korean and Chinese share one catalogue across every page.
  The language chosen on the PC is the one the next phone opens in.
- **Whole folders from the phone.** The folder picker sends the tree with
  relative paths; the PC rebuilds the subfolders under the destination, refuses
  `..`, absolute paths and symlinks, and resolves collisions without replacing.
- **History on disk.** The PC's `/history` page lists what arrived (time, size,
  origin, folder) from `history.jsonl`, survives restarts, and opens or copies
  the path.
- **Picking is sending.** The receive page and the linked phone page count down
  from four and upload without another tap; **Choose different files** stops
  it. A batch over 20 files or 100 MB keeps the explicit Send button, and one
  silent retry absorbs a Wi-Fi hiccup before the error appears.
- **Text and links.** Both phone pages can send a note or a URL as a `.txt`,
  which lands in the arrivals card like any other file.
- **Limits before the upload.** The phone shows the 32 GB / 1,000-file ceiling
  and refuses an oversized selection before it crosses the Wi-Fi.
- **The iPhone keeps HEIC.** On iOS, Save and the archive use the untouched
  original; Android still gets the full-resolution JPEG.
- **Copy text on the drop page.** A `.txt`, `.md` or `.json` goes to the
  clipboard with one tap, with a textarea fallback on plain http.
- **The window opens where and how big you left it.** A drag writes the
  placement once; a monitor that is no longer attached cannot strand it,
  because a placement with no display falls back to the centre.
- **Ctrl+1, Ctrl+2 and Ctrl+3 go straight to Send, Receive and Settings.**
  The keyboard takes the same path as a tab click, so the slide, the remembered
  tab and the half-typed-PIN reset still happen.
- **The PC uses its own name.** The phone page now says `PEDRO-PC` instead of
  the same `HandDrop` on every computer, so two machines in one room are told
  apart at a glance. A name you chose yourself is kept.
- **Pause transfers from the tray too.** The menu row flips to Resume while
  paused, and the tray reads the same state as Settings, so the label cannot
  drift from what the server is doing.
- **Pause transfers.** A switch in Settings refuses new batches without
  closing the window or spending codes that are already open; downloads and
  saves under way keep working. Every phone path answers with the reason.
- **A first-run hint names the shortcut.** The window says once, in a short
  toast, which key starts a hand-off and where the code will appear; the hint
  records that it was shown and never becomes a banner.
- **Click the QR code to enlarge the window**, and click it again to go back.
  The code is the thing people lean in for; it is now the shortest path to a
  bigger one.
- **Files can be dropped straight on the tray icon.** The icon accepts the
  same selection as the window and starts the same batch; folders still
  expand. The drop target is a hidden window, so no second window appears.
- **The direct-link card answers a code that will not open.** While no phone
  has joined, the line that would list phones instead says to allow HandDrop
  through Windows Firewall.
- **Settings ends with a Session block.** The right column used to finish well
  above the left one; it now shows the address to type on a phone and what has
  already arrived, in photos and bytes.
- **The version badge is the update button.** When an update is waiting, the
  brass dot and the version open the update card; nothing permanent is added to
  the page.

### Fixed

- **Plural forms and the product name.** Russian, Polish and Arabic titles now
  read "3 файла", "3 pliki" and "3 ملفات" instead of one plural for every count,
  "3 photos" titles match the count rule, and "HandDrop" is never translated.

- **The Windows Send button offered only photos and videos.** The dialog now
  opens on Any file, with Photos, Documents and Archives one filter away.
- **The desktop window still said photos.** The drop sheet, the receive copy,
  the progress labels, the arrival card and every notification now say files.
- **A paused PC is not a Wi-Fi failure on the phone.** Receive, the linked
  phone page and the mobile queue now read the server's pause refusal and keep
  the batch, saying to resume in Settings instead of retrying or blaming the
  network.

### Changed

- **The window reopens on the tab you left it on.** Send, Receive and Settings
  are remembered between launches; the first state response applies the saved
  tab once, then only your clicks move it.
- **A batch in progress counts what already arrived.** The card reads
  `2 OF 3 SAVED` instead of repeating the keep-the-page-open line.
- **Moving the pointer no longer allocates.** The window used to copy its
  hotspot list on every mouse move; it now scans in place. `BenchmarkHoverLookup`
  measures 2,304 B and one allocation per event for the copy against zero for
  the scan.
- **An open tray menu follows every paused hand-off.** Its header tracks the
  aggregate of a Send and a Receive draining together, keeps the percentage
  when one direction finishes, and falls back to plain `PAUSED` when the last
  file lands; the card is repainted only when that text changes.
- **A pause reads as a pause everywhere, including parallel drains.** While a
  Send and a Receive finish together, the window strip, its hint, the tab line,
  Settings, the tray menu and its tooltip show one real aggregate; a completed
  direction stays in the denominator, so the value cannot fall while the other
  still moves, and both surfaces clear to plain `PAUSED` at the end.
- **A paused Receive shows files actually landing.** The phone declares its
  batch count before the upload, the server reports each staged file, and the
  window can show `1 of 5 photos landed` while the bytes are still arriving
  instead of claiming the code is idle under the pause.
- **The phone tells the same pause story as the window.** The desktop
  publishes its derived line to the loopback server, and the Receive page
  renders it from the upload's `loadstart`: the same `PAUSED · FINISHING`
  percentage, then plain `PAUSED`, then no line when resumed. Older state
  responses are discarded so a stalled read cannot rewind the text.
- **The received shelf counts weight as well as photos.** `Received photos ·
  8 · 23.6 MB` answers how much arrived without opening the folder.
- **The empty received shelf is a strip, not a card.** With nothing received,
  the shelf keeps the heading, one line and its actions in 144 px; the room it
  frees goes to the Send drop target, and Receive centres the whole page around
  the shorter shelf instead of leaving a band of paper at the bottom.

## [1.3.3] - 2026-12-01

### Added

- **The hand-off ends when the phone says it does.** The drop page has a
  **Finish** step, and the PC confirms it with a short toast over the page, so
  nobody is left on a blank tab wondering whether the photos arrived.
- **The fifth simultaneous upload waits and is then told to retry.** Four
  batches are written at once; the next one gets a retryable answer instead of
  turning every other transfer into a disk queue. A test holds the gate to it.
- **A session token now expires twenty-four hours after it was created**, even
  while it is being used: the sliding deadline alone let a page that polls
  forever keep access.

### Changed

- **One photo at a time is the save flow.** The phone shows the original on
  screen; **Save** hands that photo to the gallery and the next one appears.
  Above twelve photos it is still one ZIP, with a link back to saving them one
  at a time.
- **The archive a phone receives carries the JPEG for HEIC**, never the
  unreadable original, so a large iPhone batch opens on Android.
- **The page moves the keyboard's focus with the view**, and its hint names the
  gesture the device actually has instead of the iOS one on every phone.
- **CI analyses the Windows-only code** with staticcheck under `GOOS=windows`,
  and the hand-written ZIP writer has its own `node:test` suite.

### Fixed

- **A batch whose photos were all discarded no longer crashes the photo
  route**: it answers 410, and a reload shows "Nothing left to save" instead of
  a photo that does not exist.
- **The Finish note says what Finish does** instead of promising that the code
  disappears from the PC.
- **The direct-link dialog explains a missing network connection** instead of
  falling back to a generic failure.

## [1.3.2] - 2026-12-01

### Changed

- **The result of a Settings action is said under the control that ran it.** "HandDrop is up to date." landed at the far left of the window's footer strip, on the opposite side of the screen from **Check for updates**. On the Settings page the message takes the right end of that line now, directly under the link, and the slogan yields to it while it is showing. The pane itself is untouched: its own footer is 24 units tall and the PIN row reaches it on a short window, so the message stays in the window's footer band rather than inside the pane.

## [1.3.1] - 2026-12-01

### Fixed

- **The Receive page is centred in the window it is in.** The idle block only
  centred above 760 design units of pane height, so the ordinary 1280×900 window
  kept a 216-unit band under the shelf; any spare height is split between the
  top and the bottom now. The code card and the note beside it are one centred
  pair at every size as well — the drop was capped at 96 units, which left 220
  units of empty pane under the card at 1280 and 350 at full screen.
- **The Settings page sits above its footer instead of hanging from the tab
  bar.** The two columns are centred in the room they have when the window is
  taller than the page needs, and only then: on an 820×700 window the first
  version of the shift pushed the PIN row under the version line.
- **A narrow shelf keeps its heading whole.** "Received photos" was cut to
  "Received pho…" in the column beside a live code, because the header reserved
  210 units for **Open folder** whatever the width. The actions are measured
  first and stand down when the band cannot hold both.

## [1.3.0] - 2026-12-01

### Added

- **A photo carousel on the page a scanned code opens.** The QR drop page showed a grid of thumbnails and a two-step save (**Show photos**), so the design the phone pages share only appeared after a second tap. `/d/<id>` now opens on the same stage as the phone's Receive tab: one photo at the size it will be saved at, a `1 / 2` counter, round arrows over the image, the press-and-hold note, the batch size and **Discard this photo**. Only one original is decoded at a time, so a long batch costs no more memory than a single photo, and an arrow that has nowhere to go is hidden instead of dimmed.
- **The window animates from one timer.** The tab slide, the success beat when a batch lands and the shimmer on a loading row all read one 16 ms clock that starts when something moves and kills itself at the last frame; Windows' "show animations" preference cuts straight to the end state.
- **A finished transfer can reach the notification centre.** The tray balloon the app already used is exported as `native.Notify`.
- **The QR grid can be drawn without a bitmap.** `qr.Modules` returns the code's modules with the quiet zone trimmed, so the window and the phone can paint the same code themselves.

### Changed

- **The window and the phone pages are one product.** Both rooms are the phone's forest green on warm paper — light on ivory, the same green lifted on warm charcoal after dark. The brass/champagne dark accent is gone, so a dark window no longer reads as a second application; a test compares the window's palette with `tokens.css`.
- **The window reads as a printed folio.** Bahnschrift carries the headings and the wordmark, Segoe UI everything you read or click; the tabs are chips with the open one raised; Settings is two columns that share the window instead of a narrow strip; the drop sheet is one solid rim that warms under the pointer; the masthead is the caption strip, with the version, the theme switch and the window buttons.
- **A maximised window is laid out for the room it has.** Send, Receive (idle and waiting for a phone) and Settings all drew from the top: a fixed 380-unit sheet, a top-anchored column and a shelf capped at 216 left a large empty band under the content, and the receive code card sat against the left edge with half the pane blank. From 760 design units of pane height the block is centred and the code card and its note are one centred pair; an ordinary 1280×900 window is unchanged.
- **The phone's Receive tab is a carousel.** One photo at a time, a counter, arrows over the frame, **Discard this photo**, and **Finish** behind a confirmation. The empty state is a solid card with the same accent rule the window uses, and it no longer holds 400 px of empty card for one line.
- **The drop page speaks the same language.** The secondary action is **Discard this photo**, and the size line no longer repeats the count the counter carries.
- **`Wi-Fi` stops breaking in half** on a 390 px screen.
- **The design proofs render at 1280×900**, the ordinary window, instead of a size the window never uses.
- **The credential packages have a coverage gate.** `pinauth` and `session` must stay at or above 90% in CI (`.github/workflows/ci.yml`, `make cover`).

### Fixed

- **The Receive pane no longer promises a scan that does not exist.** The decorative code that sat in the pane before any code existed is gone; the card appears when there is a real code to scan, and the empty state is one button, one hint and the folder in one left-aligned block.
- **An empty shelf is a designed place, not a big blank card.** It keeps its heading, one centred line, and a height that belongs to the page.
- **Dead drawing code is gone.** `staticcheck` is clean again on both build tags.
- **The winget manifest carries the setup checksum, not the tray one.** The rendering script matched `_windows_amd64.exe` against every artifact, and the installer checksum list also carries the portable tray executable, so the setup hash was followed by a second hash on a line of its own and the manifest no longer parsed. The match is anchored on the `handdrop-setup_` prefix now, and the packaging test that compares the script output with the committed files caught it.

## [1.2.9.2] - 2026-11-30

### Fixed

- **A file name could stop a request.** `storage.SafeBase` truncated long names to keep their extension, and a name that was almost all extension (`0.` followed by 120 zeros) made that arithmetic go negative — a slice panic on upload. The name is now capped without the extension when there is no room for both, and a trailing dot is removed so Windows cannot store a different name than the one the server recorded. Found by the new `FuzzSafeBase`.
- **A malformed checksum list blamed the download.** `update.checksumFor` accepted any 64-character field, so a release file with a stray character reported “the installer checksum does not match” instead of saying the list was unusable. It now validates hexadecimal. Found by the new `FuzzChecksumFor`.
- **The update test no longer fails on a healthy build.** Windows Defender can hold a freshly written `.exe` for a moment, and the temporary directory then failed to clean up. The fixture is removed with a short retry.

### Changed

- **One PIN budget, everywhere.** `/api/pin` and `/api/security/pin` used a second limiter with its own threshold, so a phone could spend five tries on a code and another six on the PIN door inside the same two minutes. Both now spend from the same per-phone allowance as the QR gates, and a refusal says how many tries are left or how long the cooldown lasts.
- **One number per build, checked by the build.** `version.Version` now carries a comment saying what it is (the last released number, which the manifests and a tag test depend on) and what a local build does — `build-installer.sh` stamps it with `-X`, so the window, `/health` and the installer name agree within a build. The installer is built as `1.2.9.2`.
- **`/health` stops advertising the build.** The version is now returned only to loopback callers; a phone on the Wi-Fi still gets the machine's name, which mDNS already announces.
- **The phone stops polling in the background.** The liveness timer pauses while the page is hidden and backs off to 30 seconds after a failed answer, returning to six on the first good one.
- **Release archives are reproducible.** The build uses `-trimpath` and archive entries carry the commit timestamp, so two builds of one commit match.
- **Documentation caught up.** `docs/architecture.md` now lists the packages that grew after it was written and says the window is native, not a browser; the gallery page is linked from the README.
- **The window's painter is five files instead of one.** `appui_windows_paint.go` had grown to 2,323 lines holding every pane, dialog and primitive. It is now the frame setup (`paint`), the drawing kit (`kit`), the panes (`panes`), the controls (`controls`) and the dialogs (`dialogs`) — no logic changed, only where it lives.
- **The design proofs can be rendered again.** `go test ./internal/appui -tags proofs -run TestLookProofs` writes `docs/proofs/redesign`, which the repository used to track but could not reproduce: the generator had been a throwaway test.
- **The palette cannot drift in silence.** A test reads `frontend/tokens.css` and compares the colours the window installs against it, in both rooms and within a small tolerance, so a colour changed for the phone cannot leave the window behind.
- **The runtime keeps its threads.** `runServe` pinned GOMAXPROCS to four; a 12 MP decode benchmarks at 72.7 ms both at four and at eight, so the cap bought nothing and took CPU from the preview pool, the zipper and the GC.
- **Input edges are fuzzed.** Three targets now run on every push: the client-supplied file name, the bytes that decide a file's type, and the release checksum list.

## [1.2.9.1] - 2026-11-30

### Added

- **A close button on the phone, after receiving.** The Receive tab and the save screen of a QR drop now end with **Close page**. A tab the browser owns cannot be closed by a script, so the page tries `window.close()` and, when that is refused, replaces the site with a blank page: HandDrop leaves the screen and the browser stays exactly where it was, with no back entry that returns to it.
- **Free verification for every download.** `scripts/verify-download.ps1` checks the SHA-256, the Authenticode signature when a release has one, and the build-provenance attestation, in one command. `docs/verifying-a-download.md` explains what each signal proves and why SmartScreen still warns about a signed file with no reputation.
- **A free route to a signed release.** `docs/internal/code-signing.md` documents the SignPath Foundation programme, HandDrop's eligibility, the owner steps and the workflow job to add once the certificate is approved. Nothing has been submitted.
- **OpenSSF Scorecard.** A weekly workflow measures the repository's supply-chain posture and publishes it to code scanning.
- **Authenticode signing in the build.** `scripts/sign-windows.sh` signs the app payload, the setup program and the portable tray executable, verifies the chain and timestamps the signature. Without a certificate the build prints that the file is unsigned and continues; `REQUIRE_SIGNATURE=1` turns a missing certificate into a failure for a release.
- **`handdrop doctor`.** The command prints the config path, the save folder and whether it is writable, the port and whether something else owns it, the LAN address that would go in the QR, and the log path. It starts no server and changes no setting, so a phone that cannot connect can be diagnosed from a terminal.
- **An SBOM and a build-provenance attestation per release.** The release job now publishes an SPDX bill of materials and attests the built archives, so a download can be traced to the workflow and commit that produced it.

### Changed

- **The tabs are chips again, and the small print follows its sentence.** The numbered index (`01 SEND` with a rule under the open pane) is gone: three rounded chips now say where you are, and the open one is raised on the same paper the cards use. The send shortcut sits right after “select in explorer, then press” instead of being pinned to the far edge of the column, and the `Ctrl Shift V` keycaps moved with it. On the Receive pane the code motif that used to sit on the right is back — a quiet placeholder code above the folder it will save into.
- **The drop sheet is the picker, and it is the only one.** The pane offered the same action twice: a clickable sheet and a filled green **Choose photos** button underneath it. The button is gone. The sheet carries the ring, **Drop photos here.** and one line that says what to do with it; hovering warms it and turns its dashes accent, so it reads as the button it is. The footnote keeps only what the sheet cannot — the direct link and the `Ctrl Shift V` shortcut — and `HOW IT WORKS` stays in its column, now the single place that explains the hand-off end to end. The masthead also lost its `PHOTO HANDOFF` tagline: the wordmark stands alone, closer to the mark, with *Drop* set in the accent.
- **The Receive pane shows where batches land, in the card that used to be decoration.** The right-hand card held a fake QR motif, a "5-minute code" pill and a caption about scanning: none of it did anything, and all of it disappeared the moment a real code existed. It now names the folder, with the tail readable and the exact path under it, and a **Change folder** action that opens the same picker Settings uses. An empty shelf also lost its **Clear** action, which could only ever do nothing.
- **The window buttons are buttons now.** The close cross was a 1 px diagonal pair on a rounded square, which read as a stray mark. Minimise, maximise and close share one grammar: a disc appears under the pointer, and the glyph answers — accent for the two that keep the window open, red behind a paper-coloured cross for the one that closes it. The three glyphs are 2 px strokes at a matched optical size.
- **Both rooms were re-tuned rather than re-coloured.** Light keeps the ivory page but sets the cards a step cleaner and the rules warmer; dark moves off near-black to a warm graphite where the cards, the rules and the page are three distinct steps, with brass as the only saturated colour. Every small label still clears 4.5:1 on the surface it sits on.
- **Saving a phone batch is now a two-step decision.** When photos arrive from the phone the window shows **Save** with **Ignore** underneath it. Save opens a destination card that names the folder in one readable line (`Home › Pictures › HandDrop`) with the exact path under it and a **Change** button beside it; Change opens the familiar Explorer picker, and only **Confirm** copies the photos there. Nothing is written until Confirm, so the folder is always seen before anything lands in it.
- **The window now reads like a printed folio instead of a template.** The wordmark sets **Hand** upright and *Drop* in italic, sits against the hand icon and carries the accent in its italic word; the tabs are three rounded chips with the open pane raised on a sheet of its own, and a line at the far end saying which way the photos travel (`THIS PC → PHONE`, `PHONE → THIS PC`, `LOCAL ONLY · NO CLOUD`); the drop sheet keeps its dashed rim with a taller, evenly spaced rhythm and a hairline ring instead of a filled badge; the how-it-works steps are serif numerals joined by a hairline; an empty shelf is a dashed slot with *Nothing here yet.* set in serif rather than a grey sentence; settings sections carry their numeral in the same serif accent; and the Receive pane finally says where batches land (`SAVING TO` and the folder) in the space that was blank.
- **Nothing in the window sits on top of anything any more.** The received shelf gives its heading a band of its own with a rule under it, and an empty shelf is one centred group instead of a line wedged under the title; the Direct Link row owns the only click that is not the drop sheet, so a click is never ambiguous between two targets; the destination path is cut at the end, so it stays readable from the folder name; and Settings anchors **About** to the bottom of its card and caps the phone list to the room that is left — with four phones remembered, the About actions used to hang off the sheet. The three panes were re-spaced so the smallest window still breathes: the drop sheet is 292 tall instead of 314, the gaps are 20–24 instead of 8–12, and the shelf keeps two full rows at 660 tall.
- **The Direct Link card finishes the job in one place.** Both codes are on the same card: **1 · JOIN THIS WI-FI** with the network name and password beside it, then **2 · OPEN HANDROP** with the address under it, so the second scan no longer sends the user back to the Send or Receive tab to look for a code that lived somewhere else. It also names the trap that stops most people — when the phone warns the network has no internet, keep it joined — and counts the phones already on it.
- **A direct link redraws the codes it invalidated.** Starting or stopping the private network changes the address a phone has to open, and the window kept the code drawn for the old address, so a code created before the link would have opened something the phone could not reach. Both codes are now dropped and drawn again whenever the address changes.
- **The save step is one card, not a side column.** While a phone batch waits, the pane shows a single centred card instead of a QR column with buttons beside it: a mono eyebrow with the batch size, the count in the serif line, three capped previews, the names that arrived, then **Save** with **Ignore** under it. Save turns the same card into the destination — **SAVE TO**, the folder trail with the exact path beneath it and **Change** beside it — and **Confirm** takes the button's place, so the second step never moves what the eye is already on. The primary button dims and stops being a hotspot while **Choosing…** or **Saving…** runs.
- **The receive card no longer blocks the window while it works.** The folder picker and the copy both used to run on the window's own thread through a loopback request, so the window stopped repainting and ignored the mouse for as long as the picker was open or a large batch was being copied to a slow folder. Both now run off that thread, the card keeps painting (**Choosing…**, then **Saving…** in the footer) and the buttons stay clickable.
- **Every web surface now draws from one token layer.** `frontend/tokens.css` is the only file with colour values: ivory paper with forest green in light, espresso with brass in dark, plus one spacing, radius, shadow, type and motion scale. The phone page was rebuilt on it — sticky glass header with a status pill and editable device chip, top-anchored content, 52 px stacked actions, a real bottom tab bar that clears the safe area, upload rows with thumbnail, tabular size, 4 px progress and a status-coloured meta line, and quiet actions that are 44 px targets instead of underlined text. Inter is bundled locally (48 KB WOFF2, OFL) beside Newsreader. The desktop window paints with GDI rather than CSS, so it keeps its own layout but now reads the same palette (light and dark) from `appui_windows_theme.go`. Decorative hairlines stay at ~1.7:1; every real control boundary uses `--control-border` at 3:1 or better.
- **The home-screen hint says what it does, and only when it can.** “One tap next time” described nothing, and the card appeared even when the page could not reach the PC. It now reads **Skip the address next time**, gives the step that actually applies (Share → Add to Home Screen on iOS, the browser menu elsewhere) and the point of it — it then opens straight to the PC — and it is only offered while the session is alive.
- **The phone's photo grid costs a fraction of what it did.** The confirm screen drew every pick into an `<img>` at full resolution, so six 12 MP photos meant six 48 MB decodes — about a quarter of a gigabyte of bitmaps — to fill six 80 px squares, and a large selection pushed a phone toward a reload before Send was even tapped. Each tile is now decoded once at 256 px with `createImageBitmap` and cropped to the square: the same six tiles paint in 205 ms instead of 490 ms on the measuring machine and hold about 1.6 MB instead of 290 MB. Cropping matches the old `object-fit: cover`, the squares are reserved before their pixels exist so the grid never jumps, and a browser without scaled decoding falls back to the previous path.
- **The window can describe the frame it painted.** A `WM_COPYDATA` carrying the `HDPL` tag and a file path makes it write the hotspots and named regions of its last frame, in design units, with the scale it drew at. `tools/hdprobe -pin-demo` reads that instead of copying coordinates into the probe, so the live proof clicks the rectangles the running layout used; the four frames it writes are byte-identical to the ones taken when the coordinates were hard-coded.
- **Thumbnails are 2.4× faster and allocate 218,000× less.** The downscaler read every source pixel through `image.Image.At`, which cost an interface call and one heap allocation per pixel. It now reads each concrete image buffer directly, takes subsampled chroma once per output box, and splits rows across up to four workers. A 12 MP preview drops from 1.02 s to 0.42 s, the 320 px received-row tile from 215 ms to 68 ms, and peak allocation per thumbnail from 77 MB to 39 MB. Benchmarks live beside the code (`internal/storage/*_bench_test.go`), and the decode floor is measured separately so the scaler cannot hide behind it.
- **A photo is decoded once for both cache images.** The 2048 px preview and the 320 px received-row tile came from two decodes: the original was scaled and written, then read back and scaled again for the tile. Both now come from the same frame, so `TileFor` finds the tile already built. A 12 MP photo costs 0.43 s instead of 0.52 s, 5 MB less memory, and one less read per photo.
- **Dead Win32 declarations are gone.** Unused procedures, brushes and a colour that was assigned in both palettes but never read were removed, so a local `staticcheck` run on Windows is clean instead of reporting symbols the Linux CI never sees.
- **The `native` build tag no longer appears on the Windows installer.** It never changed the binary: the tray and both hotkeys live in `internal/native` as ordinary Windows code and were always compiled in. What the tag really did was hide that package's tests, which now run with the rest of the suite instead of waiting for a flag nobody passed.
- **The README names which download is which.** The installer, the portable tray executable and the zip are compared in one table instead of being left to guesswork.

### Fixed

- **The save buttons no longer fall off the pane, and Discard is now Ignore.** The receive card measured the batch from the top with no ceiling, so a batch of five files pushed the buttons and the ZIP switch under the footer where nobody could reach them; the layout is now measured from the buttons outward and shows at most three names. The button that drops a batch says **Ignore**, which is what it does, and the connection strip above the code says the same.
- **The phone page no longer offers Videos or Any file.** Those two links opened a picker for formats the rest of the flow does not carry, so a video sent that way reached the PC as a row with no preview and no place in the photo flow. The page now offers exactly what it supports: the camera and the photo library. The unused input and its wiring went with them.
- **The PIN editor no longer spills out of the settings card.** With the editor open, the six boxes and their two buttons were drawn below the card and across the footer, so **PIN SAVED** showed through them at the default window size. The editor is now a centred card of its own, modal for the settings pane, with the boxes, **Save PIN** and **Cancel** inside it; a refused PIN turns it red and says why. A pixel proof reads the box geometry the dialog records and checks every edge at 100, 125, 150 and 200 percent.
- **The 0.1.2.1 entry described features that were not in the build.** It now says what the local beta actually is: the published 0.1.2 interface with a fourth version number and no release.
- **Every loopback-only route is covered by one test.** The routes register through a helper that records their patterns, and the test walks that list instead of a copy that rots: LAN peer, foreign `Host`, foreign `Origin`, forwarded header and cross-site fetch must all answer 403.

## [0.1.2.1] - 2026-11-29 — unpublished local build

This build is for local testing only. It has no tag and no GitHub release; the
latest public release remains 0.1.2. Its interface and behaviour are the ones
shipped in 0.1.2, so a local test never hides a difference a user would not
see.

## [0.1.2] - 2026-11-29

### Added

- **Visible update progress.** The update card now shows the release being downloaded, the bytes received against the installer size (for example **1.0 MB of 5.2 MB**) and a progress bar that advances with the download. The installer is checked against the release's `installer-checksums.txt` before the card offers a restart.
- **Restart into the new build.** A verified installer leaves the card at **READY TO RESTART**; **Restart now** starts the silent installer, closes the old window and relaunches the new build. A failed download shows the error and a **Try again** action instead of closing the app.

### Changed

- **The updater waits for the user.** Downloading no longer launches the installer in the same request. The server prepares and verifies the file, the window mirrors its progress, and only the restart action launches it.

### Fixed

- **The clone note now matches the repository.** A fresh checkout is small because the generated visual-audit frames are untracked, but the full history still contains them; a shallow clone avoids downloading that history.

## [0.1.1] - 2026-11-29

### Added

- **Direct link on Windows.** **Settings → Direct link** creates a temporary Windows Mobile Hotspot with a random WPA2 SSID and password, draws a Wi-Fi QR, and pins every new Send/Receive code to `192.168.137.1` until the link is stopped or the app quits. It is an explicit action, never a background hotspot; stopping restores the LAN address.
- **Honest transport in the connection strip.** A code opened over the direct network says **CONNECTED · HANDDROP HOTSPOT** (and **READY · DIRECT LINK** before the scan), while the existing LAN flow keeps saying **READY TO CONNECT** and **CONNECTED**. `internal/connection` holds the shared phases and both directions use it.
- **Visible delivery progress and completion.** The phone's save page now sends a page acknowledgement after the download starts, the share sheet finishes, or the gallery loads its full-size image. The PC card shows byte progress while originals are served, then **READY ON PHONE** and **HAND-OFF COMPLETE**. This is deliberately not a claim that the phone's OS indexed the file in Photos or Downloads.

### Fixed

- **Direct link readiness.** `POST /api/hotspot/start` now waits until the new address accepts a connection before it reports the network as ready, so the first QR scan cannot open a page that times out.
- **A direct link left behind by a crash.** A `HandDrop-*` hotspot from a previous run is now recognised as stale: **Create direct link** stops it and creates a fresh network with a new password, and **Stop direct link** can take it down instead of telling the user to use Windows Settings.

### Changed

- **A README built around the product.** It now opens with the HandDrop mark and wordmark, a short explanation, the two directions and the direct link, then install, privacy, screenshots and build notes. The long configuration and limits sections moved to `docs/configuration.md` and `docs/limits.md`.
- **A smaller working tree.** The generated visual-audit frames (263 PNGs, about 22 MB) are no longer tracked, so a fresh checkout stays small; the full history still contains them, and a shallow clone avoids downloading that history. The curated README screenshots are still tracked.
- **New screenshots.** The desktop window, the direct-link card and both phone pages were recaptured from the 0.1.1 build.

### Security

- The direct link is WPA2 on the radio, with a per-session password served only by loopback routes. It is not additional end-to-end encryption: the files remain plain HTTP inside that private network, and the PC is the access point.

## [0.1.0] - 2026-11-28

First public release. Everything below ships in it.

### Added

- **Duplicate detection on the receiving side.** A phone batch is compared with the destination folder by size and SHA-256 before it is moved, so sending the same photo twice no longer leaves `photo (1).jpg`. The PC reports how many were already there and keeps the original file untouched.
- **A log file you can actually read.** `handdrop.log` is written beside `config.json`, rotated at 1 MB (one previous generation kept), mirrored to stderr, and openable from **Settings → Open logs**. A double-clicked binary used to lose every error message.
- **Compression and revalidation for text assets.** CSS, JS, JSON and SVG responses are gzipped when the client offers it, and embedded assets now carry an ETag, so a returning phone gets a 304 instead of the same script. Photo, ZIP and SSE responses are untouched.
- **Static analysis in CI:** `staticcheck` (default and `native` builds), `govulncheck`, CodeQL and Dependabot, plus a single `make check` for the same steps locally.
- **Reduced-motion support** on every page: the paper/ink shell now honours `prefers-reduced-motion` instead of animating regardless.
- **Rendered screenshots in the README**, taken from the existing visual audit and stored in `docs/screenshots/`; the 774-image audit output itself is git-ignored.

### Changed

- `internal/server` is split by flow (`auth.go`, `handlers_desktop.go`, `handlers_share.go`, `handlers_drop.go`, `handlers_receive.go`, `files.go`, `io.go`, `local.go`, `limits.go`, `compress.go`, `assets.go`) instead of one 3,068-line `server.go`. No route or behaviour changed; the same tests cover it.
- The clipboard hotkey card, QR and theme handlers moved to their own files, and three dead declarations (`procRoundRect`, `qrFontIcon`, `isWord`) were removed.

- **Hardened local routes and recovery:** Host/Origin/Sec-Fetch-Site validation, no proxy-forwarded trust, atomic writes and acknowledgements after every moved file, resumable partial saves, safe ZIP cleanup, bounded session/trust histories, lazy HEIC previews in the temp cache, conditional `/api/state`, desktop keepalive, upload progress/cancel, clear-arrivals and a manual folder-path fallback. Every item ships with a test; `go test ./...` covers them.
- **Lossless originals:** every upload is now stored exactly as received. HEIC/HEIF keeps the canonical `.heic` file and gets a separate JPEG preview; downloads and ZIP entries always use the original bytes. No resize, recompression or metadata rewrite happens to a saved photo.
- **Honest batch limits:** 1,000 files per batch and a 2 GiB whole-request limit, enforced on the server and shown in the app and README. The limit is a constant (`MaxBatchFiles` / `MaxUploadBytes`) with a documented rebuild path, not a client-side illusion.
- **Theme switch:** a shared sun/moon SVG button on every page flips the paper/ink palette instantly. The choice is stored in `localStorage`; the system preference is only the initial default.
- **Pending receive + Save modal:** a phone batch is staged instead of being written immediately. The PC shows the photos with **Save** / **Not now**; **Save** opens a folder + **One .zip** dialog. The native Windows folder picker replaces the path text field, and the chosen folder is remembered for the next batch. ZIP entries stay byte-for-byte stored.
- **Optional Security mode** in Settings: when on, the PC asks for the six-digit PIN in a focused dialog before saving a received batch, while PC-to-phone saves ask on the phone. Enabling it or changing the PIN clears remembered browser cookies; the PC's loopback traffic stays exempt.
- The desktop Settings drawer lets the owner choose a masked six-digit Access PIN; the PIN is never shown back, and Security mode cannot be enabled without one.

- **Credential hardening:** the six-digit Access PIN is stored as a salted scrypt hash (`security_pin_hash` / `security_pin_salt`), never as plaintext. Legacy `security_pin` values are migrated and removed on load. A phone that authenticates now receives an HttpOnly `handdrop_session` cookie instead of keeping the session token in `localStorage`; query tokens remain for QR links and older clients.
- **Safer previews:** JPEG, PNG and GIF uploads now get a 512 px JPEG thumbnail in the temporary preview cache, not beside the original. `?preview=1` works on every supported image, and non-image/video/audio files are forced to download with `X-Download-Options: noopen` instead of rendering as a document.
- SSE receive events now send only changed payloads. Uploads lease their inbox request so a slow phone transfer is not swept by the QR deadline.

- New paper-and-ink identity across the desktop window, guest phone, receive, drop and linked-phone pages: warm paper, ink, one vermilion accent, serif display type, mono data, thin rules, a framed QR and a contact-sheet gallery. No gradients, glass or blue SaaS surfaces; the same lens mark is the favicon and the installed-app icon.
- `Ctrl+Shift+R` opens the receive card without touching the tray (configurable as `receive_hotkey`); the context menu now offers **Send clipboard**, **Receive code**, **Open received folder** and **Quit**, with both shortcuts shown in the window settings.
- The tray icon is drawn at runtime as the lens mark; the window and phone pages share the same `/icon.svg`.
- The desktop window refreshes `/api/state` only when it needs to: every 4 s idle, every 2 s while a receive code is open, and every 8 s while hidden. Requests no longer overlap, and the arrival and linked-phone lists redraw only when their content changes, so thumbnails no longer reload on every poll.
- Every `Ctrl+Shift+V` batch gets its own 128-bit link and its own QR code, valid for five minutes (`drop_minutes`); selecting several files in Explorer sends them as one batch, a second batch invalidates the first, and closing the card deletes the link and its temporary files.
- The hotkey card is now 300×344 px beside the pointer: only the batch QR, a photo count and a close button, with a short fade-in and no focus steal.
- The phone page behind that QR is a compact save sheet: it previews the batch, uses the phone's native share sheet on **Save 2 photos** in a secure context after `canShare` confirms the files, and otherwise follows one delivery ladder — Android 1 photo downloads in one tap; iOS 1 and both systems with 2–4 photos show originals inline; 5–12 photos use a guided carousel; 13+ use one ZIP with a three-step guide. Expiry and discard still refuse the link.
- The save sheet fetches its batch once, before announcing a share, so `navigator.canShare({files})` is evaluated on the actual files. Native sharing is capped at 10 photos / 32 MB; when the browser says no, the sheet falls back to one browser-built ZIP. Inline drop files are cacheable for their five-minute life, so previews, share and ZIP reuse the same bytes.
- Multi-file saves are now one browser-generated ZIP (`store` method, CRC32) for batches up to 96 MB; the server's existing `/zip` remains the fallback for large batches. A 3-file ZIP is checked by `unzip -t`, and the final screen says **Download ready** with a retry link, never “Saved” before a file was handed to the browser.
- Phone previews are capped at four files, 3 MB each and 6 MB total. A batch whose first files are 11–27 MB photos now downloads only the small previews (or just `+N`), instead of pulling tens of megabytes before Save.
- Native Explorer batches stream each file from disk into a multipart pipe instead of reading every byte into RAM and then copying the whole batch into a second buffer. The 151-file / 147 MB load test dropped from a **529 MB heap peak / 606 MB Sys** to **3.5 MB / 18 MB**, and the upload stayed slightly faster (997 → 863 ms).
- Receive QR, the other direction in one scan: **Receive → Generate QR** in the app (or the tray icon / `Ctrl+Shift+R`) creates a fresh 128-bit code with a visible timer. The phone opens the picker, chooses photos and taps Send; the PC stages the batch and shows **Save** / **Not now**. Five minutes for the QR, one use, no path typing.
- The desktop window is now two separate tabs: **Send** (a batch becomes one QR, then only the QR remains) and **Receive** (Generate QR, timer, cancel, just-arrived strip). The Send tab uses `/api/drop`, and each drop exposes `/d/{id}/qr.png` and `/d/{id}/photo?i=N`.
- `internal/inbox` stores receive requests with their own token, one upload, expiry and cancellation; HTTP tests cover the page, QR, send, 409 on a spent code and loopback restrictions.
- After a receive, the native PC asks **“Copy them to the clipboard?”**. Yes puts the files on the Windows clipboard as a file drop list (CF_HDROP) and the first photo as PNG; No leaves them in the destination folder. The loopback receive state now carries the local paths; the phone's page state deliberately does not.
- **Linked phone:** completing a receive code also pairs that browser with the PC for `remember_days` (30 by default). The success page offers the stable `/phone` page, which opens the gallery and sends without a new QR or PIN; the native PC still asks before copying. The QR remains the guest path and the only way to link a new phone. Linked phones are listed and revocable in **Settings → Linked phones**.
- `internal/pair` stores only SHA-256 hashes of 32-byte pairing tokens in `paired.json`, with sliding expiry, a 16-phone cap and revocation. `GET /api/phone/inbox` is loopback-only and lets the native tray ask about the clipboard for sends made from `/phone`.
- HTTP tests cover the link-after-receive flow, the stable upload, path privacy, session-reset survival, revocation and 401, and non-local callers.
- The terminal banner prints a scannable ASCII QR of the phone link, so a headless or Linux/macOS setup still has a first-visit door.
- The tray menu and window now use **Access PIN** for the one PIN that remains, so it cannot be confused with the removed pickup PIN.

### Changed

- The QR keeps its five-minute life, but an already-opened drop/receive sheet gets a quiet two-hour grace period with no visible countdown. This removes the old timer from the save page and from the phone receive page; the PC receive card still shows its QR countdown until the phone connects.
- Save-sheet batches no longer offer an unsafe individual-download path. When native share is confirmed, the choice is **Share N photos** or **One .zip**. Without share, the ladder is explicit: **Android 1 photo** has a one-tap **Save to Gallery**; **iOS 1 and Android/iOS 2–4** keep original images on screen, with Android adding a **Save to Gallery** link under each photo; **5–12** switch to a guided one-at-a-time carousel with a **Photo N of M** counter, Previous/Next and the ZIP as a secondary escape; **13+** download one ZIP and immediately show a three-step extraction guide (Safari/Files → Share → Save Images on iPhone, Files → Extract → gallery on Android). Above 24 MB the originals are shown one at a time so the browser can release each decoded image instead of holding four 48 MP photos in memory; the carousel preloads only the next image and only within that budget.
- Receive pages say the photos land in the folder chosen on the PC instead of promising the default folder.

- Replaced the phone → PC PIN handoff: **Send with a PIN** and **Receive with PIN** are gone. The PC asks with a QR and the phone answers with photos. `handoff_minutes` is removed; `drop_minutes` now covers both directions.
- Send and receive share one Win32 card: the same paper geometry, a vermilion top rule and a stamp-like check for success. Send shows only the QR, the count and the X; receive adds the live countdown. The X cancels the receive code on the server.
- The tray left click opens the receive card; **Open HandDrop**, **Send clipboard**, **Receive code**, **Open received folder** and **Quit** live in the context menu.
- Received-file previews moved from `/r/{id}` to `/received/{id}`, so `/r/{id}` can be the receive page.
- The desktop window is opened at `127.0.0.1/desktop/` instead of the LAN address.
- Removed the arbitrary `01 / 02 / 03 / SET` section numbers from the desktop window and raised the smallest mono labels from 8 px to a readable 9–10 px. Tabs, headings and thumbnails got a quieter hover/active state; the settings drawer closes on Escape and returns focus to its trigger.

### Fixed

- **Interrupted uploads are no longer treated as complete batches.** A truncated multipart body now returns a retryable error instead of a false success. Receive codes reopen with their staging removed; a linked phone keeps the complete files that arrived before the break, and a retry does not duplicate them. Interrupted share uploads remove their partial files instead of leaving orphans.
- **Storage failures explain themselves.** Disk-full, permission and missing-folder errors now use short actionable messages (with `507` for insufficient storage) instead of raw filesystem text or a generic failure. The receive and linked-phone pages show how to recover without restarting the app.
- **Batch limits fail honestly.** The 2 GiB boundary is checked before multipart parsing, and the 1,000-file limit is enforced and explained. A batch at exactly 2 GiB is accepted; one byte over is refused without reading the body.
- **Extreme names and large batches are covered.** Server tests cover traversal-style client names, 1,000 small files, 16 concurrent linked-phone uploads, interrupted receive/phone/share uploads and retry deduplication.
- A partial receive save can be retried without deleting files already moved to the destination; a discard or expiry only removes staged bytes. A slow download pins its drop so the TTL sweep cannot remove the directory mid-transfer. The mDNS TXT record no longer exposes the Access PIN or URL.
- HEIC downloads no longer return a converted JPEG: the original `.heic` is canonical, while `?preview=1` and the desktop thumbnail use the JPEG. This closes the last place where a photo could lose quality on the PC-to-phone path.
- Opened receive and phone success copy no longer claims the default HandDrop folder when the user chose another folder or a ZIP.

- Uploads with an advertised `Content-Length` over the 2 GiB limit now get a clean 413 before the multipart parser creates a temp directory or reads a byte. Chunked uploads that cross the limit still keep the files that already landed, but report `partial: true` with the saved count instead of a false 200. The receive and linked-phone pages say how many photos arrived and what to do next.
- Mobile preview and asset requests no longer sit behind a ten-minute browser cache, so a rebuilt server cannot keep serving yesterday's drop script. Inline photos keep their five-minute cache.
- The native tray and card called `FillRect` and `FrameRect` through `gdi32.dll`; both live in `user32.dll`, so the tray could panic before the first card was drawn. They now resolve against the correct DLL.
- The Windows test harness no longer lets an indexing race in `t.TempDir` fail an otherwise green suite; cleanup retries instead of reporting "The directory is not empty".
- Receive thumbnails now revoke their object URLs when a different selection is made, and the linked-phone page uses a two-tap inline unlink instead of `window.confirm` / `window.alert`.
- **Generate QR** ignores a second tap while the first code is being created, and the receive status poll no longer overlaps itself on a slow network.
- The desktop window's local-only calls (`/api/state`, `/qr.png`, sharing and the new receive panel) no longer answer 403 when the window is opened on the PC: the tray now opens the loopback URL, not the LAN one.
- The `Ctrl+Shift+V` hotkey (Windows, `-tags native`) no longer answers "copy an image first" to prints from the Snipping Tool: it now accepts raw PNG clipboard bytes, DIBV5 bitmaps and files copied in Explorer, normalizing the extension from the file's magic bytes so the phone still opens them inline.
- Clicking a photo in Explorer (or on the desktop) and pressing the hotkey now just works: with an empty clipboard over an Explorer window, the tray copies the selection itself before sending.
- The hotkey no longer opens a browser tab on the PC: it shows a small always-on-top card with that screenshot's QR code (no focus steal, closes on ✕, auto-closes after its five minutes). The upload itself now goes over loopback, fixing a 403 that broke the hotkey whenever `-lan` was on.
- Hotkey activity is logged to stderr (shared filename, popup shown/dismissed, failures), so a headless check can see what the tray balloon said.

### Earlier preview work

Before the first public release the project went through three internal
previews that built, in order: the HTTP server with streaming uploads and
duplicate detection; the desktop window with PIN sharing and the three-OS CI;
and then HEIC conversion with orientation repair, trusted devices, mDNS
discovery with `handdrop discover`, the native Windows tray with global
hotkeys, six release binaries and the winget, Homebrew and Flatpak manifests.
They were never published separately, so their changes are part of this
release rather than of an older one.
