# Contributing

Thanks for looking. This project is small on purpose; the bar is quality over
quantity.

## Setup

You need Go 1.26 or newer. Nothing else.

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
`C:\Program Files (x86)\Inno Setup 6`). The build uses `-tags native`, so the
installed app keeps its tray icon and both global hotkeys.

## When a phone cannot connect

```bash
handdrop doctor
```

It prints the config path, the save folder and whether it is writable, the port
and whether something else owns it, the LAN address HandDrop would put in the
QR, and the log path. It starts nothing and changes nothing.

## Before you open a pull request

```bash
make check                          # everything below, plus the builds
make race                           # the -race run CI repeats on three systems

gofmt -l ./cmd ./internal ./*.go    # must print nothing
go vet ./... && go vet -tags native ./...
node --check frontend/mobile/app.js
node --check frontend/desktop/app.js
node --check frontend/receive/receive.js
node --check frontend/phone/phone.js
node --check frontend/drop/drop.js
node --check frontend/theme.js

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
