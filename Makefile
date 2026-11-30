GO ?= $(shell command -v go || echo $(HOME)/.local/go/bin/go)

.PHONY: test build install

test:
	$(GO) test ./...

build:
	$(GO) build -o bin/dbee ./cmd/dbee

install: build
	mkdir -p $(HOME)/.local/bin
	cp bin/dbee $(HOME)/.local/bin/dbee
