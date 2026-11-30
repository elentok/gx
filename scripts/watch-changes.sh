#!/usr/bin/env bash
# Poll one command and print a line each time its output changes:
# "<epoch milliseconds><TAB><output, newlines shown as \n>".
set -euo pipefail

usage() {
	echo "usage: watch-changes.sh [-i <seconds>] [-d <seconds>] -- <command> [args...]" >&2
	echo "  -i  poll interval (default 1); -d  stop after this long (default: until interrupted)" >&2
	exit 2
}

interval=1
duration=
while getopts i:d: opt; do
	case $opt in
	i) interval=$OPTARG ;;
	d) duration=$OPTARG ;;
	*) usage ;;
	esac
done
shift $((OPTIND - 1))
[[ $# -gt 0 ]] || usage

seconds='^([0-9]+(\.[0-9]+)?|\.[0-9]+)$'
[[ $interval =~ $seconds ]] || usage
[[ -z $duration || $duration =~ $seconds ]] || usage

# perl, because neither macOS date nor bash 3.2 has milliseconds.
now_ms() { perl -MTime::HiRes=time -e 'printf "%d\n", time() * 1000'; }

trap 'exit 0' INT TERM

if [[ -n $duration ]]; then
	end=$(($(now_ms) + $(awk -v s="$duration" 'BEGIN { printf "%d", s * 1000 }')))
fi

# The first output is the baseline, not a change. A failing command is output
# like any other.
last=$("$@" 2>&1) || true
while [[ -z $duration ]] || (($(now_ms) < end)); do
	sleep "$interval"
	out=$("$@" 2>&1) || true
	[[ $out == "$last" ]] && continue
	stamp=$(now_ms)
	printf '%s\t%s\n' "$stamp" "${out//$'\n'/\\n}"
	last=$out
done
