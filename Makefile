# The commands CI runs, available locally with one word. Nothing here needs
# Node, Python or Docker: `check` only wants Go, and the frontend step skips
# itself when node is missing.
.PHONY: check test race vet fmt build native native-all frontend proofs fuzz cover clean

check: fmt vet test build native frontend

fmt:
	@unformatted="$$(gofmt -l ./cmd ./internal ./packaging ./tools ./*.go)"; \
	if [ -n "$$unformatted" ]; then echo "not formatted:"; echo "$$unformatted"; exit 1; fi
	@echo "gofmt: clean"

vet:
	go vet ./...
	go vet -tags native ./...

test:
	go test ./... -count=1

race:
	go test ./... -race -count=1

build:
	go build ./...

native:
	go build -tags native ./...

native-all:
	@set -e; for target in windows/amd64 windows/arm64 darwin/amd64 darwin/arm64 linux/amd64 linux/arm64; do \
		echo "building $$target"; \
		CGO_ENABLED=0 GOOS="$${target%/*}" GOARCH="$${target#*/}" go build -tags native -trimpath ./cmd/handdrop; \
	done

cover:
	@go test ./internal/pinauth ./internal/session -count=1 -cover

proofs:
	@echo "rendering docs/proofs/redesign from the window (Windows only)"
	go test ./internal/appui -tags proofs -run TestLookProofs -count=1

fuzz:
	go test ./internal/storage -run '^$' -fuzz=FuzzSafeBase -fuzztime=30s
	go test ./internal/storage -run '^$' -fuzz=FuzzSniff -fuzztime=30s
	go test ./internal/update -run '^$' -fuzz=FuzzChecksumFor -fuzztime=30s

frontend:
	@command -v node >/dev/null 2>&1 || { echo "node not installed: skipping the script syntax check"; exit 0; }
	node --check frontend/mobile/app.js
	node --check frontend/receive/receive.js
	node --check frontend/phone/phone.js
	node --check frontend/drop/drop.js
	node --check frontend/theme.js
	@echo "frontend: clean"

clean:
	rm -rf dist bin
