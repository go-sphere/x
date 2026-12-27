GO ?= go
GOLANGCI_LINT ?= golangci-lint
NILAWAY ?= nilaway

# Build against the versions in go.mod, not a surrounding go.work.
export GOWORK := off

# Every directory is a module of its own. Narrow a run with MODULES="mq search".
MODULES ?= captcha conformance echox fiberx ginx hertzx mq reverseproxy scheduler search taskmanager

.DEFAULT_GOAL := check

.PHONY: deps-update tidy tidy-check fmt build test test-race lint check verify

# Runs a command in every module and stops at the first failure.
define each
@set -e; for dir in $(MODULES); do \
	echo "==> $$dir: $@"; \
	(cd $$dir && $(1)); \
done
endef

# GOPRIVATE skips the module proxy, which lags behind freshly pushed tags.
deps-update: export GOPRIVATE := github.com/go-sphere/*
deps-update:
	$(call each,$(GO) mod tidy && $(GO) list -m -f '{{if not (or .Main .Indirect .Replace)}}{{.Path}}{{end}}' all | xargs -r $(GO) get -u && $(GO) mod tidy)

tidy:
	$(call each,$(GO) mod tidy)

# Changes nothing: fails if a go.mod or go.sum is not tidy.
tidy-check:
	$(call each,$(GO) mod tidy -diff)

fmt:
	$(call each,$(GOLANGCI_LINT) fmt --no-config --enable gofmt --enable goimports)

build:
	$(call each,$(GO) build ./...)

test:
	$(call each,$(GO) test ./...)

test-race:
	$(call each,$(GO) test -race ./...)

lint:
	$(call each,$(GOLANGCI_LINT) fmt --no-config --enable gofmt --enable goimports --diff && \
		$(GO) vet ./... && \
		$(GOLANGCI_LINT) run --no-config && \
		$(NILAWAY) -include-pkgs="$$($(GO) list -m)" -exclude-test-files ./...)

check: tidy-check lint test

verify: check test-race
