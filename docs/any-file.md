# Any file, not only photos

HandDrop always moved bytes: the upload stream, the staging folder and the ZIP
builder never looked at a file's type. What was photo-shaped was the surface —
`accept="image/*"` on every picker, tiles that assumed a picture, and copy that
said "photo" everywhere. This page describes what the app does now that the
surface matches the transfer, and the cases each phone actually produces.

## The two directions

**Phone → PC.** A picker (or the camera) hands the browser a `File`. The page
posts it as one multipart request to `/r/{id}/send`. The PC streams each part
to its staging folder under a sanitised name, keeps the bytes untouched, and
lists it in the Receive tab. **Save** moves the staged files into the folder
you chose. A document keeps the name the phone sent, with the platform's
forbidden characters replaced and `-2`, `-3` added when a name is already
taken. A photo or a video keeps the time-ordered name the gallery flow has
always used, so the folder stays in arrival order.

**PC → phone.** Files dropped on the PC (or sent with <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>V</kbd>)
appear on `/d/{id}` one at a time. **Save** hands the current file to the
phone; the arrows move through the batch. A batch titles itself by what it
carries ("3 videos", "1 photo · 2 documents"): a video or an audio file plays
in the stage, a document shows a card with its type and size, and **See all**
lists the whole batch with a thumbnail for every photo. **Open** reads a PDF or
plain text in the phone's own viewer; **Save** puts a photo in the gallery and
any other file in Files or Downloads. Where the browser allows it, **Save all
at once** hands every file to the share sheet in one tap. A batch above twelve
files, or one the phone cannot hold in memory, becomes a single ZIP.

## What each kind of file does

| What you send | Phone → PC | PC → phone |
| --- | --- | --- |
| JPEG, PNG, GIF, WebP, AVIF | Original bytes, thumbnail in the confirm grid | Shown full size; **Save** → gallery (iOS share sheet, Android download) |
| HEIC / HEIF (iPhone default) | Original `.heic`, plus a JPEG preview built on the PC | Previews use the JPEG; the ZIP carries the full-resolution JPEG because galleries cannot open HEIC |
| ProRAW / DNG | Original `.dng`, no decode attempt | Extension badge, downloaded as-is |
| Live Photo | The still image; the paired `.mov` travels separately if the picker offers it | Both are separate entries |
| Video (MP4, MOV, WebM, MKV…) | Original bytes, `VID` tile | `VID` badge; **Save** downloads or shares the video |
| Audio (MP3, M4A, WAV, FLAC…) | Original bytes, extension tile | Extension tile; downloaded or shared |
| PDF, DOCX, XLSX, PPTX, ODT… | Original bytes, extension tile | Extension tile with the name and size; Files/Downloads via the share sheet |
| ZIP, RAR, 7Z, TAR, GZ | Original archive; it is **not** unpacked | Original archive; the phone unzips it |
| TXT, CSV, MD, JSON | Original bytes, `TXT`/`CSV` tile | Attachment, never rendered as a page |
| Anything unknown (`.obj`, `.psd`, `.ipa`, no extension) | Kept with its own extension and its own name, or `.bin` when there is none | Attachment with the same name |
| A 0-byte file | Accepted and listed; the PC shows 0 B | Accepted; download is an empty file |
| A file above the batch limit | Rejected with a clear message; configured limit applies | ZIP path or one at a time, whichever the phone can hold |

## iPhone

Safari has no filesystem picker, so every path goes through the system UI:

- **Photos.** "Choose files" opens the Photos/Files sheet. HEIC arrives as
  HEIC; the PC builds the JPEG preview, so the Receive tab still shows a
  thumbnail.
- **Files app (iCloud Drive, On My iPhone, Downloads).** The same picker
  reaches documents, archives and videos. Names are preserved.
- **Share sheet.** From another app, "Share → HandDrop" is not installed as a
  target (there is no app); the working route is Files → Share → copy the file
  into the HandDrop page, or pick it from the page itself.
- **Saving from the PC.** `navigator.share` is available on HTTPS and
  `localhost`. It opens the share sheet, where **Save to Files** puts the file
  in iCloud Drive or On My iPhone. A plain `http://` LAN page cannot use it;
  the page then downloads to Files and says so.
- **Long press.** For a photo, pressing and holding the original is still the
  shortest route to **Save to Photos**. That gesture only exists for images;
  documents use the share sheet.

## Android

- **Chrome's picker** is the Storage Access Framework: Images, Video, Audio,
  Documents and "Recent" are all reachable, and multiple selection works.
- **Share sheet.** Chrome's share target receives the file and posts it the
  same way; "Share → Chrome → HandDrop" works once the page is open.
- **Saving from the PC.** A download lands in `Download/`, and the notification
  offers "Open with" for the right app. The share sheet is used when the page
  is on HTTPS, which lets the file go straight to Drive or another app.
- **Camera.** The camera button uses `capture="environment"`, so it opens the
  camera rather than the gallery.

## Desktop browser

The same pages work in a desktop browser on the LAN: the picker is the OS file
dialog, the confirm grid shows the same tiles, and **Save** downloads into the
browser's download folder. This is how a Linux or macOS machine that is only
running the server can send a file to the PC.

## What the server does with a name and a type

The rule is "carry the file, decide only how to hand it back":

- **The extension is kept.** `report.docx` stays `report.docx`. An unknown
  extension (`.obj`, `.epub`, `.ipa`) is kept too, because the receiving
  program — not HandDrop — knows what it is.
- **No extension becomes `.bin`.** There is nothing to preserve, and `.bin` is
  an honest answer.
- **Active documents are inerted.** `.html`, `.svg`, `.js`, `.xml`, `.php` and
  their relatives are never rendered by HandDrop: the linked-phone upload
  stores them as `.bin`, and every other path hands them back as an
  attachment. A file that can run on the PC's own origin is not served from it.
- **Only media is inline.** JPEG, PNG, GIF, WebP, AVIF, HEIC/HEIF, BMP, TIFF,
  video and audio can be rendered by the browser. PDFs, archives, documents and
  unknown bytes are sent as `attachment` with `X-Content-Type-Options: nosniff`.
  `image/svg+xml` is deliberately **not** in the inline list: an SVG is a
  script host.
- **The bytes never change.** No recompression, no metadata rewrite, no
  renaming inside an archive. The one exception is a HEIC preview, which is an
  extra file in the cache, never a replacement.

## Pastas, histórico e idioma

O botão **Choose a folder** usa `webkitdirectory` e envia cada ficheiro com o
seu `path` relativo no mesmo multipart de sempre — não há um segundo caminho de
upload. O PC valida outra vez (`SafeRel`), recusa `..`, caminhos absolutos,
letras de unidade e symlinks, preserva subpastas e acrescenta `-1` quando um
nome já existe. Onde o browser não suporta pastas, o botão fica escondido em
vez de prometer o que não faz.

O histórico vive em `history.jsonl`, ao lado do `config.json`, e a página
`/history` (só loopback) lê-o do disco, com hora, tamanho, origem e pasta. Os
caminhos são copiáveis e só podem ser abertos se constarem do histórico.

As páginas do telemóvel e a do histórico partilham quinze catálogos
(`frontend/i18n.langs.js`) e um motor (`frontend/i18n.js`) que troca de língua
sem recarregar: cada nó guarda o texto inglês de origem e é repintado no lugar.
A escolha vive em `localStorage` e no cookie `hd_lang`; o PC grava a sua em
`config.json` e o servidor semeia o cookie do próximo telemóvel com ela. Na
janela nativa, a língua escolhe-se no topo, num pequeno retângulo à esquerda da
versão: o clique abre a lista das quinze línguas e a mudança é imediata. As
Settings já não têm botão de língua. Sem escolha, segue `Accept-Language` e, por
fim, inglês. `node --test
frontend/i18n.test.js` falha se faltar uma chave, houver duas iguais, sobrar uma
sem uso ou faltar uma frase com contagem em qualquer língua.

## Text, links and the four-second undo

Both phone pages accept a note or a URL in their **Send text or a link** composer.
It travels as a `note-<time>.txt` through the same door as every other file, so
the PC's arrivals card, folder and history stay the single source of truth.

On the receive code and the linked phone page, picking files is the decision:
a four-second countdown starts the upload, and **Choose different files** stops
it. A batch over 20 files or 100 MB keeps the explicit Send button. The phone
also shows the ceiling (32 GB and 1,000 files) before the upload and refuses an
oversized selection locally, instead of spending the Wi-Fi to earn a 413.

## Quality: what is guaranteed, and the one exception

- **Every original is byte-for-byte.** An upload is streamed to disk, never
  decoded, resized or re-encoded, and the download is that same file. The tests
  hash a PNG, an animated GIF, an MP4, a ZIP, a PDF and a text file in both
  directions and inside the archive, and fail on a single changed byte.
- **A GIF keeps its animation.** Only the tile preview is a still frame; Save
  and the archive carry the original GIF.
- **Video and audio are not transcoded.** They stream with Range requests, so a
  large video plays and resumes without being copied through memory.
- **The ZIP stores, it does not deflate.** Entries are copied as-is; a JPEG
  inside is the same JPEG.
- **Previews are separate files.** A thumbnail never overwrites an original; it
  lives in the app cache.
- **HEIC is the one exception.** The original is stored untouched. Android's
  gallery cannot open HEIC, so there the page shows and saves a full-resolution
  JPEG (one lossy re-encode, no downscale) and the archive carries that JPEG
  named `.jpg`. On iOS, Save and the archive use the untouched HEIC, and the
  page still offers **Keep the original HEIC** where the browser needs the JPEG.

## Limits and honest edges

- A batch is capped by the configured size limit and by 1,000 files; the phone
  trims before uploading and the PC says how many arrived.
- The phone builds a ZIP up to 96 MB; above that the PC builds it. A ZIP of
  files is not unpacked by HandDrop.
- Folders are not sent as folders: the picker hands over files. Empty
  directories cannot be represented.
- iOS may unload a backgrounded page mid-upload; keep the page open, as the
  hint says.
- HandDrop does not scan for malware. It is a transfer between devices you own
  on your own Wi-Fi; a received `.exe` is still an `.exe`.

## Testing the matrix

The Go tests pin the parts that are easy to regress: an unknown extension
survives `Save`, an active document becomes `.bin`, an SVG is never
`inlineSafe`, and a document keeps its MIME type. The frontend has no test
runner; the tiles are checked by loading each page with a PDF, a ZIP and a
video in the picker.
