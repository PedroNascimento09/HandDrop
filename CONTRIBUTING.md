# Contributing

Thanks for looking. This project is small on purpose; the bar is quality over
quantity.

## Setup

You need Go 1.26 or newer. Nothing else. CI builds and tests on 1.26 for
Windows, macOS and Linux — the minimum `go.mod` promises — and runs the full
suite again on 1.27, so a standard-library change shows up before the minimum
moves.

```bash
git clone https://github.com/PedroNascimento09/HandDrop
cd HandDrop
go build -o handdrop ./cmd/handdrop
./handdrop -lan
```

Open `http://127.0.0.1:8778/desktop/` for the PC window and the printed address
on a phone for the mobile page.

## Windows installer

`make check` builds the binaries, not the installer. On Windows:

```bash
scripts/build-installer.sh 0.1.2.1 amd64
```

It needs Inno Setup 6 (`ISCC.exe` on `PATH`, or in
`C:\Program Files (x86)\Inno Setup 6`). The installer contains the same app as
the archives: the tray and both global hotkeys are regular Windows code in
`internal/native`, not something a build tag turns on.

## Code signing

`scripts/sign-windows.sh` signs and verifies any Windows executable, and the
installer script calls it for both the payload and the setup program, so the
installed `handdrop.exe` is signed too. It finds `signtool.exe` in the newest
installed Windows SDK.

```bash
SIGN_PFX=/path/to/certificate.pfx SIGN_PFX_PASSWORD=... \
  scripts/build-installer.sh 0.1.2.1 amd64
```

| Variable | Use |
|---|---|
| `SIGN_PFX` + `SIGN_PFX_PASSWORD` | A `.pfx` on this machine |
| `SIGN_PFX_BASE64` + `SIGN_PFX_PASSWORD` | The same file base64 encoded, as CI secrets (`WINDOWS_SIGN_PFX_BASE64`, `WINDOWS_SIGN_PFX_PASSWORD`) |
| `SIGN_THUMBPRINT` | A certificate already in the user's store, which is how a hardware token or a cloud HSM is used |

Without any of them the build prints `note: ... unsigned` and continues, so a
local beta never needs a certificate. Set `REQUIRE_SIGNATURE=1` in a release job
to make a missing certificate a failure. A signature that does not chain to a
trusted root also fails the build; `ALLOW_UNTRUSTED_SIGNATURE=1` downgrades that
to a warning and exists only for testing with a self-signed certificate.

Signatures are timestamped (`SIGN_TIMESTAMP_URL`, DigiCert by default), so they
keep verifying after the certificate expires.

No certificate and no budget? HandDrop is eligible for the free SignPath
Foundation programme for open-source projects: the application, the owner steps
and the workflow job to add after approval are in
[docs/code-signing.md](docs/code-signing.md).

## When a phone cannot connect

```bash
handdrop doctor
```

It prints the config path, the save folder and whether it is writable, the port
and whether something else owns it, the LAN address HandDrop would put in the
QR, and the log path. It starts nothing and changes nothing.

## Driving the live window

`tools/hdprobe -pin-demo docs/proofs/pin-dialog` asks the running window to describe the frame it painted (`WM_COPYDATA` with the `HDPL` tag and a file path), then posts real mouse messages at the centres of those hotspots: no coordinate is copied into the probe, so a layout change moves the proof with it. It writes four PNGs of the running window and fails unless the dialog card is painted, the footer stays untouched, a click on the pane behind the card is swallowed, and Cancel restores the settings pane pixel for pixel. Run it against the installed build after changing the window; the frames it writes to `docs/proofs/pin-dialog` are its output, and that folder is generated locally rather than committed.

## Before you open a pull request

```bash
make check                          # formatting, vet, tests, both builds, the pages
make race                           # the -race run CI repeats on three systems
make analyze                        # staticcheck and govulncheck

`make check` runs everything below. Run them on their own when you want one:

gofmt -l ./cmd ./internal ./*.go    # must print nothing
go vet ./... && go vet -tags native ./...
node --check frontend/mobile/app.js
node --check frontend/receive/receive.js
node --check frontend/phone/phone.js
node --check frontend/drop/dropzip.js
node --check frontend/drop/drop.js
node --check frontend/theme.js
node --test frontend/drop/dropzip.test.js   # the ZIP writer, no dependencies

go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 -tags native ./...
go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...
```

All of them must pass. CI runs the same commands on Windows, macOS and Linux.

## Rules of the code

- Go standard library first. A new dependency needs a reason in the pull request.
- No comments that repeat the code. Names carry the meaning.
- Errors are wrapped with context, never swallowed.
- Every new route needs a test that proves it refuses unauthenticated calls.
- The frontend stays vanilla: no build step, no framework, no bundler.
- User-facing strings live in the page, not in the Go layer.

## Design rules

- If a step can disappear, it disappears.
- One primary action per screen.
- A QR code exists only when there is something to send.
- The phone never installs anything.
- Nothing leaves the local network, ever.

## Good first contributions

- Test the mobile page on a device we have not covered, then add a row to
  `docs/device-matrix.md`.
- Improve an error message so it says what to do next.
- Add a language to the mobile page.
- Report a network setup where the wrong interface is chosen.

## Commit messages

Short imperative subject, then a body explaining why. `feat:`, `fix:`,
`docs:`, `test:`, `ci:` prefixes are used by the changelog.
