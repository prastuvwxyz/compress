.PHONY: build install test lint check fuzz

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

FUZZTIME ?= 30s
FUZZ_TARGETS := \
	./internal/image/adapter/imagecodec:FuzzDecode \
	./internal/image/adapter/imagecodec:FuzzJPEGOrientation \
	./internal/image/adapter/imagecodec:FuzzCheckWebPFrames \
	./internal/image/domain:FuzzFitWithin \
	./internal/image/domain:FuzzNextLongEdge \
	./internal/kernel:FuzzCapFor \
	./internal/kernel:FuzzOutputPath

fuzz:
	@set -e; for t in $(FUZZ_TARGETS); do \
		pkg=$${t%%:*}; name=$${t##*:}; echo "== $$name"; \
		go test $$pkg -run '^$$' -fuzz "^$$name\$$" -fuzztime $(FUZZTIME); \
	done
