# Developer shortcuts. The lint tools are pinned in the go.mod tool block and
# run through `go tool`, so no separate install step is needed.

GOLANGCI_LINT := go tool golangci-lint
PYTHON ?= python3
PACKAGES ?=
GO_TEST_FLAGS ?=
TEST_TIMEOUT ?= 5m
FUZZ_TIME ?= 10s
BASE ?= origin/main
CHECK_MODE ?= unit
VERSION ?=
BINARY ?=
# go.work joins kc and the nested tui module, but `./...` at the root stops at
# tui/go.mod, so the defaults name both (docs/adr/0431-tui-module.md).
ALL_PACKAGES = ./... ./tui/...
TEST_PACKAGES = $(if $(PACKAGES),$(PACKAGES),$(ALL_PACKAGES))
RACE_PACKAGES = $(if $(PACKAGES),$(PACKAGES),./internal/cluster ./internal/tablecache ./internal/logmux ./internal/logresume ./internal/ui/... ./tui/...)
TUI_PACKAGES = $(if $(PACKAGES),$(PACKAGES),./internal/ui/... ./tui/...)

.PHONY: all build test test-unit test-integration test-race test-tui test-headless test-fuzz test-changed test-plan check-agents check-tui check-drift check-tui-released check-modules release-check check-buildinfo tui-release-check vet lint lint-golangci lint-nolintguard lint-fix

all: build test lint check-agents

build:
	go build $(ALL_PACKAGES)

vet:
	go vet $(ALL_PACKAGES)

# Keep the complete check explicit: unavailable envtest must not look green.
test: test-integration

test-unit:
	KC_REQUIRE_ENVTEST= KC_SKIP_ENVTEST=1 go test -timeout $(TEST_TIMEOUT) $(GO_TEST_FLAGS) $(TEST_PACKAGES)

test-integration:
	KC_SKIP_ENVTEST= KC_REQUIRE_ENVTEST=1 go test -timeout $(TEST_TIMEOUT) $(GO_TEST_FLAGS) $(TEST_PACKAGES)

# These packages own caches, stream lifetimes and shared UI state. The regular
# integration job covers real API semantics; this pass focuses on Go races.
test-race:
	KC_REQUIRE_ENVTEST= KC_SKIP_ENVTEST=1 go test -race -timeout $(TEST_TIMEOUT) $(GO_TEST_FLAGS) $(RACE_PACKAGES)

test-tui:
	KC_REQUIRE_ENVTEST= KC_SKIP_ENVTEST=1 go test -timeout $(TEST_TIMEOUT) $(GO_TEST_FLAGS) $(TUI_PACKAGES)

# Build once outside the isolated child's home; the harness supplies its own
# envtest kubeconfig, waits for visible states and checks the real exit status.
test-headless:
	@set -eu; \
	headless_dir=$$(mktemp -d); \
	trap 'rm -rf "$$headless_dir"' EXIT; \
	go build -o "$$headless_dir/kc" ./cmd/kc; \
	go build -o "$$headless_dir/bubbleheadless" ./tui/cmd/bubbleheadless; \
	KC_HEADLESS=1 KC_HEADLESS_KC_BINARY="$$headless_dir/kc" \
		KC_HEADLESS_DRIVER_BINARY="$$headless_dir/bubbleheadless" \
		KC_SKIP_ENVTEST= KC_REQUIRE_ENVTEST=1 \
		go test -count=1 -timeout $(TEST_TIMEOUT) $(GO_TEST_FLAGS) ./internal/testing/headless

test-fuzz:
	KC_REQUIRE_ENVTEST= KC_SKIP_ENVTEST=1 go test -run '^$$' -fuzz '^FuzzFormatted$$' -fuzztime $(FUZZ_TIME) -timeout $(TEST_TIMEOUT) ./internal/logview

test-plan:
	PYTHONDONTWRITEBYTECODE=1 $(PYTHON) scripts/test-changed.py --plan --base $(BASE) --mode $(CHECK_MODE)

test-changed:
	PYTHONDONTWRITEBYTECODE=1 $(PYTHON) scripts/test-changed.py --base $(BASE) --mode $(CHECK_MODE) --timeout $(TEST_TIMEOUT)

check-agents:
	PYTHONDONTWRITEBYTECODE=1 $(PYTHON) scripts/check-agents.py
	PYTHONDONTWRITEBYTECODE=1 $(PYTHON) -m unittest discover -s scripts/tests -p 'test_*.py'

# The tui module as a program outside this repository gets it: without the
# workspace, so only tui's own go.mod and minimum versions count. The module
# zip holds only tui/, so tui keeps copies of LICENSE and NOTICE, which must
# not drift from the repository's.
check-tui:
	@cmp LICENSE tui/LICENSE || { echo "tui/LICENSE differs from LICENSE; copy it again" >&2; exit 1; }
	@cmp NOTICE tui/NOTICE || { echo "tui/NOTICE differs from NOTICE; copy it again" >&2; exit 1; }
	cd tui && GOWORK=off go mod tidy -diff
	cd tui && GOWORK=off go build ./...
	cd tui && GOWORK=off go vet ./...
	cd tui && KC_REQUIRE_ENVTEST= KC_SKIP_ENVTEST=1 GOWORK=off go test -timeout $(TEST_TIMEOUT) $(GO_TEST_FLAGS) ./...

# kc against the tui version its go.mod requires. Between a tui change and the
# next tui tag this may fail; CI reports that as a warning only.
check-drift:
	GOWORK=off go build ./...

# The tui files kc builds with are those of the tui tag kc requires. A tui
# fix that adds no API passes check-drift, yet a kc release would not have
# it until tui is tagged and kc's requirement bumped.
check-tui-released:
	PYTHONDONTWRITEBYTECODE=1 $(PYTHON) scripts/tui-unreleased.py

check-modules: check-tui check-drift

# What a kc release needs: kc's go.mod alone builds and tests it, as for
# `go install github.com/stokaro/kc/cmd/kc@<tag>`.
release-check:
	GOWORK=off go mod tidy -diff
	GOWORK=off go build ./...
	GOWORK=off $(MAKE) test-unit PACKAGES=./...

# A kc binary for release names the version of each dependency. "(devel)"
# means the workspace supplied the module, "=>" a replace directive.
# GoReleaser runs this after each build, before anything is published.
check-buildinfo:
	@test -n "$(BINARY)" || { echo "usage: make check-buildinfo BINARY=path/to/kc" >&2; exit 2; }
	@go version -m "$(BINARY)" | awk -v binary="$(BINARY)" ' \
		$$1 == "mod" { mod = 1 } \
		$$1 == "dep" { deps++; dep = $$2 } \
		$$1 == "dep" && $$3 == "(devel)" { print binary ": no version for " $$2 " (built in the workspace?)"; bad = 1 } \
		$$1 == "=>" { print binary ": " dep " is replaced by " $$2; bad = 1 } \
		END { if (!mod) { print binary ": no build information"; bad = 1 } \
			if (!bad) print binary ": " deps " dependencies, each with a version"; exit bad }'

# The checks of the "Tag tui" workflow, for a version such as v0.1.0. Run it on
# the main commit to be tagged, after `git fetch origin`.
tui-release-check:
	@test -n "$(VERSION)" || { echo "usage: make tui-release-check VERSION=v0.X.Y" >&2; exit 2; }
	PYTHONDONTWRITEBYTECODE=1 $(PYTHON) scripts/tui-release.py check $(VERSION)
	PYTHONDONTWRITEBYTECODE=1 $(PYTHON) scripts/tui-release.py ci "$$(git rev-parse HEAD)"
	$(MAKE) check-tui
	PYTHONDONTWRITEBYTECODE=1 $(PYTHON) scripts/tui-release.py api $(VERSION)

lint: lint-nolintguard lint-golangci

# Every //nolint, #nosec, //gosec: and //revive: directive must name what it
# silences and say why. nolintguard is not a golangci-lint plugin, so it runs
# through go vet's analyzer driver. It reads the whole tree, not only new code.
lint-nolintguard:
	@echo "Running nolintguard..."
	@nolintguard="$$(go tool -n nolintguard)" && \
		go vet -vettool="$$nolintguard" -require-justification $(ALL_PACKAGES)

lint-golangci:
	@echo "Running golangci-lint..."
	$(GOLANGCI_LINT) run $(ALL_PACKAGES)

# Applies the automatic fixes golangci-lint offers, then lints.
lint-fix:
	$(GOLANGCI_LINT) run --fix $(ALL_PACKAGES)
	$(MAKE) lint
