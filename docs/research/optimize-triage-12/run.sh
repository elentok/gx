#!/usr/bin/env bash
# PROTOTYPE, throwaway. Runs the driver of the Batch build benchmark with a
# scrubbed env and a process cap.
#   run.sh <comma separated job ids> <stop line USD>
set -euo pipefail
repo=$(cd "$(dirname "$0")/../../.." && pwd)
GX_PROC_HEADROOM=1500 exec "$repo/scripts/proc-cap" env -i \
	HOME="$HOME" USER="$USER" LOGNAME="$USER" PATH="$PATH" SHELL="$SHELL" \
	TERM=xterm-256color LANG=en_US.UTF-8 TMPDIR="${TMPDIR:-/tmp}" \
	"$HOME/gx-bbench/bin/driver" -jobs "$1" -stop "$2"
