# =============================================================================
# Media Viewer — Makefile
# =============================================================================
# Use bash with pipefail so that pipelines like `go test ... | tee test.log`
# fail with the exit status of go test, not tee.
SHELL := /bin/bash
.SHELLFLAGS := -o pipefail -c

VERSION ?= dev
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")
BUILD_TIME ?= $(shell date -u '+%Y-%m-%d_%H:%M:%S')
LDFLAGS := -X 'media-viewer/internal/startup.Version=$(VERSION)' \
           -X 'media-viewer/internal/startup.Commit=$(COMMIT)' \
           -X 'media-viewer/internal/startup.BuildTime=$(BUILD_TIME)'

DIST_DIR := dist
PLATFORMS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64
# SvelteKit frontend directory
FRONTEND_DIR := frontend

# Build configuration
BUILD_TAGS := fts5
GO_BUILD := go build -tags '$(BUILD_TAGS)'
GO_RUN := go run -tags '$(BUILD_TAGS)'
GO_TEST := go test -tags '$(BUILD_TAGS)'

# Test configuration
PKG ?= ./...
TESTARGS ?=
TESTTIMEOUT ?= 10m
BENCH ?= .

# PR check configuration
PR_BASE ?= main
FORCE ?= 0

# =============================================================================
# .PHONY declarations (all targets, grouped by section)
# =============================================================================

.PHONY: all \
        build build-all resetpw release-build \
        prepare-release tag-release changelog-bots changelog-bots-test \
        run dev dev-info dev-proxy dev-frontend dev-full \
        test test-short test-package test-failures \
        test-coverage test-coverage-report test-coverage-merge \
        test-race test-bench test-bench-package test-bench-performance test-bench-large test-performance \
        test-unit test-integration test-all \
        test-clean \
		pr-check pr-check-fix pr-check-all \
		pr-check-backend pr-check-backend-fix pr-check-frontend \
        frontend-install frontend-sveltekit-sync \
        frontend-lint frontend-lint-js frontend-lint-css \
        frontend-lint-fix frontend-lint-css-fix \
        frontend-format frontend-format-check frontend-check \
        frontend-dev \
        frontend-test frontend-test-unit frontend-test-integration \
        frontend-test-integration-auto frontend-test-e2e-auto \
			frontend-test-e2e frontend-test-e2e-smoke frontend-test-e2e-smoke-auto frontend-test-e2e-runtime-smoke frontend-test-e2e-runtime-smoke-auto \
			frontend-test-e2e-visual frontend-test-e2e-visual-auto frontend-test-e2e-visual-baselines frontend-test-e2e-visual-baselines-auto \
			frontend-test-e2e-performance frontend-test-e2e-performance-auto \
			frontend-test-e2e-performance-smoke frontend-test-e2e-performance-smoke-auto frontend-test-e2e-performance-soak \
		frontend-test-e2e-docs-screenshots frontend-test-e2e-docs-screenshots-auto \
        frontend-test-coverage frontend-test-unit-coverage \
        frontend-test-unit-watch frontend-test-unit-ui \
        frontend-test-file \
		frontend-test-e2e-module frontend-test-e2e-category frontend-test-e2e-file frontend-test-e2e-file-auto \
        frontend-test-e2e-headed frontend-test-e2e-ui frontend-test-e2e-debug \
		frontend-test-e2e-coverage frontend-test-e2e-report \
        svelte-install svelte-dev svelte-build svelte-preview \
        svelte-lint svelte-lint-fix svelte-check svelte-format svelte-format-check \
        svelte-test svelte-test-unit svelte-test-unit-watch svelte-test-e2e svelte-test-e2e-auto \
		fmt gofmt lint lint-fix lint-all lint-fix-all format-all check-all \
        clean clean-all \
		docker-build docker-build-dev docker-run \
        icons docs-serve docs-build docs-deploy \
        generate-sample-media download-sample-media test-sample-media \
        setup help

# Default target
all: build

# =============================================================================
# Go Build Targets
# =============================================================================

build: _check-go-version
	@echo "Building with FTS5 support..."
	$(GO_BUILD) -ldflags "$(LDFLAGS)" -o media-viewer ./cmd/media-viewer

build-all: build resetpw

resetpw:
	@echo "Building password reset tool..."
	$(GO_BUILD) -ldflags "$(LDFLAGS)" -o resetpw ./cmd/resetpw

release-build:
	@echo "Building release binaries..."
	$(GO_BUILD) -ldflags "$(LDFLAGS) -s -w" -o media-viewer ./cmd/media-viewer
	$(GO_BUILD) -ldflags "$(LDFLAGS) -s -w" -o resetpw ./cmd/resetpw

# =============================================================================
# Release Targets
# =============================================================================

# Strip a leading 'v' so VERSION=v0.15.0 and VERSION=0.15.0 both work.
VERSION_NUM = $(patsubst v%,%,$(VERSION))
VERSION_TAG = v$(VERSION_NUM)

# Internal guard — validates that the local Go toolchain matches go.mod.
# Catches the common devcontainer/CI drift (e.g. local=1.26.0, CI=1.26.1)
# before it causes lint or test failures.
.PHONY: _check-go-version
_check-go-version:
	@REQUIRED=$$(grep -E '^go [0-9]' go.mod | awk '{print $$2}'); \
	CURRENT=$$(go version 2>/dev/null | grep -oE 'go[0-9]+\.[0-9]+(\.[0-9]+)?' | sed 's/^go//'); \
	if [ "$$CURRENT" != "$$REQUIRED" ]; then \
		echo ""; \
		echo "ERROR: Go version mismatch — builds and linting will diverge from CI"; \
		echo "  go.mod requires : $$REQUIRED"; \
		echo "  Local version   : $${CURRENT:-not found}"; \
		echo ""; \
		echo "  To fix (devcontainer users):"; \
		echo "    Cmd/Ctrl+Shift+P → 'Dev Containers: Rebuild Container'"; \
		echo ""; \
		echo "  To fix (local install):"; \
		echo "    Download Go $$REQUIRED from https://go.dev/dl/"; \
		echo ""; \
		exit 1; \
	fi

# Internal guard — validates that VERSION is provided and well-formed.
.PHONY: _check-version
_check-version:
	@[ -n "$(VERSION)" ] || { \
		echo "Error: VERSION is required. Example: make $(MAKECMDGOALS) VERSION=v0.15.0"; \
		exit 1; \
	}
	@echo "$(VERSION)" | grep -Eq '^v?[0-9]+\.[0-9]+\.[0-9]+(-[a-zA-Z0-9][a-zA-Z0-9.]*)?$$' || { \
		echo "Error: VERSION must be in vX.Y.Z or vX.Y.Z-pre format (e.g., v0.15.0, v0.15.0-rc1)"; \
		exit 1; \
	}

# Dependabot/Renovate PRs no longer edit CHANGELOG.md (every one of them inserted at the
# same line, so merging one conflicted all the rest). prepare-release calls this instead.
changelog-bots: ## Add CHANGELOG.md entries for bot PRs merged since the last release tag (usage: make changelog-bots VERSION=vX.Y.Z)
	@bash scripts/changelog-bots.sh "$(VERSION_NUM)"

changelog-bots-test: ## Offline tests for changelog-bots (throwaway git repos, no network)
	@bash scripts/changelog-bots.test.sh

# prepare-release VERSION=vX.Y.Z
#   Creates a release/vX.Y.Z branch from a clean main, bumps frontend/package.json,
#   adds changelog entries for merged bot PRs, stamps the changelog date, commits, and pushes. Run this before opening the
#   release PR.
prepare-release: _check-version
	@echo "─── Checking working tree is clean ───────────────────────────────────"
	@git diff --quiet && git diff --cached --quiet || { \
		echo "Error: Working tree has uncommitted changes. Commit or stash them first."; \
		exit 1; \
	}
	@echo "─── Ensuring we are on main ──────────────────────────────────────────"
	@[ "$$(git rev-parse --abbrev-ref HEAD)" = "main" ] || { \
		echo "Error: prepare-release must be run from the main branch."; \
		exit 1; \
	}
	@git pull --ff-only origin main
	@echo "─── Creating branch release/$(VERSION_TAG) ───────────────────────────"
	@git checkout -b release/$(VERSION_TAG)
	@echo "─── Bumping frontend/package.json to $(VERSION_NUM) ─────────────────"
	@cd $(FRONTEND_DIR) && npm version $(VERSION_NUM) --no-git-tag-version --allow-same-version
	@echo "─── Adding bot PR entries to CHANGELOG.md ────────────────────────────"
	@# Dependabot/Renovate PRs no longer edit CHANGELOG.md; their entries are written
	@# here, once, from the merges since the last release tag. This also opens the
	@# "Unreleased" section if there is none, so the stamping below has one.
	@bash ./scripts/changelog-bots.sh "$(VERSION_NUM)"
	@echo "─── Stamping CHANGELOG.md ────────────────────────────────────────────"
	@ESCAPED=$$(printf '%s' '$(VERSION_NUM)' | sed 's/\./\\./g'); \
	 TODAY=$$(date -u '+%m-%d-%Y'); \
	 sed -i "s/^\(## \[$$ESCAPED\] - \)Unreleased$$/\1$$TODAY/" CHANGELOG.md
	@echo "─── Committing ───────────────────────────────────────────────────────"
	@git add frontend/package.json frontend/package-lock.json CHANGELOG.md
	@git commit -m "chore(release): prepare $(VERSION_TAG)"
	@echo "─── Pushing branch ───────────────────────────────────────────────────"
	@git push -u origin release/$(VERSION_TAG)
	@echo ""
	@echo "Release branch ready. Next steps:"
	@echo "  1. Open a PR: release/$(VERSION_TAG) -> main"
	@echo "  2. Merge the PR"
	@echo "  3. git checkout main && git pull origin main"
	@echo "  4. make tag-release VERSION=$(VERSION)"

# tag-release VERSION=vX.Y.Z
#   Creates an annotated tag on main and pushes it, triggering the release
#   workflow. Must be run from main after the release PR has been merged.
tag-release: _check-version
	@echo "─── Ensuring we are on main ──────────────────────────────────────────"
	@[ "$$(git rev-parse --abbrev-ref HEAD)" = "main" ] || { \
		echo "Error: tag-release must be run from the main branch."; \
		exit 1; \
	}
	@git pull --ff-only origin main
	@echo "─── Verifying CHANGELOG has a dated entry for [$(VERSION_NUM)] ───────"
	@grep -Eq "^## \[$(VERSION_NUM)\] - [0-9]" CHANGELOG.md || { \
		echo "Error: CHANGELOG.md has no dated entry for [$(VERSION_NUM)]."; \
		echo "       Did you merge the release branch and pull?"; \
		exit 1; \
	}
	@echo "─── Creating annotated tag $(VERSION_TAG) ────────────────────────────"
	@git tag -a $(VERSION_TAG) -m "Release $(VERSION_TAG)"
	@echo "─── Pushing tag ──────────────────────────────────────────────────────"
	@git push origin $(VERSION_TAG)
	@echo ""
	@echo "Tag $(VERSION_TAG) pushed — the release workflow has started."

# =============================================================================
# Development Targets
# =============================================================================

run: _check-go-version
	@echo "Running with FTS5 support..."
	$(GO_RUN) ./cmd/media-viewer

dev: _check-go-version
	@echo "Starting Go development server with hot reload..."
	LOG_LEVEL=debug WEBAUTHN_RP_ID=localhost \
	WEBAUTHN_RP_DISPLAY_NAME="Media Viewer Dev" \
	WEBAUTHN_RP_ORIGINS=http://localhost:8080 \
	INDEX_INTERVAL=2m \
	THUMBNAIL_INTERVAL=4m \
	SESSION_DURATION=1h \
	air

dev-info: _check-go-version
	@echo "Starting Go development server with info level logging..."
	LOG_LEVEL=info WEBAUTHN_RP_ID=localhost \
	WEBAUTHN_RP_DISPLAY_NAME="Media Viewer Dev" \
	WEBAUTHN_RP_ORIGINS=http://localhost:8080 \
	INDEX_INTERVAL=30m \
	THUMBNAIL_INTERVAL=6h \
	SESSION_DURATION=1h \
	air

# Start frontend dev server proxying to the Go backend (requires 'make dev' running)
dev-proxy:
	@echo "Starting frontend development server proxying to Go backend..."
	@cd $(FRONTEND_DIR) && npm run dev

# Backward-compatible alias for dev-proxy
dev-frontend: dev-proxy

dev-full:
	@echo "Starting full development environment (Go + Frontend)..."
	@echo "Press Ctrl+C to stop both servers"
	@trap 'kill 0' INT; \
		LOG_LEVEL=debug air & \
		sleep 2 && cd $(FRONTEND_DIR) && npm run dev & \
		wait

# =============================================================================
# Go Test Targets
# =============================================================================

# Run all Go tests
test: _check-go-version
	@echo "Running tests..."
	$(GO_TEST) -v ./... 2>&1 | tee test.log

# Run Go tests in short mode (skip long-running tests)
test-short:
	@echo "Running tests (short mode)..."
	$(GO_TEST) -short -v ./... 2>&1 | tee short.log

# Run tests for specific packages.
# Automatically resolves short package names (e.g., "indexer" -> "./internal/indexer").
# Examples:
#   make test-package database
#   make test-package database handlers
#   make test-package indexer TESTARGS="-run=TestNew"
#   make test-package ./internal/indexer
#   make test-package PKG=indexer
test-package:
	@goals="$(filter-out test-package,$(MAKECMDGOALS))"; \
	pkgs="$${goals:-$(PKG)}"; \
	if [ "$$pkgs" = "./..." ] || [ -z "$$pkgs" ]; then \
		echo "Running all tests..."; \
		$(GO_TEST) -v ./... $(TESTARGS) -timeout $(TESTTIMEOUT) 2>&1 | tee all.log; \
	else \
		for pkg in $$pkgs; do \
			if echo "$$pkg" | grep -q "^\./"; then \
				pkg_path="$$pkg"; \
				pkg_name=$$(echo "$$pkg" | sed 's|^.*/||'); \
			else \
				pkg_path="./internal/$$pkg"; \
				pkg_name="$$pkg"; \
			fi; \
			echo "Running tests for $$pkg_path $(TESTARGS)... (logging to $$pkg_name.log)"; \
			$(GO_TEST) -v $$pkg_path $(TESTARGS) -timeout $(TESTTIMEOUT) 2>&1 | tee $$pkg_name.log; \
		done; \
	fi

# Run tests and show only failures.
# Examples:
#   make test-failures database
#   make test-failures database handlers
#   make test-failures (all packages)
#   make test-failures indexer TESTARGS="-run=TestNew"
test-failures:
	@goals="$(filter-out test-failures,$(MAKECMDGOALS))"; \
	pkgs="$${goals:-$(PKG)}"; \
	echo "Running tests and showing failures only..."; \
	if [ "$$pkgs" = "./..." ] || [ -z "$$pkgs" ]; then \
		$(GO_TEST) -v ./... $(TESTARGS) -timeout $(TESTTIMEOUT) 2>&1 | tee failures-all.log | grep -E "FAIL|--- FAIL|panic" || echo "✓ All tests passed!"; \
	else \
		for pkg in $$pkgs; do \
			if echo "$$pkg" | grep -q "^\./"; then \
				pkg_path="$$pkg"; \
				pkg_name=$$(echo "$$pkg" | sed 's|^.*/||'); \
			else \
				pkg_path="./internal/$$pkg"; \
				pkg_name="$$pkg"; \
			fi; \
			echo "Testing $$pkg_path... (logging to failures-$$pkg_name.log)"; \
			$(GO_TEST) -v $$pkg_path $(TESTARGS) -timeout $(TESTTIMEOUT) 2>&1 | tee failures-$$pkg_name.log | grep -E "FAIL|--- FAIL|panic" || echo "✓ Tests passed for $$pkg_name!"; \
		done; \
	fi

# Run tests with coverage report.
# Examples:
#   make test-coverage (all packages)
#   make test-coverage database
#   make test-coverage database handlers
#   make test-coverage indexer TESTARGS="-run=TestNew"
test-coverage:
	@goals="$(filter-out test-coverage,$(MAKECMDGOALS))"; \
	pkgs="$${goals:-$(PKG)}"; \
	if [ "$$pkgs" = "./..." ] || [ -z "$$pkgs" ]; then \
		echo "Running tests with coverage for all packages..."; \
		$(GO_TEST) -v -coverprofile=coverage.out ./... $(TESTARGS) -timeout $(TESTTIMEOUT) 2>&1 | tee coverage-all.log; \
		go tool cover -html=coverage.out -o coverage.html; \
		echo "Coverage report: coverage.html"; \
		go tool cover -func=coverage.out | grep total; \
	else \
		for pkg in $$pkgs; do \
			if echo "$$pkg" | grep -q "^\./"; then \
				pkg_path="$$pkg"; \
				pkg_name=$$(echo "$$pkg" | sed 's|^.*/||'); \
			else \
				pkg_path="./internal/$$pkg"; \
				pkg_name="$$pkg"; \
			fi; \
			echo "Running tests with coverage for $$pkg_path... (logging to coverage-$$pkg_name.log)"; \
			$(GO_TEST) -v -coverprofile=coverage-$$pkg_name.out $$pkg_path $(TESTARGS) -timeout $(TESTTIMEOUT) 2>&1 | tee coverage-$$pkg_name.log; \
			if [ -f coverage-$$pkg_name.out ]; then \
				go tool cover -html=coverage-$$pkg_name.out -o coverage-$$pkg_name.html; \
				echo "Coverage report for $$pkg_name: coverage-$$pkg_name.html"; \
				go tool cover -func=coverage-$$pkg_name.out | grep total; \
			fi; \
		done; \
	fi

# Display coverage summary from a previous test-coverage run
test-coverage-report:
	@echo "Generating coverage report..."
	@if [ ! -f coverage.out ]; then \
		echo "Error: coverage.out not found. Run 'make test-coverage' first."; \
		exit 1; \
	fi
	go tool cover -func=coverage.out

test-race:
	@echo "Running tests with race detector..."
	$(GO_TEST) -race -v ./... 2>&1 | tee race.log

test-bench:
	@echo "Running benchmarks..."
	$(GO_TEST) -bench=. -benchmem ./... 2>&1 | tee bench.log

# Run benchmarks for specific packages, with optional benchmark name filter.
# Automatically resolves short package names (e.g., "database" -> "./internal/database").
# Examples:
#   make test-bench-package database
#   make test-bench-package database BENCH=BenchmarkListDirectory
#   make test-bench-package database handlers BENCH=Benchmark.*Endpoint
#   make test-bench-package ./internal/database BENCH=BenchmarkSearch
test-bench-package:
	@goals="$(filter-out test-bench-package,$(MAKECMDGOALS))"; \
	pkgs="$${goals:-$(PKG)}"; \
	bench="$${BENCH:-.}"; \
	if [ "$$pkgs" = "./..." ] || [ -z "$$pkgs" ]; then \
		echo "Running benchmarks for all packages (filter: $$bench)..."; \
		$(GO_TEST) -bench="$$bench" -benchmem ./... $(TESTARGS) -timeout $(TESTTIMEOUT) 2>&1 | tee bench-all.log; \
	else \
		for pkg in $$pkgs; do \
			if echo "$$pkg" | grep -q "^\./"; then \
				pkg_path="$$pkg"; \
				pkg_name=$$(echo "$$pkg" | sed 's|^.*/||'); \
			else \
				pkg_path="./internal/$$pkg"; \
				pkg_name="$$pkg"; \
			fi; \
			echo "Running benchmarks for $$pkg_path (filter: $$bench)... (logging to bench-$$pkg_name.log)"; \
			$(GO_TEST) -bench="$$bench" -benchmem $$pkg_path $(TESTARGS) -timeout $(TESTTIMEOUT) 2>&1 | tee bench-$$pkg_name.log; \
		done; \
	fi

test-bench-performance:
	@echo "Running performance optimization benchmarks..."
	@echo "Includes cache size, query optimization, and HTTP endpoint benchmarks"
	$(GO_TEST) -bench=BenchmarkGetCacheSize -benchmem ./internal/media/ 2>&1 | tee bench-cache.log
	$(GO_TEST) -bench=BenchmarkListDirectory -benchmem ./internal/database/ 2>&1 | tee bench-queries.log
	$(GO_TEST) -bench=BenchmarkGetMediaInDirectory -benchmem ./internal/database/ 2>&1 | tee bench-media.log
	$(GO_TEST) -bench=Benchmark.*Endpoint -benchmem ./internal/handlers/ 2>&1 | tee bench-handlers.log
	@echo "Benchmark results saved to bench-*.log files"

test-bench-large:
	@echo "Running large dataset benchmarks (this may take a while)..."
	$(GO_TEST) -bench=.*Large -benchtime=10s -timeout=30m ./internal/database/ ./internal/media/ 2>&1 | tee bench-large.log

test-performance:
	@echo "Running performance tests..."
	$(GO_TEST) -v -run=".*Performance.*" -timeout=30m ./internal/database/ ./internal/media/ ./internal/handlers/ 2>&1 | tee test-performance.log

# Run only unit tests (fast, no external dependencies)
test-unit:
	@echo "Running unit tests (excluding integration)..."
	$(GO_TEST) -short -v -coverprofile=coverage-unit.out -json ./... 2>&1 | tee unit.log | tee test-unit.json | grep -v '"Action":"output"' || true
	@echo ""
	@echo "Unit test coverage:"
	@go tool cover -func=coverage-unit.out | grep total || true

# Run only integration tests (require external dependencies)
test-integration:
	@echo "Running integration tests only..."
	@echo "Note: Integration tests may take longer as they test with real dependencies"
	$(GO_TEST) -v -run=Integration -coverprofile=coverage-integration.out -json ./... 2>&1 | tee integration.log | tee test-integration.json | grep -v '"Action":"output"' || true
	@if [ -f coverage-integration.out ]; then \
		echo ""; \
		echo "Integration test coverage:"; \
		go tool cover -func=coverage-integration.out | grep total || true; \
	fi

# Run all Go tests (unit + integration) with coverage
test-all:
	@echo "Running all tests (unit + integration) with coverage..."
	$(GO_TEST) -v -coverprofile=coverage-all.out ./... 2>&1 | tee all.log
	@echo ""
	@echo "Overall test coverage:"
	@go tool cover -func=coverage-all.out | grep total

# Merge coverage from separate unit and integration test runs
test-coverage-merge:
	@echo "Merging coverage reports..."
	@if [ -f coverage-unit.out ] && [ -f coverage-integration.out ]; then \
		echo "mode: set" > coverage-merged.out; \
		grep -h -v "^mode:" coverage-unit.out coverage-integration.out | sort -u >> coverage-merged.out; \
		go tool cover -html=coverage-merged.out -o coverage-merged.html; \
		echo "Merged coverage report: coverage-merged.html"; \
		go tool cover -func=coverage-merged.out | grep total; \
	else \
		echo "Error: Both coverage-unit.out and coverage-integration.out must exist."; \
		echo "Run 'make test-unit' and 'make test-integration' first."; \
		exit 1; \
	fi

test-clean:
	@echo "Cleaning test artifacts..."
	rm -f coverage.out coverage.html coverage-*.out coverage-*.html test-*.json *.log
	go clean -testcache

# =============================================================================
# PR Check Targets
# =============================================================================

# Detect changed files: committed (vs base branch) + uncommitted/staged + untracked (respects .gitignore)
_CHANGED_FILES = $(shell \
	{ git diff --name-only $(PR_BASE)...HEAD 2>/dev/null; \
	  git diff --name-only HEAD 2>/dev/null; \
	  git diff --name-only --cached 2>/dev/null; \
	  git diff --name-only 2>/dev/null; \
	  git ls-files --others --exclude-standard 2>/dev/null; \
	} | sort -u)

# Go backend changes (matches CI "go" filter)
# BACKEND_ONLY=1 forces backend, FRONTEND_ONLY=1 skips backend, FORCE=1 forces both.
_HAS_GO_CHANGES = $(shell \
	if [ "$(BACKEND_ONLY)" = "1" ] || [ "$(FORCE)" = "1" ]; then echo "1"; \
	elif [ "$(FRONTEND_ONLY)" = "1" ]; then echo ""; \
	elif echo "$(_CHANGED_FILES)" | tr ' ' '\n' | grep -qE '\.go$$|^go\.(mod|sum)$$|^Makefile$$'; then echo "1"; \
	else echo ""; fi)

# Frontend changes (matches CI "frontend" filter — covers the SvelteKit frontend/)
# FRONTEND_ONLY=1 forces frontend, BACKEND_ONLY=1 skips frontend, FORCE=1 forces both.
_HAS_FRONTEND_CHANGES = $(shell \
	if [ "$(FRONTEND_ONLY)" = "1" ] || [ "$(FORCE)" = "1" ]; then echo "1"; \
	elif [ "$(BACKEND_ONLY)" = "1" ]; then echo ""; \
	elif echo "$(_CHANGED_FILES)" | tr ' ' '\n' | grep -qE '^frontend/.*\.(ts|svelte|js|css|html)$$|^frontend/package(-lock)?\.json$$'; then echo "1"; \
	else echo ""; fi)

PR_CHECK_GO_LINT_TARGET ?= lint

# Run PR checks, only for changed areas (use FORCE=1 to run all)
pr-check:
	@echo "Running PR checks (base: $(PR_BASE))..."
	@echo "Changed files:"
	@echo "$(_CHANGED_FILES)" | tr ' ' '\n' | sed 's/^/  /'
	@echo ""
	@if [ -n "$(_HAS_GO_CHANGES)" ]; then \
		echo "Go changes detected."; \
	else \
		echo "No Go changes detected — skipping backend checks."; \
	fi
	@if [ -n "$(_HAS_FRONTEND_CHANGES)" ]; then \
		echo "Frontend changes detected."; \
	else \
		echo "No frontend changes detected — skipping frontend checks."; \
	fi
	@echo ""
	@# ── Backend checks ──
	@if [ -n "$(_HAS_GO_CHANGES)" ]; then \
		if [ "$(PR_CHECK_GO_LINT_TARGET)" = "lint-fix" ]; then \
			echo "Step 1: Running Go linter with autofix..."; \
		else \
			echo "Step 1: Running Go linter..."; \
		fi; \
		$(MAKE) $(PR_CHECK_GO_LINT_TARGET) || exit 1; \
		echo ""; \
		echo "Step 2: Running Go tests..."; \
		$(MAKE) test || exit 1; \
		echo ""; \
		echo "Step 3: Running race detector..."; \
		$(MAKE) test-race || exit 1; \
		echo ""; \
	fi
	@# ── Frontend checks ──
	@if [ -n "$(_HAS_FRONTEND_CHANGES)" ]; then \
		echo "Step 4: Running frontend lint (ESLint)..."; \
		$(MAKE) frontend-lint || exit 1; \
		echo ""; \
		echo "Step 4b: Running frontend format check..."; \
		$(MAKE) frontend-format-check || exit 1; \
		echo ""; \
		echo "Step 4c: Running frontend type check (svelte-check)..."; \
		$(MAKE) frontend-check || exit 1; \
		echo ""; \
		echo "Step 5: Running frontend unit tests..."; \
		$(MAKE) frontend-test-unit || exit 1; \
		echo ""; \
		echo "Step 6: Running frontend integration tests (ephemeral server)..."; \
		$(MAKE) frontend-test-integration-auto || exit 1; \
		echo ""; \
		echo "Step 7: Running frontend Playwright smoke suite (ephemeral server)..."; \
		$(MAKE) frontend-test-e2e-smoke-auto || exit 1; \
		echo ""; \
	fi
	@if [ -z "$(_HAS_GO_CHANGES)" ] && [ -z "$(_HAS_FRONTEND_CHANGES)" ]; then \
		echo "No relevant changes detected. Nothing to check!"; \
		echo "  (Use 'make pr-check FORCE=1' to run all checks anyway)"; \
	else \
		echo "All relevant PR checks completed successfully!"; \
	fi

# Run PR checks with Go lint autofix enabled, only for changed areas (use FORCE=1 to run all)
pr-check-fix:
	@$(MAKE) pr-check PR_CHECK_GO_LINT_TARGET=lint-fix FORCE=$(FORCE) PR_BASE=$(PR_BASE)

# Force-run all PR checks regardless of changes
pr-check-all:
	@$(MAKE) pr-check FORCE=1

# Run only backend (Go) PR checks
pr-check-backend:
	@$(MAKE) pr-check BACKEND_ONLY=1 PR_BASE=$(PR_BASE)

# Run only backend PR checks with Go lint autofix
pr-check-backend-fix:
	@$(MAKE) pr-check BACKEND_ONLY=1 PR_CHECK_GO_LINT_TARGET=lint-fix PR_BASE=$(PR_BASE)

# Run only frontend PR checks
pr-check-frontend:
	@$(MAKE) pr-check FRONTEND_ONLY=1 PR_BASE=$(PR_BASE)

# =============================================================================
# Go Lint Targets
# =============================================================================

fmt: format-all
	@echo "Formatting finished."

gofmt: _check-go-version
	@echo "Formatting Go code..."
	@files="$$(gofmt -l $$(git ls-files --cached --others --exclude-standard -- '*.go'))"; \
	if [ -z "$$files" ]; then \
		echo "  No Go formatting changes needed."; \
	else \
		echo "  Updating Go files:"; \
		printf '%s\n' "$$files" | sed 's/^/    - /'; \
		gofmt -w $$files; \
		remaining="$$(gofmt -l $$files)"; \
		if [ -n "$$remaining" ]; then \
			echo "  Remaining Go formatting issues:"; \
			printf '%s\n' "$$remaining" | sed 's/^/    - /'; \
			exit 1; \
		fi; \
		echo "  Go formatting complete."; \
	fi

lint: _check-go-version
	@echo "Linting Go code..."
	golangci-lint run --config=.golangci.yml

lint-fix: _check-go-version
	@echo "Fixing Go lint issues..."
	golangci-lint run --fix --config=.golangci.yml

# =============================================================================
# Frontend Targets — Setup & Linting
# =============================================================================

frontend-install:
	@echo "Installing frontend dependencies..."
	cd $(FRONTEND_DIR) && npm install

# Generate frontend/.svelte-kit/ (types + tsconfig) without a full build.
# Playwright resolves frontend/tsconfig.json — which extends
# ./.svelte-kit/tsconfig.json — before loading any spec, and errors out if that
# file is missing. Normally `svelte-build` generates it as a side effect, but
# targets that never build the frontend on the host (Docker-backed runs) or that
# run against an already-started backend would otherwise fail on a fresh
# checkout. Every Playwright target depends on this; it is cheap and idempotent.
frontend-sveltekit-sync:
	@cd $(FRONTEND_DIR) && npx svelte-kit sync

# Lint all frontend code (JS + CSS)
frontend-lint:
	@echo "Linting frontend code..."
	cd $(FRONTEND_DIR) && npm run lint

frontend-lint-js:
	@echo "Linting JavaScript..."
	cd $(FRONTEND_DIR) && npm run lint:js

frontend-lint-css:
	@echo "No separate CSS linting — use 'make frontend-lint' (ESLint covers Svelte CSS)."

# Fix all frontend lint issues (JS + CSS)
frontend-lint-fix:
	@echo "Fixing frontend lint issues..."
	cd $(FRONTEND_DIR) && npm run lint:fix

frontend-lint-css-fix:
	@echo "No separate CSS lint fix — use 'make frontend-lint-fix' (ESLint covers Svelte CSS)."

frontend-format:
	@echo "Formatting frontend code..."
	cd $(FRONTEND_DIR) && npm run format

frontend-format-check:
	@echo "Checking frontend code formatting..."
	cd $(FRONTEND_DIR) && npm run format:check

# Run all frontend static checks (lint + format check)
frontend-check:
	@echo "Running all frontend checks..."
	cd $(FRONTEND_DIR) && npm run check

# =============================================================================
# Frontend Targets — Development
# =============================================================================

# Standalone frontend dev server (no Go backend)
frontend-dev:
	@echo "Starting frontend dev server (standalone)..."
	cd $(FRONTEND_DIR) && npm run dev

# =============================================================================
# Frontend Targets — Tests
# =============================================================================

# Run all frontend tests (unit + integration + e2e; requires backend)
frontend-test:
	@echo "Running all frontend tests (requires backend for integration/e2e tests)..."
	@echo "Note: Start backend with 'make dev' in another terminal first"
	cd $(FRONTEND_DIR) && npm test

# Run frontend unit tests (no backend required)
frontend-test-unit:
	@echo "Running frontend unit tests (no backend required)..."
	cd $(FRONTEND_DIR) && npm run test:unit:only

# Run frontend integration tests (requires backend at TEST_BASE_URL or localhost:8080)
frontend-test-integration:
	@echo "Running frontend integration tests..."
	@echo "Note: Requires backend running (use 'make frontend-test-integration-auto' for automatic server)"
	cd $(FRONTEND_DIR) && npm run test:integration

# Run frontend integration tests with an ephemeral test server
frontend-test-integration-auto: svelte-build
	@echo "Running frontend integration tests with ephemeral test server..."
	@./hack/run-with-test-server.sh $(MAKE) frontend-test-integration

# Run frontend E2E tests (requires backend at TEST_BASE_URL or localhost:8080)
frontend-test-e2e: frontend-sveltekit-sync
	@echo "Running frontend E2E tests..."
	@echo "Note: Performance specs and docs screenshot generation specs are excluded by default"
	@echo "Note: Use 'make frontend-test-e2e-performance*' for performance lanes and 'make frontend-test-e2e-docs-screenshots' for docs image generation"
	@echo "Note: Requires backend running (use 'make frontend-test-e2e-auto' for automatic server)"
	@echo "Logging to ../e2e.log"
	cd $(FRONTEND_DIR) && npm run test:e2e 2>&1 | tee ../e2e.log

# Run frontend visual regression E2E tests against committed snapshot baselines.
# Uses the chromium-visual Playwright project (headed + Xvfb) so that
# toHaveScreenshot()/Page.captureScreenshot never hangs in this WSL2 environment.
frontend-test-e2e-visual: frontend-sveltekit-sync
	@echo "Running frontend E2E visual regression suite..."
	@echo "Note: Requires backend running (use 'make frontend-test-e2e-visual-auto' for automatic server)"
	@echo "Logging to ../e2e-visual.log"
	@DISPLAY_NUM=99; \
	while [ -f "/tmp/.X$${DISPLAY_NUM}-lock" ]; do DISPLAY_NUM=$$((DISPLAY_NUM + 1)); done; \
	Xvfb :$${DISPLAY_NUM} -screen 0 1440x1100x24 -nolisten tcp & \
	XVFB_PID=$$!; \
	sleep 1; \
	DISPLAY=:$${DISPLAY_NUM} bash -c 'set -o pipefail; cd $(FRONTEND_DIR) && npm run test:e2e:visual 2>&1 | tee ../e2e-visual.log'; \
	EXIT=$$?; \
	kill $$XVFB_PID 2>/dev/null || true; \
	exit $$EXIT

# Run frontend visual regression E2E tests with an ephemeral test server
frontend-test-e2e-visual-auto:
	@echo "Running frontend E2E visual regression suite with ephemeral test server..."
	@echo "Logging to e2e-visual-auto.log"
	@./hack/run-with-test-server.sh $(MAKE) frontend-test-e2e-visual 2>&1 | tee e2e-visual-auto.log

# Generate/update visual regression snapshot baselines from the live UI state.
# Uses the chromium-visual Playwright project (headed + Xvfb) — same reason as
# frontend-test-e2e-visual: toHaveScreenshot hangs in headless Chrome.
frontend-test-e2e-visual-baselines: frontend-sveltekit-sync
	@echo "Generating frontend visual regression snapshot baselines..."
	@echo "Note: Requires backend running (use 'make frontend-test-e2e-visual-baselines-auto' for automatic server)"
	@echo "Logging to ../e2e-visual-baselines.log"
	@DISPLAY_NUM=99; \
	while [ -f "/tmp/.X$${DISPLAY_NUM}-lock" ]; do DISPLAY_NUM=$$((DISPLAY_NUM + 1)); done; \
	Xvfb :$${DISPLAY_NUM} -screen 0 1440x1100x24 -nolisten tcp & \
	XVFB_PID=$$!; \
	sleep 1; \
	DISPLAY=:$${DISPLAY_NUM} bash -c 'set -o pipefail; cd $(FRONTEND_DIR) && npm run test:e2e:visual:baselines 2>&1 | tee ../e2e-visual-baselines.log'; \
	EXIT=$$?; \
	kill $$XVFB_PID 2>/dev/null || true; \
	exit $$EXIT

# Generate/update visual regression snapshot baselines with an ephemeral test server.
frontend-test-e2e-visual-baselines-auto:
	@echo "Generating frontend visual regression snapshot baselines with ephemeral test server..."
	@echo "Logging to e2e-visual-baselines-auto.log"
	@./hack/run-with-test-server.sh $(MAKE) frontend-test-e2e-visual-baselines 2>&1 | tee e2e-visual-baselines-auto.log

# Run the stable Chromium Playwright smoke suite (requires backend at TEST_BASE_URL or localhost:8080)
frontend-test-e2e-smoke: frontend-sveltekit-sync
	@echo "Running frontend E2E smoke suite..."
	@echo "Note: Requires backend running (use 'make frontend-test-e2e-smoke-auto' for automatic server)"
	@echo "Logging to ../e2e-smoke.log"
	cd $(FRONTEND_DIR) && npm run test:e2e:smoke 2>&1 | tee ../e2e-smoke.log

# Run the stable Chromium Playwright smoke suite with an ephemeral test server
frontend-test-e2e-smoke-auto: svelte-build
	@echo "Running frontend E2E smoke suite with ephemeral test server..."
	@echo "Logging to e2e-smoke-auto.log"
	@./hack/run-with-test-server.sh $(MAKE) frontend-test-e2e-smoke 2>&1 | tee e2e-smoke-auto.log

# Run the Docker-backed runtime smoke suite (canonical smoke coverage plus real autotagger extraction)
# Depends on frontend-sveltekit-sync: the server image is built by Docker, so
# nothing generates frontend/.svelte-kit/ on the host before Playwright loads
# tsconfig.json.
frontend-test-e2e-runtime-smoke: frontend-sveltekit-sync
	@echo "Running frontend Docker runtime smoke suite..."
	@echo "Note: Requires backend running (use 'make frontend-test-e2e-runtime-smoke-auto' for automatic Docker server)"
	@echo "Logging to ../e2e-runtime-smoke.log"
	cd $(FRONTEND_DIR) && npm run test:e2e:runtime-smoke 2>&1 | tee ../e2e-runtime-smoke.log

# Run the Docker-backed runtime smoke suite with an ephemeral Docker test server
frontend-test-e2e-runtime-smoke-auto:
	@echo "Running frontend Docker runtime smoke suite with ephemeral Docker server..."
	@echo "Logging to e2e-runtime-smoke-auto.log"
	@bash ./hack/run-with-docker-test-server.sh $(MAKE) frontend-test-e2e-runtime-smoke 2>&1 | tee e2e-runtime-smoke-auto.log

# Run frontend E2E tests with an ephemeral test server
frontend-test-e2e-auto: svelte-build
	@echo "Running frontend E2E tests with ephemeral test server..."
	@echo "Logging to e2e-auto.log"
	@./hack/run-with-test-server.sh $(MAKE) frontend-test-e2e 2>&1 | tee e2e-auto.log

# Run non-soak frontend performance E2E tests (requires backend at TEST_BASE_URL or localhost:8080)
frontend-test-e2e-performance:
	@echo "Running frontend E2E performance suite..."
	@echo "Note: Excludes soak tests; use 'make frontend-test-e2e-performance-soak' for the long-run tier"
	@echo "Note: Requires backend running (use 'make frontend-test-e2e-performance-auto' for automatic server)"
	@echo "Logging to ../e2e-performance.log"
	cd $(FRONTEND_DIR) && npm run test:e2e:performance 2>&1 | tee ../e2e-performance.log

# Run non-soak frontend performance E2E tests with an ephemeral test server
frontend-test-e2e-performance-auto:
	@echo "Running frontend E2E performance suite with ephemeral test server..."
	@echo "Logging to e2e-performance-auto.log"
	@./hack/run-with-test-server.sh $(MAKE) frontend-test-e2e-performance 2>&1 | tee e2e-performance-auto.log

# Run the fast baseline performance suite in Chromium
frontend-test-e2e-performance-smoke:
	@echo "Running frontend E2E performance smoke suite..."
	@echo "Note: Requires backend running at TEST_BASE_URL or http://localhost:8080 (use 'make frontend-test-e2e-performance-smoke-auto' for automatic server)"
	@echo "Logging to ../e2e-performance-smoke.log"
	cd $(FRONTEND_DIR) && npm run test:e2e:performance:smoke 2>&1 | tee ../e2e-performance-smoke.log

# Run the fast baseline performance suite in Chromium with an ephemeral test server
frontend-test-e2e-performance-smoke-auto:
	@echo "Running frontend E2E performance smoke suite with ephemeral test server..."
	@echo "Logging to e2e-performance-smoke-auto.log"
	@./hack/run-with-test-server.sh $(MAKE) frontend-test-e2e-performance-smoke 2>&1 | tee e2e-performance-smoke-auto.log

# Run the long-running soak performance suite in Chromium
frontend-test-e2e-performance-soak:
	@echo "Running frontend E2E performance soak suite..."
	@echo "Note: Requires backend running at TEST_BASE_URL or http://localhost:8080"
	@echo "Logging to ../e2e-performance-soak.log"
	cd $(FRONTEND_DIR) && npm run test:e2e:performance:soak 2>&1 | tee ../e2e-performance-soak.log

# Run the long-running soak performance suite in Chromium with an ephemeral test server
frontend-test-e2e-performance-soak-auto:
	@echo "Running frontend E2E performance soak suite with ephemeral test server..."
	@echo "Logging to e2e-performance-soak-auto.log"
	@./hack/run-with-test-server.sh $(MAKE) frontend-test-e2e-performance-soak 2>&1 | tee e2e-performance-soak-auto.log

# Generate documentation screenshots from a dedicated Playwright workflow.
# The chromium-screenshots Playwright project runs Chromium headed (headless: false)
# so the display compositor is fully active and locator.screenshot() completes
# instantly.  We spin up an Xvfb virtual display for the duration of the run and
# tear it down afterwards — no xauth needed because Xvfb started without -auth
# accepts all local connections from the same user.
frontend-test-e2e-docs-screenshots: frontend-sveltekit-sync
	@echo "Generating documentation screenshots from Playwright..."
	@echo "Note: Requires backend running (use 'make frontend-test-e2e-docs-screenshots-auto' for automatic server)"
	@DISPLAY_NUM=99; \
	while [ -f "/tmp/.X$${DISPLAY_NUM}-lock" ]; do DISPLAY_NUM=$$((DISPLAY_NUM + 1)); done; \
	Xvfb :$${DISPLAY_NUM} -screen 0 1440x1100x24 -nolisten tcp & \
	XVFB_PID=$$!; \
	sleep 1; \
	DISPLAY=:$${DISPLAY_NUM} sh -c 'cd $(FRONTEND_DIR) && npm run test:e2e:docs-screenshots'; \
	EXIT=$$?; \
	kill $$XVFB_PID 2>/dev/null || true; \
	exit $$EXIT

# Generate documentation screenshots with an ephemeral test server.
frontend-test-e2e-docs-screenshots-auto:
	@echo "Generating documentation screenshots with an ephemeral test server..."
	@./hack/run-with-test-server.sh $(MAKE) frontend-test-e2e-docs-screenshots

# Run frontend tests with coverage.
# Examples:
#   make frontend-test-coverage (all tests)
#   make frontend-test-coverage favorites
#   make frontend-test-coverage favorites gallery
#   make frontend-test-coverage tests/unit/favorites.test.js
frontend-test-coverage:
	@goals="$(filter-out frontend-test-coverage,$(MAKECMDGOALS))"; \
	files="$${goals:-$(FILE)}"; \
	if [ -z "$$files" ]; then \
		echo "Running all frontend tests with coverage..."; \
		echo "Note: Requires backend running at http://localhost:8080"; \
		cd $(FRONTEND_DIR) && npm run test:coverage; \
	else \
		cd $(FRONTEND_DIR) && \
		for file in $$files; do \
			if echo "$$file" | grep -q "\.test\.js$$"; then \
				file_path="$$file"; \
				file_name=$$(echo "$$file" | sed 's|^.*/||' | sed 's|\.test\.js$$||'); \
			else \
				file_path="$$file"; \
				file_name="$$file"; \
			fi; \
			echo "Running coverage for $$file_path... (logging to ../coverage-$$file_name.log)"; \
			npm run test:file -- "$$file_path" --coverage 2>&1 | tee "../coverage-$$file_name.log"; \
		done; \
	fi

# Run frontend unit tests only with coverage
frontend-test-unit-coverage:
	@echo "Running frontend unit tests with coverage..."
	cd $(FRONTEND_DIR) && npm run test:unit:coverage

# Run frontend unit tests in watch mode
frontend-test-unit-watch:
	@echo "Running frontend unit tests in watch mode..."
	cd $(FRONTEND_DIR) && npm run test:unit:watch

# Run frontend unit tests with interactive UI
frontend-test-unit-ui:
	@echo "Running frontend unit tests with UI..."
	cd $(FRONTEND_DIR) && npm run test:unit:ui

# Run specific frontend test files.
# Examples:
#   make frontend-test-file favorites
#   make frontend-test-file favorites gallery
#   make frontend-test-file tests/unit/favorites.test.js
frontend-test-file:
	@goals="$(filter-out frontend-test-file,$(MAKECMDGOALS))"; \
	files="$${goals:-$(FILE)}"; \
	if [ -z "$$files" ]; then \
		echo "Error: Please specify a test file"; \
		echo "Usage: make frontend-test-file <filename>"; \
		echo "Examples:"; \
		echo "  make frontend-test-file favorites"; \
		echo "  make frontend-test-file favorites gallery"; \
		echo "  make frontend-test-file tests/unit/favorites.test.js"; \
		exit 1; \
	fi; \
	cd $(FRONTEND_DIR) && \
	for file in $$files; do \
		if echo "$$file" | grep -q "\.test\.js$$"; then \
			file_path="$$file"; \
			file_name=$$(echo "$$file" | sed 's|^.*/||' | sed 's|\.test\.js$$||'); \
		else \
			file_path="$$file"; \
			file_name="$$file"; \
		fi; \
		echo "Running tests for $$file_path... (logging to ../$$file_name.test.log)"; \
		npm run test:file -- "$$file_path" 2>&1 | tee "../$$file_name.test.log"; \
	done

# =============================================================================
# Frontend Targets — E2E Tests
# =============================================================================

# Run E2E tests by module/tag.
# Examples:
#   make frontend-test-e2e-module search
#   make frontend-test-e2e-module gallery settings
#   make frontend-test-e2e-module @video
frontend-test-e2e-module: frontend-sveltekit-sync
	@goals="$(filter-out frontend-test-e2e-module,$(MAKECMDGOALS))"; \
	modules="$${goals:-$(MODULE)}"; \
	if [ -z "$$modules" ]; then \
		echo "Error: Please specify a module/tag"; \
		echo "Usage: make frontend-test-e2e-module <module>"; \
		echo "Examples:"; \
		echo "  make frontend-test-e2e-module search"; \
		echo "  make frontend-test-e2e-module gallery settings"; \
		echo "  make frontend-test-e2e-module @video"; \
		echo ""; \
		echo "Available module tags:"; \
		echo "  Core: @auth @core @session"; \
		echo "  UI: @gallery @lightbox @video @navigation"; \
		echo "  Features: @search @settings @playlist @tags @favorites"; \
		echo "  Interaction: @keyboard @mobile @touch"; \
		echo "  Performance: @performance @perf-smoke @soak"; \
		exit 1; \
	fi; \
	cd $(FRONTEND_DIR) && \
	for module in $$modules; do \
		tag=$$(echo "$$module" | sed 's/^@//'); \
		echo "Running E2E tests for @$$tag... (logging to ../e2e-$$tag.log)"; \
		npx playwright test --reporter=list --grep "@$$tag" 2>&1 | tee "../e2e-$$tag.log"; \
	done

# Run E2E tests by category (directory).
# Tests are organized in: core/, features/, ui/, workflows/
# Examples:
#   make frontend-test-e2e-category core
#   make frontend-test-e2e-category features ui
frontend-test-e2e-category: frontend-sveltekit-sync
	@goals="$(filter-out frontend-test-e2e-category,$(MAKECMDGOALS))"; \
	categories="$${goals:-$(CATEGORY)}"; \
	if [ -z "$$categories" ]; then \
		echo "Error: Please specify a category"; \
		echo "Usage: make frontend-test-e2e-category <category>"; \
		echo "Examples:"; \
		echo "  make frontend-test-e2e-category core"; \
		echo "  make frontend-test-e2e-category features ui"; \
		echo ""; \
		echo "Available categories: core, features, ui, workflows"; \
		exit 1; \
	fi; \
	cd $(FRONTEND_DIR) && \
	for category in $$categories; do \
		echo "Running E2E tests for category: $$category... (logging to ../e2e-category-$$category.log)"; \
		npm run test:e2e -- e2e/specs/$$category/ 2>&1 | tee "../e2e-category-$$category.log"; \
	done

# Run specific E2E spec files.
# Examples:
#   make frontend-test-e2e-file auth
#   make frontend-test-e2e-file gallery search
#   make frontend-test-e2e-file e2e/specs/core/auth.spec.js
frontend-test-e2e-file: frontend-sveltekit-sync
	@goals="$(filter-out frontend-test-e2e-file,$(MAKECMDGOALS))"; \
	files="$${goals:-$(FILE)}"; \
	if [ -z "$$files" ]; then \
		echo "Error: Please specify a spec file"; \
		echo "Usage: make frontend-test-e2e-file <spec>"; \
		echo "Examples:"; \
		echo "  make frontend-test-e2e-file auth"; \
		echo "  make frontend-test-e2e-file gallery search"; \
		echo "  make frontend-test-e2e-file e2e/specs/core/auth.spec.js"; \
		echo ""; \
		echo "Available spec files:"; \
		echo "  auth, gallery, gallery-filter, lightbox, navigation, search, search-shortcut, settings"; \
		exit 1; \
	fi; \
	cd $(FRONTEND_DIR) && \
	for file in $$files; do \
		if echo "$$file" | grep -qE '\.spec\.(ts|js)$$'; then \
			file_path="$$file"; \
			file_name=$$(echo "$$file" | sed 's|^.*/||' | sed 's|\.spec\.\(ts\|js\)$$||'); \
		elif echo "$$file" | grep -q "e2e/"; then \
			file_path="$$file"; \
			file_name=$$(echo "$$file" | sed 's|^.*/||' | sed 's|\.spec\.\(ts\|js\)$$||'); \
		else \
			file_path=$$(find e2e -name "*$$file*.spec.ts" -o -name "*$$file*.spec.js" 2>/dev/null | head -1); \
			file_name="$$file"; \
			if [ -z "$$file_path" ]; then \
				echo "Error: No spec file found matching '$$file'"; \
				echo "Searched: e2e/**/*$$file*.spec.(ts|js)"; \
				exit 1; \
			fi; \
		fi; \
		echo "Running E2E tests for $$file_path... (logging to ../e2e-$$file_name.log)"; \
		PLAYWRIGHT_HTML_OPEN=never npx playwright test "$$file_path" --reporter=list 2>&1 | tee "../e2e-$$file_name.log"; \
	done

frontend-test-e2e-file-auto:
	@goals="$(filter-out frontend-test-e2e-file-auto,$(MAKECMDGOALS))"; \
	if [ -n "$$goals" ]; then \
		./hack/run-with-test-server.sh $(MAKE) frontend-test-e2e-file $$goals 2>&1 | tee e2e-file-auto.log; \
	elif [ -n "$(FILE)" ]; then \
		./hack/run-with-test-server.sh $(MAKE) frontend-test-e2e-file FILE="$(FILE)" 2>&1 | tee e2e-file-auto.log; \
	else \
		./hack/run-with-test-server.sh $(MAKE) frontend-test-e2e-file 2>&1 | tee e2e-file-auto.log; \
	fi


# Run E2E tests in headed mode (visible browser)
frontend-test-e2e-headed: frontend-sveltekit-sync
	@echo "Running E2E tests in headed mode..."
	@echo "Note: Requires backend running at TEST_BASE_URL or http://localhost:8080"
	@echo "Logging to ../e2e-headed.log"
	cd $(FRONTEND_DIR) && npm run test:e2e:headed 2>&1 | tee ../e2e-headed.log

# Run E2E tests with interactive Playwright UI
frontend-test-e2e-ui:
	@echo "Running E2E tests with interactive UI..."
	@echo "Note: Requires backend running at TEST_BASE_URL or http://localhost:8080"
	@echo "Logging to ../e2e-ui.log"
	cd $(FRONTEND_DIR) && npm run test:e2e:ui 2>&1 | tee ../e2e-ui.log

# Run E2E tests in debug mode
frontend-test-e2e-debug: frontend-sveltekit-sync
	@echo "Running E2E tests in debug mode..."
	@echo "Note: Requires backend running at TEST_BASE_URL or http://localhost:8080"
	@echo "Logging to ../e2e-debug.log"
	cd $(FRONTEND_DIR) && npm run test:e2e:debug 2>&1 | tee ../e2e-debug.log

# Generate E2E test coverage report
frontend-test-e2e-coverage:
	@echo "Generating E2E test coverage report..."
	cd $(FRONTEND_DIR) && npm run test:e2e:coverage
	@echo ""
	@echo "Coverage reports generated:"
	@echo "  HTML:     $(FRONTEND_DIR)/e2e/coverage-reports/e2e-coverage.html"
	@echo "  Markdown: $(FRONTEND_DIR)/e2e/coverage-reports/e2e-coverage.md"
	@echo "  JSON:     $(FRONTEND_DIR)/e2e/coverage-reports/e2e-coverage.json"

# View E2E test HTML report
frontend-test-e2e-report:
	@echo "Opening E2E test report..."
	cd $(FRONTEND_DIR) && npm run test:e2e:report

# =============================================================================
# Combined Lint / Format / Check Targets
# =============================================================================

lint-all: lint frontend-lint
	@echo "All linting complete."

lint-fix-all: lint-fix frontend-lint-fix
	@echo "All lint fixes applied."

format-all: gofmt frontend-format
	@echo "All formatting complete."

check-all: lint frontend-check
	@echo "All checks complete."

# =============================================================================
# Clean Targets
# =============================================================================

clean:
	@echo "Cleaning build artifacts..."
	rm -rf tmp/
	rm -f media-viewer
	rm -f resetpw
	rm -f coverage.out coverage.html coverage-*.out
	rm -f *.log
	rm -rf $(FRONTEND_DIR)/e2e/test-results/
	rm -rf $(FRONTEND_DIR)/coverage/
	rm -rf $(FRONTEND_DIR)/build/
	rm -rf $(FRONTEND_DIR)/.svelte-kit/

clean-all: clean
	@echo "Cleaning all artifacts including node_modules..."
	rm -rf $(FRONTEND_DIR)/node_modules

# =============================================================================
# Docker Targets
# =============================================================================

docker-build:
	@echo "Building Docker image..."
	docker build -t media-viewer .

docker-build-dev:
	@echo "Building Docker image for development..."
	docker build -t media-viewer:dev --build-arg VERSION=$(VERSION) --build-arg COMMIT=$(COMMIT) .

docker-run:
	@echo "Running Docker container..."
	docker run --rm -p 8080:8080 -p 9090:9090 media-viewer

# =============================================================================
# Icons
# =============================================================================

icons:
	@echo "Generating PWA icons..."
	@cd static && node generate-icons.js

# =============================================================================
# Documentation
# =============================================================================

docs-serve:
	@echo "Serving documentation with mkdocs..."
	mkdocs serve -a 0.0.0.0:8000

docs-build:
	@echo "Building documentation with mkdocs..."
	mkdocs build

docs-deploy:
	@echo "Deploying documentation with mkdocs..."
	mkdocs gh-deploy

# =============================================================================
# Sample Media
# =============================================================================

generate-sample-media:
	@echo "Generating sample media files..."
	@chmod +x ./hack/generate-sample-media.sh
	@./hack/generate-sample-media.sh

# Deprecated alias: sample media is generated locally now, not downloaded.
download-sample-media: generate-sample-media

# Test the sample media generator (needs ffmpeg and ffprobe)
test-sample-media:
	@chmod +x ./hack/test-generate-sample-media.sh
	@./hack/test-generate-sample-media.sh

# =============================================================================
# Setup
# =============================================================================

setup: frontend-install svelte-install
	@echo "Installing Go tools..."
	go install github.com/air-verse/air@latest
	go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
	@echo "Setup complete."

# =============================================================================
# SvelteKit Frontend Targets
# =============================================================================

# Install SvelteKit frontend dependencies
svelte-install:
	@echo "Installing SvelteKit frontend dependencies..."
	cd $(FRONTEND_DIR) && npm install

# Start SvelteKit development server (proxies API to Go backend at localhost:8080)
svelte-dev:
	@echo "Starting SvelteKit dev server (proxying API to Go backend at localhost:8080)..."
	cd $(FRONTEND_DIR) && npm run dev

# Build SvelteKit frontend for production
svelte-build:
	@echo "Building SvelteKit frontend..."
	cd $(FRONTEND_DIR) && npm run build

# Preview the production SvelteKit build
svelte-preview:
	@echo "Previewing SvelteKit production build..."
	cd $(FRONTEND_DIR) && npm run preview

# Type-check the SvelteKit frontend
svelte-check:
	@echo "Type-checking SvelteKit frontend..."
	cd $(FRONTEND_DIR) && npm run check

# Lint the SvelteKit frontend
svelte-lint:
	@echo "Linting SvelteKit frontend..."
	cd $(FRONTEND_DIR) && npm run lint

# Fix lint issues in the SvelteKit frontend
svelte-lint-fix:
	@echo "Fixing SvelteKit lint issues..."
	cd $(FRONTEND_DIR) && npm run lint:fix

# Format the SvelteKit frontend
svelte-format:
	@echo "Formatting SvelteKit frontend..."
	cd $(FRONTEND_DIR) && npm run format

# Check formatting of the SvelteKit frontend
svelte-format-check:
	@echo "Checking SvelteKit frontend formatting..."
	cd $(FRONTEND_DIR) && npm run format:check

# Run all SvelteKit unit tests
svelte-test-unit:
	@echo "Running SvelteKit unit tests..."
	cd $(FRONTEND_DIR) && npm run test:unit

# Run SvelteKit unit tests in watch mode
svelte-test-unit-watch:
	@echo "Running SvelteKit unit tests in watch mode..."
	cd $(FRONTEND_DIR) && npm run test:unit:watch

# Run SvelteKit Playwright E2E tests (requires Go backend at TEST_BASE_URL or localhost:8080)
svelte-test-e2e: frontend-sveltekit-sync
	@echo "Running SvelteKit E2E tests..."
	@echo "Note: Requires backend running (use 'make svelte-test-e2e-auto' for automatic server)"
	cd $(FRONTEND_DIR) && npm run test:e2e 2>&1 | tee ../e2e-svelte.log

# Run SvelteKit E2E tests with an ephemeral test server
svelte-test-e2e-auto:
	@echo "Running SvelteKit E2E tests with ephemeral test server..."
	@./hack/run-with-test-server.sh $(MAKE) svelte-test-e2e 2>&1 | tee e2e-svelte-auto.log

# Run all SvelteKit tests
svelte-test: svelte-test-unit svelte-test-e2e

# Build SvelteKit and copy output so the Go backend can serve it
svelte-build-serve: svelte-build
	@echo "SvelteKit build complete. Output in $(FRONTEND_DIR)/build — Go backend will serve from there."

# =============================================================================
# Help
# =============================================================================

help:
	@echo "Media Viewer Makefile"
	@echo ""
	@echo "═══════════════════════════════════════════════════════════════════"
	@echo " Build"
	@echo "═══════════════════════════════════════════════════════════════════"
	@echo "  build              Build the main application"
	@echo "  build-all          Build main application and resetpw tool"
	@echo "  resetpw            Build the password reset tool"
	@echo "  release-build      Build with release optimizations (-s -w)"
	@echo ""
	@echo "═══════════════════════════════════════════════════════════════════"
	@echo " Release"
	@echo "═══════════════════════════════════════════════════════════════════"
	@echo "  prepare-release    Create release branch, bump package.json, add bot PR changelog entries, stamp changelog"
	@echo "                       make prepare-release VERSION=v0.15.0"
	@echo "  tag-release        Tag main and push to trigger the release workflow"
	@echo "                       make tag-release VERSION=v0.15.0"
	@echo ""
	@echo "  Full flow:"
	@echo "    1. make prepare-release VERSION=v0.15.0   (on main)"
	@echo "    2. Open PR, review, and merge"
	@echo "    3. git checkout main && git pull origin main"
	@echo "    4. make tag-release VERSION=v0.15.0        (on main)"
	@echo ""

	@echo "═══════════════════════════════════════════════════════════════════"
	@echo " Development"
	@echo "═══════════════════════════════════════════════════════════════════"
	@echo "  run                Run the application"
	@echo "  dev                Run with hot reload (air, debug logging)"
	@echo "  dev-info           Run with hot reload (air, info logging)"
	@echo "  dev-proxy          Run frontend with live reload, proxying to Go backend"
	@echo "  dev-frontend       Alias for dev-proxy"
	@echo "  dev-full           Run both Go and frontend dev servers"
	@echo "  frontend-dev       Run standalone frontend dev server (no backend)"
	@echo ""
	@echo "═══════════════════════════════════════════════════════════════════"
	@echo " Go Tests"
	@echo "═══════════════════════════════════════════════════════════════════"
	@echo "  test               Run all Go tests"
	@echo "  test-short         Run Go tests in short mode"
	@echo "  test-unit          Run unit tests only (fast, -short flag)"
	@echo "  test-integration   Run integration tests only (-run=Integration)"
	@echo "  test-all           Run all tests with coverage"
	@echo "  test-race          Run tests with race detector"
	@echo ""
	@echo "  test-package       Run tests for specific package(s)"
	@echo "                       make test-package database"
	@echo "                       make test-package database handlers"
	@echo "                       make test-package indexer TESTARGS=\"-run=TestNew\""
	@echo ""
	@echo "  test-failures      Run tests, show only failures"
	@echo "                       make test-failures database"
	@echo ""
	@echo "  test-coverage      Run tests with coverage report"
	@echo "                       make test-coverage"
	@echo "                       make test-coverage database"
	@echo "  test-coverage-report  Display coverage summary (requires prior test-coverage)"
	@echo "  test-coverage-merge   Merge unit + integration coverage reports"
	@echo ""
	@echo "  test-bench              Run all benchmarks"
	@echo "  test-bench-performance  Run targeted performance benchmarks"
	@echo "  test-bench-large        Run large dataset benchmarks"
	@echo "  test-performance        Run performance test suite"
	@echo "  test-clean              Clean test artifacts and cache"
	@echo ""
	@echo "═══════════════════════════════════════════════════════════════════"
	@echo " Go Lint"
	@echo "═══════════════════════════════════════════════════════════════════"
	@echo "  fmt                Format Go and frontend code"
	@echo "  gofmt              Format Go code"
	@echo "  lint               Lint Go code"
	@echo "  lint-fix           Fix Go lint issues"
	@echo ""
	@echo "═══════════════════════════════════════════════════════════════════"
	@echo " Frontend — Lint & Format"
	@echo "═══════════════════════════════════════════════════════════════════"
	@echo "  frontend-install       Install npm dependencies"
	@echo "  frontend-lint          Lint JS and CSS"
	@echo "  frontend-lint-js       Lint JavaScript only"
	@echo "  frontend-lint-css      Lint CSS only"
	@echo "  frontend-lint-fix      Fix JS and CSS lint issues"
	@echo "  frontend-lint-css-fix  Fix CSS lint issues only"
	@echo "  frontend-format        Format frontend code (Prettier)"
	@echo "  frontend-format-check  Check frontend formatting"
	@echo "  frontend-check         Run all frontend static checks"
	@echo ""
	@echo "═══════════════════════════════════════════════════════════════════"
	@echo " Frontend — Tests"
	@echo "═══════════════════════════════════════════════════════════════════"
	@echo "  frontend-test                Run all frontend tests (requires backend)"
	@echo "  frontend-test-unit           Run unit tests (no backend required)"
	@echo "  frontend-test-integration    Run integration tests (requires backend)"
	@echo "  frontend-test-integration-auto  Run integration tests with ephemeral server"
	@echo "  frontend-test-unit-coverage  Run unit tests with coverage"
	@echo "  frontend-test-unit-watch     Run unit tests in watch mode"
	@echo "  frontend-test-unit-ui        Run unit tests with interactive UI"
	@echo ""
	@echo "  frontend-test-file      Run specific test file(s)"
	@echo "                            make frontend-test-file favorites"
	@echo "                            make frontend-test-file favorites gallery"
	@echo ""
	@echo "  frontend-test-coverage  Run tests with coverage"
	@echo "                            make frontend-test-coverage"
	@echo "                            make frontend-test-coverage favorites"
	@echo ""
	@echo "═══════════════════════════════════════════════════════════════════"
	@echo " Frontend — E2E Tests"
	@echo "═══════════════════════════════════════════════════════════════════"
	@echo "  frontend-test-e2e           Run all E2E tests (requires backend)"
	@echo "  frontend-test-e2e-auto      Run E2E tests with ephemeral server"
	@echo "  frontend-test-e2e-smoke     Run stable Chromium E2E smoke suite"
	@echo "  frontend-test-e2e-smoke-auto Run smoke suite with ephemeral server"
	@echo "  frontend-test-e2e-runtime-smoke Run Docker-backed autotagger smoke suite"
	@echo "  frontend-test-e2e-runtime-smoke-auto Run Docker-backed autotagger smoke suite with ephemeral Docker server"
	@echo "  frontend-test-e2e-performance Run non-soak Playwright performance suite"
	@echo "  frontend-test-e2e-performance-auto Run performance suite with ephemeral server"
	@echo "  frontend-test-e2e-performance-smoke Run the fast baseline performance suite"
	@echo "  frontend-test-e2e-performance-smoke-auto Run the fast performance smoke suite with ephemeral server"
	@echo "  frontend-test-e2e-performance-soak Run long-running soak performance tests"
	@echo "  frontend-test-e2e-performance-soak-auto Run long-running soak tests with ephemeral server"
	@echo "  frontend-test-e2e-headed    Run E2E tests with visible browser"
	@echo "  frontend-test-e2e-ui        Run E2E tests with interactive Playwright UI"
	@echo "  frontend-test-e2e-debug     Run E2E tests in debug mode"
	@echo "  frontend-test-e2e-coverage  Generate E2E test coverage report"
	@echo "  frontend-test-e2e-report    View E2E test HTML report"
	@echo ""
	@echo "  frontend-test-e2e-module    Run E2E tests by module/tag"
	@echo "                                make frontend-test-e2e-module search"
	@echo "                                make frontend-test-e2e-module gallery settings"
	@echo "                              Tags: @auth @core @session @gallery @lightbox"
	@echo "                                    @video @search @settings @playlist @tags"
	@echo "                                    @favorites @keyboard @mobile @touch"
	@echo ""
	@echo "  frontend-test-e2e-category  Run E2E tests by category (directory)"
	@echo "                                make frontend-test-e2e-category core"
	@echo "                                make frontend-test-e2e-category features ui"
	@echo "                              Categories: core, features, ui, workflows"
	@echo ""
	@echo "  frontend-test-e2e-file      Run specific E2E spec file(s)"
	@echo "                                make frontend-test-e2e-file auth"
	@echo "                                make frontend-test-e2e-file gallery search"
	@echo "  frontend-test-e2e-file-auto Run specific E2E spec file(s) with ephemeral server"
	@echo "                                make frontend-test-e2e-file-auto settings"
	@echo ""
	@echo "═══════════════════════════════════════════════════════════════════"
	@echo " Combined Targets"
	@echo "═══════════════════════════════════════════════════════════════════"
	@echo "  lint-all           Lint Go and frontend code"
	@echo "  lint-fix-all       Fix all lint issues (Go + frontend)"
	@echo "  format-all         Format all code (frontend)"
	@echo "  check-all          Run all checks (Go lint + frontend checks)"
	@echo ""
	@echo "═══════════════════════════════════════════════════════════════════"
	@echo " PR Checks"
	@echo "═══════════════════════════════════════════════════════════════════"
	@echo "  pr-check           Run non-mutating checks for changed files only (vs $(PR_BASE))"
	@echo "                       make pr-check"
	@echo "                       make pr-check PR_BASE=develop"
	@echo "  pr-check-fix       Run pr-check, but use Go lint autofix before tests"
	@echo "                       make pr-check-fix"
	@echo "                       make pr-check-fix FORCE=1"
	@echo "  pr-check-all       Run all checks regardless of changes"
	@echo ""
	@echo "═══════════════════════════════════════════════════════════════════"
	@echo " Clean"
	@echo "═══════════════════════════════════════════════════════════════════"
	@echo "  clean              Remove build artifacts and logs"
	@echo "  clean-all          Remove all artifacts including node_modules"
	@echo ""
	@echo "═══════════════════════════════════════════════════════════════════"
	@echo " Docker"
	@echo "═══════════════════════════════════════════════════════════════════"
	@echo "  docker-build       Build Docker image"
	@echo "  docker-build-dev   Build Docker image for development"
	@echo "  docker-run         Run Docker container"
	@echo ""
	@echo "═══════════════════════════════════════════════════════════════════"
	@echo " Other"
	@echo "═══════════════════════════════════════════════════════════════════"
	@echo "  icons              Regenerate PWA icons"
	@echo "  docs-serve         Serve documentation locally (port 8000)"
	@echo "  docs-build         Build documentation site"
	@echo "  docs-deploy        Deploy documentation to GitHub Pages"
	@echo "  generate-sample-media  Generate varied sample media for testing (offline)"
	@echo "  test-sample-media      Test the sample media generator"
	@echo "  setup              Install all development dependencies"
	@echo "  help               Show this help message"

# =============================================================================
# Catch-all target for positional arguments
# =============================================================================
# This allows targets like test-package, frontend-test-file, etc. to accept
# positional arguments (e.g., "make test-package database handlers").
# Make will attempt to "build" each positional arg as a target; this catch-all
# silently succeeds so that the parent target can process them as arguments.
%:
	@:
