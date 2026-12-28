.DEFAULT_GOAL := help

NPM ?= npm
NODE ?= node
GO ?= go
DOCKER ?= docker
DOCKER_BUILD ?= $(DOCKER) build
DOCKER_BUILD_ARGS ?=
DOCKER_IMAGE ?= kano-navi:ci
GOVULNCHECK_VERSION ?= v1.8.0
GOLANGCI_LINT_VERSION ?= v2.14.0
ACTIONLINT_VERSION ?= v1.7.12
GO_BINARY ?= backend/bin/kano-go$(if $(filter Windows_NT,$(OS)),.exe,)
RACE_SHARD ?= 1/1
RACE_EVENTS ?=
RACE_RUN ?=
# package.json owns the version; Go builds receive it at link time.
APP_VERSION = $(shell $(NODE) -p "require('./package.json').version")
GO_LDFLAGS = -X github.com/yexca/kano-navi/backend/internal/buildinfo.Version=$(APP_VERSION)

.PHONY: help node-check install dev dev-client dev-server build preview start seed sync go-check go-format-check go-build-check go-container-check go-test
.PHONY: go-build go-start go-docker-build go-lint go-vet go-race actionlint
.PHONY: backend-race-shard backend-race-durations go-test-shard-test
.PHONY: format format-check frontend-lint typecheck docs-check check-docs test-doc-links sensitive-check check-sensitive privacy-check test-sensitive test-frontend
.PHONY: pattern-check pattern-baseline test-patterns
.PHONY: audit npm-audit npm-audit-production npm-audit-signatures go-audit
.PHONY: smoke docker-build production-smoke ci-fast ci-style ci-backend ci-backend-static ci-backend-race ci-frontend check ci-local ci
.PHONY: ci-plan ci-results test-ci-plan

help:
	@$(NODE) scripts/make-help.ts

# The Node version package.json requires; every Node-based target below
# depends on it through install or the ci-* targets.
node-check:
	@$(NODE) scripts/check-node.ts

install: node-check
	$(NPM) ci

dev:
	$(NPM) run dev

dev-client:
	$(NPM) run dev:client

dev-server:
	$(NPM) run dev:server

build:
	$(NPM) run build

preview:
	$(NPM) run preview

# The Go binary owns the whole site: it reads .env, data/ and dist/ from the
# repository root. Run `make build` first so dist/ exists.
start: go-build
	$(GO_BINARY) serve

seed: go-build
	$(GO_BINARY) seed

sync: go-build
	$(GO_BINARY) sync

# Formatting, the CGO-free contracts and platform builds, then the service
# container; GitHub Actions runs the last two as separate jobs.
go-check:
	$(NODE) scripts/go-check.mjs

# gofmt over LF copies, so a CRLF checkout reports only real differences.
go-format-check:
	$(NODE) scripts/go-check.mjs format

go-build-check:
	$(NODE) scripts/go-check.mjs builds

go-container-check:
	$(NODE) scripts/go-check.mjs container

go-test:
	$(GO) -C backend test ./...
	$(GO) -C backend vet ./...

# Static analysis uses the linters listed in scripts/golangci-lint.yml.
go-lint:
	$(GO) -C backend run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION) run --config=../scripts/golangci-lint.yml --color=never ./...

go-vet:
	$(GO) -C backend vet ./...

# The race detector needs cgo and a C compiler.
go-race:
	$(GO) -C backend test -race -timeout=20m ./...

# Runs one deterministic slice of the race suite. CI sets RACE_SHARD and
# RACE_EVENTS; the default keeps the whole suite available for local use.
backend-race-shard: export GO_TEST_JSON := $(if $(RACE_EVENTS),$(abspath $(RACE_EVENTS)))
backend-race-shard:
	cd backend && $(NODE) ../scripts/go-test-shard.mjs $(RACE_SHARD) -race -timeout=20m

# Records race-detector timings from the artifacts of a successful CI run so
# future slices balance around the tests that actually take the longest.
backend-race-durations:
	$(NODE) scripts/go-test-shard.mjs record "$(RACE_RUN)" scripts/go-test-durations.json

go-build:
	$(GO) -C backend build -trimpath -ldflags "$(GO_LDFLAGS)" -o $(patsubst backend/%,%,$(GO_BINARY)) ./cmd/kano-go

go-start: start

go-docker-build: docker-build

format:
	$(NPM) run format

format-check:
	$(NPM) run format:check

# React hook, JSX and accessibility rules listed in .oxlintrc.json, over the
# frontend, the scripts and the tests.
frontend-lint:
	$(NPM) run lint

typecheck:
	$(NPM) run typecheck

# Shell snippets are also checked wherever shellcheck is installed.
actionlint:
	$(GO) run github.com/rhysd/actionlint/cmd/actionlint@$(ACTIONLINT_VERSION)

docs-check:
	$(NPM) run docs:check-links

check-docs: docs-check

test-doc-links:
	$(NPM) run test:doc-links

sensitive-check:
	$(NPM) run check-sensitive

check-sensitive privacy-check: sensitive-check

test-sensitive:
	$(NPM) run test:sensitive

# The pattern ratchet: request owners and file sizes against
# scripts/pattern-baseline.json. pattern-baseline only lowers recorded counts.
pattern-check:
	$(NPM) run check-patterns

pattern-baseline:
	$(NPM) run check-patterns -- --update-baseline

test-patterns:
	$(NPM) run test:patterns

test-frontend:
	$(NPM) run test:frontend

# GitHub Actions planning: CI_TIER and CI_BASE_SHA select the jobs, and
# CI_PLAN with CI_RESULTS hold the Gate's inputs.
ci-plan:
	$(NODE) scripts/ci-plan.ts plan

ci-results:
	$(NODE) scripts/ci-plan.ts check

test-ci-plan:
	$(NODE) --test scripts/ci-plan.test.ts

smoke:
	$(NODE) scripts/smoke.ts

# Advisory checks query live databases, so they stay outside check and ci.
audit: npm-audit-production npm-audit npm-audit-signatures go-audit

npm-audit-production:
	$(NPM) audit --omit=dev

npm-audit:
	$(NPM) audit

# Verifies registry signatures and provenance of the installed packages.
npm-audit-signatures:
	$(NPM) audit signatures

go-audit:
	$(GO) -C backend run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

docker-build:
	$(DOCKER_BUILD) $(DOCKER_BUILD_ARGS) -f docker/Dockerfile -t $(DOCKER_IMAGE) .

production-smoke:
	$(NODE) scripts/production-smoke.ts $(DOCKER_IMAGE)

# Fast local feedback for ordinary edits. It uses the installed toolchain and
# never installs dependencies, runs tests, starts Docker, or contacts sources.
ci-fast: node-check format-check frontend-lint go-format-check docs-check sensitive-check pattern-check

# Narrow checks use the existing locked installation and never fetch source data.
ci-style: node-check format-check frontend-lint go-format-check docs-check actionlint test-sensitive test-patterns test-doc-links test-ci-plan go-test-shard-test sensitive-check pattern-check

ci-backend: ci-backend-static ci-backend-race

ci-backend-static: go-lint go-vet
ci-backend-race: go-race

go-test-shard-test:
	$(NODE) --test scripts/go-test-shard.test.mjs

# The build type-checks the frontend, the maintenance scripts and the tests.
ci-frontend: node-check build test-frontend

check: ci-style ci-backend ci-frontend smoke

# The recursive calls enforce build-before-smoke even when make uses -j.
ci-local: check
	$(MAKE) go-check
	$(MAKE) docker-build
	$(MAKE) production-smoke

# Installation completes before any checks start, including parallel invocations.
# The fresh installation is verified against the registry signatures first.
ci: install
	$(MAKE) npm-audit-signatures
	$(MAKE) ci-local
