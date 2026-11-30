unexport GOROOT

GO ?= $(shell command -v go || echo $(HOME)/.local/go/bin/go)

.PHONY: test test-short build install testdb

test:
	$(GO) test ./...

test-short:
	$(GO) test -short ./...

build:
	$(GO) build -o bin/dbee ./cmd/dbee

install: build
	mkdir -p $(HOME)/.local/bin
	cp bin/dbee $(HOME)/.local/bin/dbee

testdb:
	$(GO) run ./cmd/dbee-testdb
