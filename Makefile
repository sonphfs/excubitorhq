# SPDX-License-Identifier: Apache-2.0
#
# Build entry points (backlog task EXC-060). "make build" and
# "make test" need only the Go toolchain named in go.mod.

GO ?= go
BIN_DIR := bin
BINARY := $(BIN_DIR)/excubitor
PKG := github.com/sonphfs/excubitorhq

# Pinned tools. "go run" checks each one against the Go checksum database, so
# CI and a local run use the same source.
ACTIONLINT := github.com/rhysd/actionlint/cmd/actionlint@v1.7.12
GITLEAKS := github.com/zricethezav/gitleaks/v8@v8.30.1
# Its output changes between releases: change the version in a pull request of
# its own (ADR-0014).
OAPI_CODEGEN := github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.9.0
GOVULNCHECK := golang.org/x/vuln/cmd/govulncheck@v1.11.0
# osv-scanner takes too long to build from source, so its released binary has
# to be installed. The security scan workflow pins the version and checksum.
OSV_SCANNER ?= osv-scanner
GRYPE ?= grype
# The same holds for golangci-lint, whose authors advise against building it
# this way. The CI workflow pins the version and checksum.
GOLANGCI_LINT ?= golangci-lint
# sqlc compiles the parser of PostgreSQL, which takes minutes.
SQLC ?= sqlc

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
DATE ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)

LDFLAGS := -s -w \
	-X $(PKG)/internal/version.Version=$(VERSION) \
	-X $(PKG)/internal/version.Commit=$(COMMIT) \
	-X $(PKG)/internal/version.Date=$(DATE)

.PHONY: all generate generate-check lint lint-test check deps-check third-party-licenses dev-up dev-sample dev-logs dev-test dev-down dev-reset test build image image-check image-scan compose-test systemd-test actionlint govulncheck osv-scan secret-scan release-snapshot

all: lint test build

# Formatting, go vet, bug patterns and the import rules of ADR-0015.
lint:
	$(GOLANGCI_LINT) run ./...

# Write the generated code again: queries, API server stub and API client.
# Needs sqlc.
generate:
	$(SQLC) generate
	$(GO) run $(OAPI_CODEGEN) -config api/server.gen.yaml -o internal/httpapi/gen/server.go api/openapi.yaml
	$(GO) run $(OAPI_CODEGEN) -config api/client.gen.yaml -o internal/apiclient/client.go api/openapi.yaml

# Fail if the generated code does not match its sources.
generate-check:
	$(SQLC) diff
	$(GO) run $(OAPI_CODEGEN) -config api/server.gen.yaml api/openapi.yaml | diff internal/httpapi/gen/server.go -
	$(GO) run $(OAPI_CODEGEN) -config api/client.gen.yaml api/openapi.yaml | diff internal/apiclient/client.go -

# Prove on wrong samples that the lint rules still catch their case.
lint-test:
	python3 tools/lint/selftest.py $(GOLANGCI_LINT)

# Rules for files that no compiler looks at.
check:
	python3 tools/check/spdx_test.py
	python3 tools/check/spdx.py
	python3 tools/check/links_test.py
	python3 tools/check/links.py
	python3 tools/check/sqlclock_test.py
	python3 tools/check/sqlclock.py
	python3 tools/check/orgquery_test.py
	python3 tools/check/orgquery.py
	python3 tools/check/decisions_test.py
	python3 tools/check/decisions.py
	python3 tools/check/ddl_test.py
	python3 tools/check/ddl.py
	python3 tools/check/trace_test.py
	python3 tools/check/trace.py --quiet
	python3 tools/check/quarantine_test.py
	python3 tools/check/quarantine.py
	python3 tools/check/coverage_test.py
	python3 tools/fuzz/fuzz_test.py
	python3 tools/criticality/report_test.py
	python3 tools/release/gates_test.py
	python3 tools/release/trains_test.py
	python3 tools/release/trains.py --check

# The dependencies match go.sum and have an allowed license
# (docs/dependencies.md).
deps-check:
	$(GO) mod download
	$(GO) mod verify
	python3 tools/check/licenses_test.py
	python3 tools/check/licenses.py

# The license texts that go into every release archive.
third-party-licenses:
	python3 tools/check/licenses.py --write THIRD_PARTY_LICENSES

test:
	$(GO) test -race -shuffle=on -coverprofile=coverage.out ./...
	$(GO) tool cover -func=coverage.out

# The state machine of an escalation: its scenarios and properties. It has to
# stay fast enough to run after every change (EXC-384). Needs
# EXCUBITOR_TEST_DATABASE_URL.
.PHONY: test-escalation
test-escalation:
	$(GO) test -count=1 -timeout 5s ./internal/escalation
	$(GO) test -count=1 -timeout 5s -run '^TestEscalation' ./internal/store

# Fuzz one target, as the nightly job does (docs/testing.md).
.PHONY: fuzz
FUZZ ?= FuzzGeneric
FUZZTIME ?= 1m
fuzz:
	python3 tools/fuzz/fuzz.py run $(FUZZ) $(FUZZTIME) fuzz-report.md

# Compares the schedule calculator with the minute-by-minute oracle on 1,000
# random schedules over 90 days (EXC-382). They begin with SCHEDULE_SEED.
.PHONY: schedule-oracle
SCHEDULE_SEED ?= 1
schedule-oracle:
	EXCUBITOR_SCHEDULE_ORACLE=1 EXCUBITOR_SCHEDULE_SEED=$(SCHEDULE_SEED) $(GO) test -count=1 -timeout 14m -v -run '^TestShiftsAgreeWithTheReferenceFor90Days$$' ./internal/schedule

# Quality gate 3 (docs/testing.md): the core packages have at least 90% of
# their statements covered, and no less than another commit. Reads the profile
# that "make test" wrote.
.PHONY: coverage
BASE ?= origin/main
coverage:
	python3 tools/check/coverage.py coverage.out $(BASE)

# The development environment (docs/development.md). Needs Docker.
dev-up dev-sample dev-logs dev-test dev-down dev-reset:
	@./dev/dev.sh $(@:dev-%=%)

build:
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags '$(LDFLAGS)' -o $(BINARY) ./cmd/excubitor

# The image for users, for the machine this runs on. Needs Go and Docker. The
# release builds the same Dockerfile for every platform.
IMAGE ?= excubitor:local
IMAGE_ARCH ?= $(shell $(GO) env GOARCH)
IMAGE_CONTEXT := $(BIN_DIR)/image

image: third-party-licenses
	CGO_ENABLED=0 GOOS=linux GOARCH=$(IMAGE_ARCH) $(GO) build -trimpath -ldflags '$(LDFLAGS)' \
		-o $(IMAGE_CONTEXT)/linux/$(IMAGE_ARCH)/excubitor ./cmd/excubitor
	cp LICENSE NOTICE THIRD_PARTY_LICENSES $(IMAGE_CONTEXT)
	docker build --platform linux/$(IMAGE_ARCH) --tag $(IMAGE) --file Dockerfile $(IMAGE_CONTEXT)

image-check:
	./tools/image/check.sh $(IMAGE)

# Known vulnerabilities of high severity or above in that image, with or
# without a fix. Needs grype.
image-scan:
	$(GRYPE) --fail-on high docker:$(IMAGE)

# Install that image with "init" and Docker Compose, and send an alert.
compose-test:
	docker build --file cmd/fake-telegram/Dockerfile --tag excubitor-fake-telegram:local .
	./tools/compose/test.sh $(IMAGE) excubitor-fake-telegram:local

# Install the binary with systemd, and send an alert. This changes the machine:
# for CI or a virtual machine only. Needs root and a PostgreSQL that runs.
systemd-test: build
	CGO_ENABLED=0 $(GO) build -trimpath -o $(BIN_DIR)/fake-telegram ./cmd/fake-telegram
	sudo ./tools/systemd/test.sh $(BINARY) $(BIN_DIR)/fake-telegram

# Prove that the server reaches for no address that nobody has configured
# (docs/testing.md). Needs Linux, root, strace and a PostgreSQL that runs.
.PHONY: network-test
NETWORK_TEST_SECONDS ?= 60
network-test: build
	CGO_ENABLED=0 $(GO) build -trimpath -o $(BIN_DIR)/fake-telegram ./cmd/fake-telegram
	sudo ./tools/network/test.sh $(BINARY) $(BIN_DIR)/fake-telegram $(NETWORK_TEST_SECONDS)

# A real Alertmanager pages a person through an installation of its own
# (docs/testing.md). Needs Go and Docker, and takes about three minutes.
.PHONY: smoke
smoke: image
	docker build --file cmd/fake-telegram/Dockerfile --tag excubitor-fake-telegram:local .
	GO="$(GO)" IMAGE="$(IMAGE)" ./test/smoke/smoke.sh run

# Two servers on one database page 1,000 people once (docs/testing.md). Needs
# Go and Docker.
.PHONY: replicas
replicas: image
	docker build --file cmd/fake-telegram/Dockerfile --tag excubitor-fake-telegram:local .
	SUITE=replicas GO="$(GO)" IMAGE="$(IMAGE)" ./test/smoke/smoke.sh run

# The database and Telegram fail under load in six ways (docs/testing.md).
# Needs Go and Docker, and takes about seven minutes.
.PHONY: faults
faults: image
	docker build --file cmd/fake-telegram/Dockerfile --tag excubitor-fake-telegram:local .
	SUITE=faults GO="$(GO)" IMAGE="$(IMAGE)" ./test/smoke/smoke.sh run

# The reference deployment of docs/ha.md loses its primary under load. Needs Go
# and Docker, 2 GB of memory and about five minutes.
.PHONY: ha
ha: image
	docker build --file cmd/fake-telegram/Dockerfile --tag excubitor-fake-telegram:local .
	SUITE=ha GO="$(GO)" IMAGE="$(IMAGE)" ./test/smoke/smoke.sh run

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
