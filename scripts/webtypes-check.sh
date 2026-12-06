#!/usr/bin/env bash
# Fails when `make web-types` changes webui/src/generated. The regenerated files
# stay in the tree. Types that were regenerated but not committed yet pass:
# this compares the folder before and after, not git.
#
# Usage: scripts/webtypes-check.sh
set -euo pipefail

cd "$(dirname "$0")/.."

gen=webui/src/generated

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

cp -R "$gen" "$tmp/before"

if ! make web-types >"$tmp/make.log" 2>&1; then
	cat "$tmp/make.log"
	echo "make web-types failed" >&2
	exit 1
fi

if diff -rq "$tmp/before" "$gen" >"$tmp/diff.log"; then
	exit 0
fi

echo "The generated web types were stale. make web-types has rewritten these files:"
sed -e "s#^Files $tmp/before/\(.*\) and .* differ\$#  $gen/\1#" \
	-e "s#^Only in $tmp/before: \(.*\)\$#  $gen/\1 (removed)#" \
	-e "s#^Only in $tmp/before/\(.*\): \(.*\)\$#  $gen/\1/\2 (removed)#" \
	-e "s#^Only in $gen: \(.*\)\$#  $gen/\1 (new)#" \
	-e "s#^Only in $gen/\(.*\): \(.*\)\$#  $gen/\1/\2 (new)#" "$tmp/diff.log"
echo "Review them, commit them and rerun gx check."
exit 1
