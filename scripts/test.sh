#!/usr/bin/env bash
# Runs every non-e2e test step side by side, adds e2e once race has ended, then
# prints one line per step and the failing steps with their `gx brief` reports.
#
# Usage: [GX_TEST_CPUS=<n>] scripts/test.sh
#
# GX_TEST_CPUS is the CPU budget of the Go steps (see brief/gotest.go). It
# defaults to half the cores (all of them on a machine with 4 cores or fewer).
# On 12 cores the defaults aim to keep the whole run within about 8 cores. This
# is no hard cap: child processes (git, fixture servers) are not counted.
#
# The steps are separate processes, each with its own output file:
#   race    the PTY-runner packages under -race (a vt emulator shared with a
#           background goroutine)
#   go      every other package except ./server/...
#   server  ./server/... (server and its subpackages)
#   web     make web-test (install, tsc, vitest with 1 worker)
#   e2e     make web-e2e-run (Playwright), started when race ends; only with
#           GX_TEST_E2E=1, which `gx check --full` sets. That run first builds
#           webui/dist once (make web-build) before every step. `make test` (CI)
#           leaves it off: CI runs web-e2e as its own job.
#   burst   the 240-process burst test, alone: it starts after every step above
#           has ended, because its processes count against their process limit.
#           The go step skips it.
#
# -timeout=10m per package: CI runners' lower core counts give
# concurrency-sensitive tests more room to run long. -count=1 keeps the test
# cache out of the timings.
set -euo pipefail

cd "$(dirname "$0")/.."

# A commit's detached auto maintenance can outlive a test and break its
# t.TempDir cleanup. Repos made by testutil carry the setting in their config;
# this covers packages that make repos with their own `git init`.
export GIT_CONFIG_COUNT=1
export GIT_CONFIG_KEY_0=maintenance.auto
export GIT_CONFIG_VALUE_0=false

module=github.com/elentok/gx
race_pkgs=(
	./agentrunner/screen
	./agentrunner/claudeui
	./nativerunner
	./nativerunner/holder
	./claudedoctor
)

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# Build gx from the checkout: CI has no installed gx, and an installed one can
# be older than the brief index fields `gx check` relies on.
GOMAXPROCS=2 go build -o "$work/gx" -p 4 .
gx=$work/gx

# The regular Go and isolated burst steps use the same fixture binaries.
# Keep this build tagged separately from the gx that drives the test runner.
fixture_bins=$work/fixture-bin
mkdir "$fixture_bins"
GOMAXPROCS=2 go build -tags gxfixture -o "$fixture_bins/" -p 4 \
	. ./testutil/gxfixture \
	./testutil/agentfake/cmd/fakeclaude ./testutil/agentfake/cmd/fakecodex \
	./testutil/ghfake/cmd/gh ./testutil/claudefake/cmd/security
mv "$fixture_bins/fakeclaude" "$fixture_bins/claude"
mv "$fixture_bins/fakecodex" "$fixture_bins/codex"

# Keep the state of these steps out of the real state dir. Every test that takes
# a project lock (projectlock.lockPath) leaves an empty gx-project-*.lock file
# in its locks dir, one per temp project dir; a day of runs left 300k of them.
# Test binaries run through scripts/proc-cap get a temp state dir of their own.
export XDG_STATE_HOME=$work/state

# Package paths (not dirs) of everything the "go" step runs.
skip=$(printf '%s\n' "${race_pkgs[@]/#.\//$module/}")
other_pkgs=()
while IFS= read -r pkg; do
	other_pkgs+=("$pkg")
done < <(go list ./... | grep -Fvx -f <(echo "$skip") | grep -Ev "^$module/server(/|$)")

names=(race go server web)
if [[ ${GX_TEST_E2E:-} == 1 ]]; then
	names+=(e2e)
fi
names+=(burst)

# Kept in one variable: the go step skips it, the burst step runs it, and
# scripts/test_sh_test.go checks it names a real test.
burst_test=TestProcessBurstUnderDefaultLimitsIsNotKilledAndTheTicketFinishes

# run_step <name> <command...>: writes the command's output to $work/<name>.log
# and its exit status and wall time to $work/<name>.status.
run_step() {
	local name=$1 start=$SECONDS status=0
	shift
	"$@" >"$work/$name.log" 2>&1 || status=$?
	echo "$status $((SECONDS - start))" >"$work/$name.status"
}

# Build webui/dist once, before any step: the Go embed (all:dist) fails when
# Vite empties dist while a step compiles. The e2e step reuses this build.
if [[ ${GX_TEST_E2E:-} == 1 ]]; then
	run_step webbuild make web-build
	read -r status _ <"$work/webbuild.status"
	if [[ $status -ne 0 ]]; then
		echo "web-build failed:" >&2
		cat "$work/webbuild.log" >&2
		exit 1
	fi
fi

# The parallel steps are sized to about 8 cores together on 12: race gets one
# (GOMAXPROCS=1), go up to four (two packages at the `gx brief go-test` cap of
# GOMAXPROCS=2, see brief/gotest.go goTestProcs), server two and web one.
run_step race env GOMAXPROCS=1 "$gx" brief go-test -race -timeout=10m -count=1 "${race_pkgs[@]}" &
pids=("$!")
run_step go env GX_TEST_FIXTURE_BIN_DIR="$fixture_bins" "$gx" brief go-test -timeout=10m -count=1 -skip "^${burst_test}\$" "${other_pkgs[@]}" &
pids+=("$!")
run_step server env GX_TEST_FIXTURE_BIN_DIR="$fixture_bins" "$gx" brief go-test -timeout=10m -count=1 ./server/... &
pids+=("$!")
run_step web make web-test GX="$gx" WEB_TEST_WORKERS=1 &
pids+=("$!")
# e2e waits for race, the first of the first four to end, so it does not add to
# the compile peak at the start. It mostly waits on browsers and fixture
# servers. GOMAXPROCS caps its Go builds and servers.
if [[ ${GX_TEST_E2E:-} == 1 ]]; then
	wait "${pids[0]}" || true
	run_step e2e env GOMAXPROCS=2 make web-e2e-run GX="$gx" &
	pids+=("$!")
fi
for pid in "${pids[@]}"; do
	wait "$pid" || true
done

# Alone: the burst's 240 processes would count against the siblings' limit.
run_step burst env GX_TEST_FIXTURE_BIN_DIR="$fixture_bins" "$gx" brief go-test -timeout=10m -count=1 -run "^${burst_test}\$" ./testutil/gxfixture

failed=()
for name in "${names[@]}"; do
	read -r status secs <"$work/$name.status"
	if [[ $status -eq 0 ]]; then
		printf 'PASS %-6s %4ss\n' "$name" "$secs"
	else
		printf 'FAIL %-6s %4ss\n' "$name" "$secs"
		failed+=("$name")
	fi
done

if [[ ${#failed[@]} -gt 0 ]]; then
	for name in "${failed[@]}"; do
		echo
		echo "== $name =="
		cat "$work/$name.log"
	done
fi

[[ ${#failed[@]} -eq 0 ]]
