GO ?= go
GOLANGCI_LINT ?= golangci-lint
NILAWAY ?= nilaway

export GOWORK := off

DIRECT_DEPS_TEMPLATE := {{if and (not .Main) (not .Indirect) (not .Replace)}}{{.Path}}{{end}}

# Resolve go-sphere modules straight from GitHub, bypassing the module proxy
# and its cached "@latest", which lags behind freshly pushed tags.
DIRECT_ORIGIN := GOPRIVATE=github.com/go-sphere/*

.DEFAULT_GOAL := check

.PHONY: deps-update tidy tidy-check fmt build test lint check verify

deps-update:
	@$(DIRECT_ORIGIN) $(GO) mod tidy; \
	deps="$$($(DIRECT_ORIGIN) $(GO) list -m -f '$(DIRECT_DEPS_TEMPLATE)' all)"; \
	if [ -n "$$deps" ]; then $(DIRECT_ORIGIN) $(GO) get -u $$deps; fi
	$(DIRECT_ORIGIN) $(GO) mod tidy

tidy:
	$(GO) mod tidy

tidy-check:
	$(GO) mod tidy -diff

fmt:
	$(GO) fmt ./...
	$(GOLANGCI_LINT) fmt --no-config --enable gofmt --enable goimports

build:
	$(GO) build ./...

test:
	$(GO) test ./...

lint:
	$(GOLANGCI_LINT) fmt --no-config --enable gofmt --enable goimports --diff
	$(GO) vet ./...
	$(GOLANGCI_LINT) run --no-config
	$(NILAWAY) -include-pkgs="$$($(GO) list -m)" -exclude-test-files ./...

check: tidy-check
	$(MAKE) lint
	$(MAKE) test

verify: check
	$(GO) test -race ./...
