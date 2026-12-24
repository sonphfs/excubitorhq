# SPDX-License-Identifier: Apache-2.0
#
# Build entry points (backlog task EXC-060). The targets need only the Go
# toolchain named in go.mod. golangci-lint and its rules arrive with EXC-064.

GO ?= go
BIN_DIR := bin
BINARY := $(BIN_DIR)/excubitor
PKG := github.com/sonphfs/excubitorhq

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
DATE ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)

LDFLAGS := -s -w \
	-X $(PKG)/internal/version.Version=$(VERSION) \
	-X $(PKG)/internal/version.Commit=$(COMMIT) \
	-X $(PKG)/internal/version.Date=$(DATE)

.PHONY: all lint fmt-check vet test build

all: lint test build

lint: fmt-check vet

# gofmt prints the files that need formatting; any output fails the target.
fmt-check:
	@unformatted="$$(gofmt -l .)"; \
	if [ -n "$$unformatted" ]; then \
		echo "These files need gofmt:"; echo "$$unformatted"; exit 1; \
	fi

vet:
	$(GO) vet ./...

test:
	$(GO) test -race -shuffle=on -coverprofile=coverage.out ./...
	$(GO) tool cover -func=coverage.out

build:
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags '$(LDFLAGS)' -o $(BINARY) ./cmd/excubitor
