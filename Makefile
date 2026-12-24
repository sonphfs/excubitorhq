# SPDX-License-Identifier: Apache-2.0
#
# Build entry points (backlog task EXC-060). The targets need only the Go
# toolchain named in go.mod. golangci-lint and its rules arrive with EXC-064.

GO ?= go
BIN_DIR := bin
BINARY := $(BIN_DIR)/excubitor
PKG := github.com/sonphfs/excubitorhq

# Pinned tools. "go run" checks each one against the Go checksum database, so
# CI and a local run use the same source.
ACTIONLINT := github.com/rhysd/actionlint/cmd/actionlint@v1.7.12
GITLEAKS := github.com/zricethezav/gitleaks/v8@v8.30.1
GOVULNCHECK := golang.org/x/vuln/cmd/govulncheck@v1.11.0
# osv-scanner takes too long to build from source, so its released binary has
# to be installed. The security scan workflow pins the version and checksum.
OSV_SCANNER ?= osv-scanner

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
DATE ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)

LDFLAGS := -s -w \
	-X $(PKG)/internal/version.Version=$(VERSION) \
	-X $(PKG)/internal/version.Commit=$(COMMIT) \
	-X $(PKG)/internal/version.Date=$(DATE)

.PHONY: all lint fmt-check vet test build actionlint govulncheck osv-scan secret-scan release-snapshot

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

actionlint:
	$(GO) run $(ACTIONLINT)

# Known vulnerabilities in code that the binary can reach.
govulncheck:
	$(GO) run $(GOVULNCHECK) ./...

# Known vulnerabilities in every dependency, reachable or not.
osv-scan:
	$(OSV_SCANNER) scan source --recursive .

# Secrets in the whole git history. A finding is printed without its value.
secret-scan:
	$(GO) run $(GITLEAKS) git --redact --no-banner .

# Build every release file into dist/ without a tag, a signature or an
# upload. Needs goreleaser and syft on the PATH.
release-snapshot:
	goreleaser release --snapshot --clean --skip=sign
