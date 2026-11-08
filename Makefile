VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE    ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
PKG     := github.com/mortendnk/touchhub/server/internal/version
LDFLAGS := -s -w -X $(PKG).Version=$(VERSION) -X $(PKG).Commit=$(COMMIT) -X $(PKG).Date=$(DATE)

.PHONY: all build web web-dev test race lint vet fmt fakebox bundle clean

all: lint test build

# The web UI is embedded into touchhubd, so build it first.
build: web
	cd server && CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o ../bin/ ./cmd/...

web:
	cd server/web && npm ci --no-audit --no-fund && npm run build

# Vite dev server with hot reload, proxying /api to a touchhubd on :8000.
web-dev:
	cd server/web && npm run dev

test:
	cd server && go test -count=1 ./...

race:
	cd server && go test -race -count=1 ./...

vet:
	cd server && go vet ./...

lint:
	cd server && golangci-lint run ./...

fmt:
	cd server && gofmt -w . && golangci-lint fmt ./...

# Run a simulated ST20 on the standard ports of 127.0.0.1.
fakebox:
	cd server && go run ./cmd/touchhub-fakebox --model ST20

# Release bundle for deploy/proxmox/create-lxc.sh (TOUCHHUB_BUNDLE=...).
bundle: web
	rm -rf dist/bundle && mkdir -p dist/bundle
	cd server && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o ../dist/bundle/ ./cmd/touchhubd ./cmd/touchhub-cli
	tar -C dist/bundle --mode=0755 --owner=0 --group=0 -czf dist/touchhub-linux-amd64.tar.gz touchhubd touchhub-cli
	cd dist && sha256sum touchhub-linux-amd64.tar.gz > touchhub-linux-amd64.tar.gz.sha256
	cp deploy/proxmox/create-lxc.sh dist/

clean:
	rm -rf bin dist server/web/dist/assets server/web/dist/index.html
