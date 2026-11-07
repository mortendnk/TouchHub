VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE    ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
PKG     := github.com/mdegn/touchhub/server/internal/version
LDFLAGS := -s -w -X $(PKG).Version=$(VERSION) -X $(PKG).Commit=$(COMMIT) -X $(PKG).Date=$(DATE)

.PHONY: all build test race lint vet fmt fakebox clean

all: lint test build

build:
	cd server && CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o ../bin/ ./cmd/...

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

clean:
	rm -rf bin
