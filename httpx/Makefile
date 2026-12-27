GO ?= go

export GOWORK := off

# Sampling for the three statistical benchmark targets. 12 is the smallest
# count that kept every row under +/-15% on the reference machine; 6 produced
# occasional rows above +/-50%, which benchstat cannot tell from a real change.
# Override for a quick look (BENCH_COUNT=4) or to match a report (18).
BENCH_COUNT ?= 12
BENCH_TIME ?= 200ms

.DEFAULT_GOAL := help

.PHONY: bench-adapter bench-suite bench-native bench-network bench-report help

# Native versus httpx, without sockets/client allocations. Compare saved runs
# with golang.org/x/perf/cmd/benchstat; benchmarks/README.md documents the setup.
bench-adapter:
	$(GO) test -run '^$$' -bench '^BenchmarkAdapter$$' -benchmem -benchtime=$(BENCH_TIME) -count=$(BENCH_COUNT) -cpu=4 ./conformance

# The shared scenario table (httpxtest) per adapter, driven through each
# framework's own dispatcher via Suite.Dispatch. Same sampling as bench-adapter
# (BENCH_COUNT/BENCH_TIME) so the two are comparable.
bench-suite:
	$(GO) test -run '^$$' -bench '^BenchmarkHTTPXTestSuite$$' -benchmem -benchtime=$(BENCH_TIME) -count=$(BENCH_COUNT) -cpu=4 ./conformance

# The shared scenario table again, but each scenario paired with a hand-written
# implementation on the raw framework (no httpx at all), so the delta is the
# price of the abstraction on identical behavior.
bench-native:
	$(GO) test -run '^$$' -bench '^BenchmarkNativeVsHTTPX$$' -benchmem -benchtime=$(BENCH_TIME) -count=$(BENCH_COUNT) -cpu=4 ./conformance

# Requires Vegeta on PATH or in ~/go/bin. No load-test dependencies enter go.mod.
bench-network:
	python3 benchmarks/network.py

# Every table above in one session, from one compiled binary, rendered into
# benchmarks/BENCHMARK.md. This is the only way to get numbers that may be
# quoted next to each other: the individual targets above are for iterating on
# one table, and two of their runs are two different environments.
bench-report:
	python3 benchmarks/report.py --count $(BENCH_COUNT) --benchtime $(BENCH_TIME)

help:
	@printf '%s\n' \
	  'Checks run from the repository root: make check MODULES=httpx' \
	  '' \
	  'Targets:' \
	  '  bench-adapter   compare native and httpx allocations/latency' \
	  '  bench-suite     measure the shared scenario table per adapter' \
	  '  bench-native    pair each scenario against a no-httpx implementation' \
	  '  (these three take BENCH_COUNT=$(BENCH_COUNT) BENCH_TIME=$(BENCH_TIME))' \
	  '  bench-network   run fixed-rate Vegeta network comparison' \
	  '  bench-report    run every table in one session -> benchmarks/BENCHMARK.md'
