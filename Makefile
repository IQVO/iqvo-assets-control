# Makefile — iqvo-assets-control's local quality gate (instantiated from warehouse-harness-template).
#
# Every target below mirrors a sensor in .github/workflows/ci.yml, so the
# same feedback CI gives you post-push is available locally, pre-commit.
# This is the "keep quality left" idea from harness engineering: shift the
# sensors left so an agent (or a human) can self-correct before code leaves
# the machine.
#
GO                 ?= go
GOLANGCI_LINT      ?= golangci-lint
GOLANGCI_VERSION   := v2.14.0
GREMLINS           ?= gremlins
GREMLINS_VERSION   := v0.6.0
GOVULNCHECK        ?= govulncheck

COVERAGE_OUT       := coverage.out
COVERAGE_PKGS      := ./internal/domain/...,./internal/application/...
COVERAGE_THRESHOLD := 90

# The mutation subset every PR runs — the `mutation-fast` CI check runs one matrix leg per package of this list, or
# one leg per file group for a package split in .gremlins-groups.json (fleet: 3 groups), each gated on its own (its
# plan job reads the legs with `make -s print-mutation-legs`, each leg runs `make mutation-pkg PKG=<pkg> GROUP=<n>`),
# so this list plus that file is the single source of truth. Thresholds/workers/timeout live in .gremlins.yaml. It holds every class-A
# (stateful aggregate) domain package, the landscape derivation and the fleet read model (PBT.md
# "Model-based coverage"); each one is measured in MUTATION.md before it is added.
MUTATION_FAST_PKGS := ./internal/domain/landscape ./internal/domain/snapshot ./internal/domain/fleet
# The exhaustive scheduled run — kept in sync with the `mutation` CI job.
MUTATION_FULL_PKG  := ./internal/domain

.DEFAULT_GOAL := help

.PHONY: help build vet fmt fmt-check lint test coverage integration bdd arch-test mutation mutation-pkg print-mutation-pkgs print-mutation-legs mutation-groups-check mutation-full vuln check check-all

help:
	@echo "iqvo-assets-control — local quality gate (targets mirror .github/workflows/ci.yml)"
	@echo ""
	@echo "  help           Print this list of targets (default target)"
	@echo "  build          go build ./..."
	@echo "  vet            go vet ./..."
	@echo "  fmt            gofmt -w . — format the tree in place"
	@echo "  fmt-check      Fail if gofmt -l . is non-empty (the CI-style check)"
	@echo "  lint           golangci-lint run ./... (pinned $(GOLANGCI_VERSION) in CI)"
	@echo "  test           go test ./... -race — unit + httptest + bdd, no DB needed"
	@echo "  coverage       CI coverage command + the $(COVERAGE_THRESHOLD)% gate"
	@echo "  integration    go test -tags=integration ./... -race -count=1"
	@echo "                 (testcontainers boots its own Postgres/Kafka; needs only Docker; not in check)"
	@echo "  bdd            go test ./... -run TestFeatures -v — godog/Gherkin acceptance"
	@echo "  arch-test      go test ./internal/architecture/... -v — hexagonal fitness"
	@echo "  mutation       gremlins on every mutation-fast leg (each of $(MUTATION_FAST_PKGS), fleet by file group) — the blocking PR subset"
	@echo "  mutation-pkg   gremlins on one package, or one file group: make mutation-pkg PKG=./internal/domain/fleet GROUP=2 (one mutation-fast CI leg)"
	@echo "  mutation-groups-check  every fleet source file in exactly one group, and (gremlins dry runs) the groups' mutants disjoint with the package as union"
	@echo "  mutation-full  gremlins on $(MUTATION_FULL_PKG) — the exhaustive scheduled run"
	@echo "  vuln           govulncheck ./... — supply-chain / stdlib CVE sensor"
	@echo "  prop           property tests (rapid) at 1000 checks per property"
	@echo "  fuzz-smoke     every Fuzz* target for $(FUZZTIME) each (CI prop-fuzz job; not in check)"
	@echo ""
	@echo "  check          FAST pre-commit bundle: fmt-check vet build lint test"
	@echo "  check-all      check + coverage arch-test bdd — run this before pushing"

build:
	$(GO) build ./...

vet:
	$(GO) vet ./...

fmt:
	gofmt -w .

fmt-check:
	@files=$$(gofmt -l .); \
	if [ -n "$$files" ]; then \
		echo "gofmt: the following files are not formatted:"; \
		echo "$$files" | sed 's/^/  /'; \
		echo "run 'make fmt' to fix them"; \
		exit 1; \
	fi; \
	echo "gofmt: clean"

lint:
	@if ! command -v $(GOLANGCI_LINT) >/dev/null 2>&1; then \
		echo "golangci-lint is not installed (or not on PATH)."; \
		echo "Install the exact version CI pins:"; \
		echo "  go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_VERSION)"; \
		exit 1; \
	fi
	$(GOLANGCI_LINT) run ./...

test:
	$(GO) test ./... -race

# The ONLY definition of the coverage scope and gate: the CI `test` job runs
# `make coverage` (gap 16d), and repo_lint R11 fails any workflow that runs
# `go test -coverpkg=...` itself, so the package set cannot drift again.
coverage:
	$(GO) test ./... -race -coverprofile=$(COVERAGE_OUT) -coverpkg=$(COVERAGE_PKGS)
	@COVERAGE=$$($(GO) tool cover -func=$(COVERAGE_OUT) | awk '/^total:/ {print $$3}' | tr -d '%'); \
	echo "Coverage: $${COVERAGE}% (gate: $(COVERAGE_THRESHOLD)%, scope: $(COVERAGE_PKGS))"; \
	if [ -n "$$GITHUB_STEP_SUMMARY" ]; then \
		echo "### Coverage: $${COVERAGE}% (gate: $(COVERAGE_THRESHOLD)%, scope: \`$(COVERAGE_PKGS)\`)" >> "$$GITHUB_STEP_SUMMARY"; \
	fi; \
	if awk -v c="$$COVERAGE" -v t="$(COVERAGE_THRESHOLD)" 'BEGIN { exit !(c < t) }'; then \
		echo "::error::coverage $${COVERAGE}% is below the $(COVERAGE_THRESHOLD)% gate"; \
		exit 1; \
	fi

# Needs only Docker: every integration test boots its own Postgres/Kafka via
# testcontainers (no DATABASE_URL, no docker compose, no t.Skip gate --
# TestPostgresIntegrationTestsUseTestcontainers enforces it).
# Deliberately NOT part of `check` / `check-all`.
integration:
	$(GO) test -tags=integration ./... -race -count=1

bdd:
	$(GO) test ./... -run TestFeatures -v

arch-test:
	$(GO) test ./internal/architecture/... -v

# Every leg of the `mutation-fast` CI matrix in turn: whole packages, and the file groups of a package split in
# .gremlins-groups.json (together they mutate exactly the whole package; each group passes the gate on its own).
mutation:
	@python3 scripts/mutation_groups.py legs --lines $(MUTATION_FAST_PKGS) > /dev/null
	@python3 scripts/mutation_groups.py legs --lines $(MUTATION_FAST_PKGS) | while read -r p g; do \
		$(MAKE) --no-print-directory mutation-pkg PKG="$$p" GROUP="$$g" < /dev/null || exit 1; \
	done

# One leg of the `mutation-fast` CI matrix: a whole package (no GROUP; a split package then runs whole, as before the
# split), or one file group of it (GROUP=<n>: --exclude-files drops every file of the other groups).
mutation-pkg:
	@if [ -z "$(PKG)" ]; then echo "usage: make mutation-pkg PKG=./internal/domain/<pkg> [GROUP=<n>]"; exit 2; fi
	@if ! command -v $(GREMLINS) >/dev/null 2>&1; then \
		echo "gremlins is not installed (or not on PATH)."; \
		echo "Install the exact version CI pins:"; \
		echo "  go install github.com/go-gremlins/gremlins/cmd/gremlins@$(GREMLINS_VERSION)"; \
		exit 1; \
	fi
	@if [ -z "$(GROUP)" ]; then \
		echo "== gremlins unleash $(PKG)"; \
		$(GREMLINS) unleash "$(PKG)"; \
	else \
		re=$$(python3 scripts/mutation_groups.py exclude "$(PKG)" "$(GROUP)") || exit 1; \
		echo "== gremlins unleash $(PKG), file group $(GROUP) (--exclude-files: the other groups)"; \
		$(GREMLINS) unleash "$(PKG)" --exclude-files "$$re"; \
	fi

# MUTATION_FAST_PKGS as a JSON array.
print-mutation-pkgs:
	@python3 -c 'import json, sys; print(json.dumps(sys.argv[1:]))' $(MUTATION_FAST_PKGS)

# The mutation-fast legs as a JSON array of {pkg, group, name}: the `mutation-fast-plan` CI job turns it into the
# matrix, so the legs cannot drift from MUTATION_FAST_PKGS and .gremlins-groups.json.
print-mutation-legs:
	@python3 scripts/mutation_groups.py legs $(MUTATION_FAST_PKGS)

# The partition guard: every non-test .go file of a split package in exactly one group (the plan job runs this part),
# then gremlins dry runs proving the groups' mutant sets are disjoint and add up to the whole package.
mutation-groups-check:
	python3 scripts/mutation_groups.py check --dry-run $(MUTATION_FAST_PKGS)

mutation-full:
	@if ! command -v $(GREMLINS) >/dev/null 2>&1; then \
		echo "gremlins is not installed (or not on PATH)."; \
		echo "Install the exact version CI pins:"; \
		echo "  go install github.com/go-gremlins/gremlins/cmd/gremlins@$(GREMLINS_VERSION)"; \
		exit 1; \
	fi
	$(GREMLINS) unleash $(MUTATION_FULL_PKG) --workers 1 --timeout-coefficient 30

vuln:
	@if ! command -v $(GOVULNCHECK) >/dev/null 2>&1; then \
		echo "govulncheck is not installed (or not on PATH)."; \
		echo "Install it with:"; \
		echo "  go install golang.org/x/vuln/cmd/govulncheck@v1.10.0"; \
		exit 1; \
	fi
	$(GOVULNCHECK) ./...

# The fast self-correction loop: run this after every change, before committing.
# --- property-based and fuzz tests (harness-template v4, fleet rule property-and-fuzz-testing) ---------
# Property tests use pgregory.net/rapid (`rapid.Check`, `rapid.T.Repeat`); fuzz tests are native Go `Fuzz*`.
# Both already run under `make test` (rapid at its default 100 checks, fuzz targets on their committed seed
# corpus), so these two targets only turn the volume up.
FUZZTIME ?= 10s
prop: ## property tests at 1000 checks per property (only the packages that import rapid)
	GO=$(GO) ./scripts/prop.sh 1000

fuzz-smoke: ## every Fuzz* target for $(FUZZTIME) each (the CI prop-fuzz job and the nightly run this)
	GO=$(GO) ./scripts/fuzz-smoke.sh $(FUZZTIME)

check: fmt-check vet build lint test

# The fuller gate a human runs before pushing. Still excludes `integration`
# (needs a DB) and `mutation` (slow).
check-all: check coverage arch-test bdd

# --- agent harness (harness-template v3) -----------------------------------
.PHONY: check-fast guide-lint harness-test
# Fast local gate used by the agent Stop hook: format, vet, fitness tests, and the tests of
# the packages changed vs HEAD. The full gate stays `make check` / `make check-all`.
check-fast: fmt-check vet arch-test
	@pkgs="$$(python3 scripts/harness/hook.py changed-pkgs)"; \
	if [ -n "$$pkgs" ]; then go test $$pkgs; else echo "check-fast: no changed Go packages"; fi

guide-lint: ## lint agent guides: skills load, references resolve, context budget
	python3 scripts/harness/guide_lint.py

harness-test: ## unit-test the agent hooks (pre/post/stop)
	python3 scripts/harness/test_hook.py
	python3 scripts/harness/test_red_issue.py
	python3 scripts/test_mutation_groups.py
