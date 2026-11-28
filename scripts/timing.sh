#!/usr/bin/env bash
# Times `go test -count=1 <package>` in this checkout (the epic) against a base
# ref, and prints a table of medians with the load average of each run.
#
# Usage: scripts/timing.sh <package> <base-ref> [--runs N] [--load N]
#
# Epic and base runs alternate (--runs of each, default 3), so a change in host
# load hits both sides. Then the epic runs once more beside --load busy loops
# (default 6, 0 skips it). The script stops its loops and removes its temporary
# base worktree when it ends. Both trees are compiled first, so no run pays for
# a cold build cache. Run logs stay in the output dir it prints.
#
# A loaded host is no reason to wait or rerun: report the table with its loads.
# Exits 1 when a build or a run fails.
set -euo pipefail
export LC_ALL=C

usage() {
	echo "usage: scripts/timing.sh <package> <base-ref> [--runs N] [--load N]" >&2
	exit 2
}

runs=3
loops=6
args=()
while [[ $# -gt 0 ]]; do
	case $1 in
	--runs) runs=${2:-} && shift 2 || usage ;;
	--load) loops=${2:-} && shift 2 || usage ;;
	-*) usage ;;
	*) args+=("$1") && shift ;;
	esac
done
[[ ${#args[@]} -eq 2 && $runs =~ ^[1-9][0-9]*$ && $loops =~ ^[0-9]+$ ]] || usage
pkg=${args[0]}
ref=${args[1]}

root=$(git rev-parse --show-toplevel)
base_sha=$(git -C "$root" rev-parse --verify "$ref^{commit}")
work=$(mktemp -d)
base=$work/base

loop_pids=()
stop_load() {
	[[ ${#loop_pids[@]} -gt 0 ]] || return 0
	kill "${loop_pids[@]}" 2>/dev/null || true
	wait "${loop_pids[@]}" 2>/dev/null || true
	loop_pids=()
}
cleanup() {
	stop_load
	if [[ -d $base ]]; then
		git -C "$root" worktree remove --force "$base" || true
	fi
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

git -C "$root" worktree add --quiet --detach "$base" "$base_sha"

# A repo with a process cap (gx: see its header) runs both sides under it.
cap=()
if [[ -x $root/scripts/proc-cap ]]; then
	cap=(-exec "$root/scripts/proc-cap")
fi

go_test() { # tree, go test flags
	local tree=$1
	shift
	(cd "$tree" && go test ${cap[@]+"${cap[@]}"} "$@" "$pkg")
}

for tree in "$root" "$base"; do
	if ! go_test "$tree" -run '^$' >"$work/compile.log" 2>&1; then
		cat "$work/compile.log"
		echo "compile failed in $tree" >&2
		exit 1
	fi
done

failed=0
measure() { # side, tree, run number
	local side=$1 status=0 load wall user sys
	local log=$work/$side-$3.log
	local TIMEFORMAT='%R %U %S'
	{ time go_test "$2" -count=1 >"$log" 2>&1 || status=$?; } 2>"$log.time"
	read -r wall user sys <"$log.time"
	# The 1-minute average right after the run covers the run itself.
	load=$(uptime | sed 's/.*load average[s]*: *//; s/[, ].*//')
	echo "$wall $user $sys $load $status" >>"$work/$side.tsv"
	echo "$side run $3: exit $status, wall ${wall}s, user ${user}s, sys ${sys}s, load $load"
	[[ $status -eq 0 ]] || failed=1
}

for ((i = 1; i <= runs; i++)); do
	measure epic "$root" "$i"
	measure base "$base" "$i"
done

if [[ $loops -gt 0 ]]; then
	for ((i = 0; i < loops; i++)); do
		# Ends by itself if the script is killed too hard to run its trap.
		while kill -0 $$ 2>/dev/null; do :; done >/dev/null 2>&1 &
		loop_pids+=($!)
	done
	measure load "$root" 1
	stop_load
fi

median() { # tsv file, column
	cut -d' ' -f"$2" "$1" | sort -n | awk '
		{ v[NR] = $1 }
		END { printf "%.3f", (v[int((NR + 1) / 2)] + v[int(NR / 2) + 1]) / 2 }'
}

row() { # name, side
	local f=$work/$2.tsv
	printf '| %s | %s | %s | %s | %s/%s | %s |\n' "$1" \
		"$(median "$f" 1)" "$(median "$f" 2)" "$(median "$f" 3)" \
		"$(awk '$5 == 0' "$f" | wc -l | tr -d ' ')" "$(wc -l <"$f" | tr -d ' ')" \
		"$(cut -d' ' -f4 "$f" | paste -sd' ' -)"
}

echo
echo "go test -count=1 $pkg, epic = $root, base = $ref (${base_sha:0:9}), seconds"
echo "output files: $work"
echo
echo "| run | wall median | user median | sys median | passed | load (1m) |"
echo "| --- | --- | --- | --- | --- | --- |"
row epic epic
row base base
if [[ $loops -gt 0 ]]; then
	row "epic under load ($loops loops)" load
fi
exit "$failed"
