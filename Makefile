.PHONY: build install test lint check

# Release builds: reproducible, no cgo, version stamped.
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

build:
	CGO_ENABLED=0 go build -trimpath -ldflags="$(LDFLAGS)" -o bin/compress ./cmd/compress

# Installs into $(go env GOBIN) or $(go env GOPATH)/bin.
install:
	CGO_ENABLED=0 go install -trimpath -ldflags="$(LDFLAGS)" ./cmd/compress

test:
	go test ./... -race -count=1

lint:
	test -z "$$(gofmt -l .)"
	go vet ./...
	golangci-lint run ./...

check: lint test
	gosec -quiet ./...
	govulncheck ./...
