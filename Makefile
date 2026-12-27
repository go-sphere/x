GO ?= go
GOLANGCI_LINT ?= golangci-lint
NILAWAY ?= nilaway

export GOWORK := off

# Every directory is a module of its own. Narrow a run with MODULES="mq search".
MODULES ?= captcha conformance echox fiberx ginx hertzx mq reverseproxy scheduler search taskmanager

DIRECT_DEPS_TEMPLATE := {{if and (not .Main) (not .Indirect) (not .Replace)}}{{.Path}}{{end}}

# Resolve go-sphere modules straight from GitHub, bypassing the module proxy
# and its cached "@latest", which lags behind freshly pushed tags.
DIRECT_ORIGIN := GOPRIVATE=github.com/go-sphere/*

.DEFAULT_GOAL := check

.PHONY: deps-update tidy tidy-check fmt build test test-race lint check verify

deps-update:
	@set -eu; \
	for dir in $(MODULES); do \
		echo "==> updating $$dir"; \
		( cd "$$dir"; \
		  $(DIRECT_ORIGIN) $(GO) mod tidy; \
		  deps="$$($(DIRECT_ORIGIN) $(GO) list -m -f '$(DIRECT_DEPS_TEMPLATE)' all)"; \
		  if [ -n "$$deps" ]; then $(DIRECT_ORIGIN) $(GO) get -u $$deps; fi; \
		  $(DIRECT_ORIGIN) $(GO) mod tidy ); \
	done

tidy:
	@set -eu; \
	for dir in $(MODULES); do \
		echo "==> tidying $$dir"; \
		( cd "$$dir" && $(GO) mod tidy ); \
	done

tidy-check:
	@set -eu; \
	for dir in $(MODULES); do \
		echo "==> checking dependencies in $$dir"; \
		( cd "$$dir" && $(GO) mod tidy -diff ); \
	done

fmt:
	@set -eu; \
	for dir in $(MODULES); do \
		echo "==> formatting $$dir"; \
		( cd "$$dir" && $(GO) fmt ./... && \
		  $(GOLANGCI_LINT) fmt --no-config --enable gofmt --enable goimports ); \
	done

build:
	@set -eu; \
	for dir in $(MODULES); do \
		echo "==> building $$dir"; \
		( cd "$$dir" && $(GO) build ./... ); \
	done

test:
	@set -eu; \
	for dir in $(MODULES); do \
		echo "==> testing $$dir"; \
		( cd "$$dir" && $(GO) test ./... ); \
	done

test-race:
	@set -eu; \
	for dir in $(MODULES); do \
		echo "==> race testing $$dir"; \
		( cd "$$dir" && $(GO) test -race ./... ); \
	done

lint:
	@set -eu; \
	for dir in $(MODULES); do \
		echo "==> linting $$dir"; \
		( cd "$$dir"; \
		  $(GOLANGCI_LINT) fmt --no-config --enable gofmt --enable goimports --diff; \
		  $(GO) vet ./...; \
		  $(GOLANGCI_LINT) run --no-config; \
		  $(NILAWAY) -include-pkgs="$$($(GO) list -m)" -exclude-test-files ./... ); \
	done

check: tidy-check
	$(MAKE) lint
	$(MAKE) test

verify: check
	$(MAKE) test-race
