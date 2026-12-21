.PHONY: all web build dev test test-web clean run

PNPM ?= corepack pnpm
BINARY ?= inspect
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

all: build

web:
	cd web && $(PNPM) install --frozen-lockfile
	cd web && $(PNPM) run build

build: web
	go build -trimpath -ldflags "$(LDFLAGS)" -o $(BINARY) .

dev:
	cd web && $(PNPM) run dev

test:
	go test -race ./internal/...
	go vet ./internal/...

test-web:
	cd web && $(PNPM) run typecheck
	cd web && $(PNPM) run check:i18n
	cd web && $(PNPM) run check:contrast
	cd web && $(PNPM) run test:i18n
	cd web && $(PNPM) run check:diagnostics-i18n

run: build
	./$(BINARY)

clean:
	rm -rf web/node_modules web/.public web/dist .public dist $(BINARY)
