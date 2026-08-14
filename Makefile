BINARY := skillwire
VERSION ?= dev
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
BUILD_DATE ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w \
	-X github.com/ygmrs/skillwire/internal/buildinfo.Version=$(VERSION) \
	-X github.com/ygmrs/skillwire/internal/buildinfo.Commit=$(COMMIT) \
	-X github.com/ygmrs/skillwire/internal/buildinfo.BuildDate=$(BUILD_DATE)

.PHONY: all build test test-race vet fmt fmt-check check cross-build clean

all: check build

build:
	mkdir -p bin
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/$(BINARY) ./cmd/skillwire

test:
	CGO_ENABLED=0 go test ./...

test-race:
	go test -race ./...

vet:
	CGO_ENABLED=0 go vet ./...

fmt:
	gofmt -w ./cmd ./internal ./schemas

fmt-check:
	@files="$$(gofmt -l ./cmd ./internal ./schemas)"; \
	if [ -n "$$files" ]; then echo "Files need gofmt:"; echo "$$files"; exit 1; fi

check: fmt-check vet test

cross-build:
	mkdir -p dist
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o dist/$(BINARY)-linux-amd64 ./cmd/skillwire
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o dist/$(BINARY)-linux-arm64 ./cmd/skillwire
	CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -trimpath -o dist/$(BINARY)-darwin-amd64 ./cmd/skillwire
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -o dist/$(BINARY)-darwin-arm64 ./cmd/skillwire
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -o dist/$(BINARY)-windows-amd64.exe ./cmd/skillwire
	CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build -trimpath -o dist/$(BINARY)-windows-arm64.exe ./cmd/skillwire

clean:
	rm -rf bin dist coverage.txt
