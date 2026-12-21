#!/usr/bin/env bash
# A throwaway gx server for measuring real agents, away from the real config,
# state, data and Codex settings.
#
#   eval "$(scripts/scratch-server.sh start <dir>)"   # in the folder the agents work in
#   scripts/scratch-server.sh stop <dir>
set -euo pipefail

die() {
	echo "scratch-server: $*" >&2
	exit 1
}

usage() {
	echo "usage: scratch-server.sh start|stop <dir>" >&2
	exit 2
}

# A pid can be reused, so a process is ours only if its start time matches too.
# `env`, because Homebrew bash can segfault on macOS when it restores the locale
# after an `LC_ALL=C cmd` prefix in a forked subshell.
# An empty answer for a live pid means ps failed (it can under load), so retry.
# An empty answer for a dead pid is "gone" and comes back at once.
started_at() {
	local out i
	for ((i = 0; i < 5; i++)); do
		out=$(env LC_ALL=C TZ=UTC ps -o lstart= -p "$1" 2>/dev/null || true)
		if [[ -n $out ]] || ! kill -0 "$1" 2>/dev/null; then
			printf '%s' "$out"
			return 0
		fi
		sleep 0.1
	done
}

# Gone: the pid is dead, or it now has another start time (reused).
is_gone() {
	local now
	kill -0 "$1" 2>/dev/null || return 0
	now=$(started_at "$1")
	[[ -n $now && $now != "$2" ]]
}

start() {
	local root workdir real_home real_codex real_claude sock pid started

	[[ -e $dir && ! -d $dir ]] && die "$dir is not a folder"
	[[ -d $dir && -n $(ls -A "$dir") ]] && die "$dir is not empty"
	[[ -n ${HOME:-} ]] || die "HOME is not set"
	root=$(cd "$(dirname "$0")/.." && pwd)
	workdir=$(pwd -P)
	real_home=$HOME
	real_codex=${CODEX_HOME:-$real_home/.codex}
	real_claude=$(command -v claude || true)

	mkdir -p "$dir"
	dir=$(cd "$dir" && pwd -P)
	: >"$dir/.scratch-server"
	mkdir -p "$dir/bin" "$dir/home" "$dir/state" "$dir/data"

	sock=$dir/state/gx/server.sock
	if (($(printf %s "$sock" | wc -c) > 103)); then
		echo "scratch-server: warning: the socket path is longer than a unix socket path may be, use a shorter folder: $sock" >&2
	fi

	# Built before HOME changes, so go keeps its caches.
	if [[ -n ${SCRATCH_GX:-} ]]; then
		ln -s "$SCRATCH_GX" "$dir/bin/gx"
	else
		(cd "$root" && go build -o "$dir/bin/gx" .) >&2
	fi

	ln -s "$real_home/.claude" "$dir/home/.claude"
	if [[ -n $real_claude ]]; then
		printf '#!/usr/bin/env bash\nHOME=%q exec %q "$@"\n' "$real_home" "$real_claude" >"$dir/bin/claude"
		chmod +x "$dir/bin/claude"
	else
		echo "scratch-server: warning: claude is not on PATH, so it gets no wrapper" >&2
	fi

	trap 'rm -rf "$dir/codex"' EXIT
	(
		umask 077
		mkdir "$dir/codex"
		if [[ -f $real_codex/auth.json ]]; then
			cp "$real_codex/auth.json" "$dir/codex/auth.json"
		else
			echo "scratch-server: warning: no $real_codex/auth.json, so Codex is not logged in" >&2
		fi
		quoted=${workdir//\\/\\\\}
		quoted=${quoted//\"/\\\"}
		printf '[projects."%s"]\ntrust_level = "trusted"\n' "$quoted" >"$dir/codex/config.toml"
	)

	(
		# An outer gx or herdr session would point the server back at real folders.
		for name in $(compgen -e); do
			case $name in GX_* | HERDR_*) unset "$name" ;; esac
		done
		export HOME="$dir/home" XDG_STATE_HOME="$dir/state" XDG_DATA_HOME="$dir/data"
		export CODEX_HOME="$dir/codex" PATH="$dir/bin:$PATH"
		exec nohup "$dir/bin/gx" server
	) >"$dir/server.log" 2>&1 </dev/null &
	pid=$!
	started=$(started_at "$pid")
	printf '%s\n%s\n' "$pid" "$started" >"$dir/server.pid"
	if [[ -z $started ]] && kill -0 "$pid" 2>/dev/null; then
		kill "$pid" 2>/dev/null || true
		rm -f "$dir/server.pid"
		die "cannot read the start time of the server (pid $pid)"
	fi

	for ((i = 0; i < 300; i++)); do
		[[ -e $sock ]] && break
		kill -0 "$pid" 2>/dev/null || break
		sleep 0.1
	done
	if [[ ! -e $sock ]] || ! kill -0 "$pid" 2>/dev/null; then
		cat "$dir/server.log" >&2
		stop_server
		die "the server did not come up, see $dir/server.log"
	fi
	trap - EXIT

	printf 'export HOME=%q\n' "$dir/home"
	printf 'export XDG_STATE_HOME=%q\n' "$dir/state"
	printf 'export XDG_DATA_HOME=%q\n' "$dir/data"
	printf 'export CODEX_HOME=%q\n' "$dir/codex"
	printf 'export PATH=%q:"$PATH"\n' "$dir/bin"
	echo "scratch-server: pid $pid, log $dir/server.log. Agent sessions outlive the server: end them with 'gx agents stop <id>' before 'stop'." >&2
}

stop_server() {
	local pid started
	[[ -f $dir/server.pid ]] || return 0
	{ read -r pid && IFS= read -r started; } <"$dir/server.pid" || die "cannot read $dir/server.pid"
	if [[ -n $started ]] && ! is_gone "$pid" "$started"; then
		kill "$pid" 2>/dev/null || true
		for ((i = 0; i < 300; i++)); do
			is_gone "$pid" "$started" && break
			sleep 0.1
		done
		is_gone "$pid" "$started" || die "the server (pid $pid) is still running"
	fi
	rm -f "$dir/server.pid"
}

stop() {
	[[ -f $dir/.scratch-server ]] || die "$dir is not a scratch server folder"
	stop_server
	rm -rf "$dir/codex"
}

[[ $# -eq 2 && -n $2 ]] || usage
dir=$2
case $1 in
start) start ;;
stop) stop ;;
*) usage ;;
esac
