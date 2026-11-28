---
name: Pull request
about: Checklist before review
---

## What and why

<!-- One or two sentences. Link the issue. -->

## Checks

- [ ] `gofmt -l ./cmd ./internal ./*.go` prints nothing
- [ ] `go vet ./...`
- [ ] `go test ./... -race`
- [ ] `node --check frontend/mobile/app.js`
- [ ] `node --check frontend/desktop/app.js`
- [ ] `node --check frontend/receive/receive.js`
- [ ] `node --check frontend/phone/phone.js`
- [ ] New route? It has a test proving it refuses unauthenticated calls
- [ ] Phone strings say what to do next, no raw error codes

## Screens

<!-- If UI changed: desktop window and phone page, before/after or it did not render. -->
