# SPDX-License-Identifier: Apache-2.0

SHELL := /usr/bin/env bash
.DEFAULT_GOAL := help

PHONY_TARGETS := help build ui-check vet test-fast test validate check all dist serve restart status clean clean-all
DIST_TARGETS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64
LDFLAGS := -s -w

GO ?= $(shell command -v go 2>/dev/null || echo go)
NODE ?= $(shell command -v node 2>/dev/null || echo node)
AGY ?= $(shell command -v agy 2>/dev/null || echo agy)

.PHONY: $(PHONY_TARGETS)

help:
	@printf "Usage: make [target]\n\n"
	@printf "Targets:\n"
	@printf "  %-14s %s\n" \
		"help" "Show available targets and usage" \
		"build" "Build bin/tracer-core atomically via temp file rename" \
		"ui-check" "Check JavaScript syntax in ui/app.js" \
		"vet" "Run go vet across all packages" \
		"test-fast" "Run ui-check, vet, and cached unit tests" \
		"test" "Run full test suite with -race and -count=1" \
		"validate" "Validate plugin manifest with agy CLI (if installed)" \
		"check" "Run ui-check, vet, test, build, and validate in sequence" \
		"all" "Alias for check" \
		"dist" "Cross-compile local release binaries and dist/SHA256SUMS" \
		"serve" "Build bin/tracer-core and run localhost HTTP/SSE server (127.0.0.1)" \
		"restart" "Build bin/tracer-core, restart standalone server, and signal IDE Sidecar" \
		"status" "Build bin/tracer-core and print current local session HUD status" \
		"clean" "Remove dist/ and staging temp files" \
		"clean-all" "Remove compiled binaries (keeps tracked bin/tracer launcher)"

build:
	@set -euo pipefail; \
	mkdir -p bin; \
	chmod 0755 bin/tracer; \
	stage="bin/tracer-core.tmp.$$$$"; \
	trap 'rm -f "$$stage"' EXIT; \
	CGO_ENABLED=0 "$(GO)" build -trimpath -ldflags="$(LDFLAGS)" -o "$$stage" ./cmd/tracer; \
	chmod 0755 "$$stage"; \
	mv -f "$$stage" bin/tracer-core

ui-check:
	@if command -v "$(NODE)" >/dev/null 2>&1; then \
		"$(NODE)" --check ui/app.js; \
	else \
		echo "Skipping ui-check (node not installed)"; \
	fi

vet:
	"$(GO)" vet ./...

test-fast: ui-check vet
	"$(GO)" test ./...

test:
	"$(GO)" test -race -count=1 ./...

validate:
	@set -euo pipefail; \
	if command -v "$(AGY)" >/dev/null 2>&1 && "$(AGY)" --version >/dev/null 2>&1; then \
		"$(AGY)" plugin validate . --strict; \
	else \
		echo "Skipping agy plugin validate (agy CLI not installed)"; \
	fi

check:
	@$(MAKE) --no-print-directory ui-check
	@$(MAKE) --no-print-directory vet
	@$(MAKE) --no-print-directory test
	@$(MAKE) --no-print-directory build
	@$(MAKE) --no-print-directory validate

all: check

dist:
	@set -euo pipefail; \
	rm -rf dist; \
	mkdir -p dist; \
	for target in $(DIST_TARGETS); do \
		os="$${target%/*}"; \
		arch="$$(basename "$$target")"; \
		CGO_ENABLED=0 GOOS="$$os" GOARCH="$$arch" "$(GO)" build -trimpath -ldflags="$(LDFLAGS)" -o "dist/tracer-$${os}-$${arch}" ./cmd/tracer; \
	done; \
	cd dist && if command -v sha256sum >/dev/null 2>&1; then \
		sha256sum tracer-* > SHA256SUMS; \
	else \
		shasum -a 256 tracer-* > SHA256SUMS; \
	fi

serve: build
	./bin/tracer serve

restart: build
	./bin/tracer restart

status: build
	./bin/tracer status

clean:
	rm -rf dist bin/tracer-core.tmp.* bin/tracer.tmp.*

clean-all: clean
	rm -f bin/tracer-core
