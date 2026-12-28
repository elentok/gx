package fakebin

// GoBody is a `go` that is a process the cache gate's scan finds. `clean`
// logs and returns; any other command records its pid and waits while the
// go-hold file exists.
const GoBody = `#!/bin/sh
dir=$(dirname "$0")/..
case "$1" in
clean)
	echo "go $*" >> "$dir/go-clean.log"
	exit 0
	;;
esac
echo $$ >> "$dir/go-pids"
touch "$dir/go-started"
while [ -e "$dir/go-hold" ]; do sleep 0.05; done
`

// PsBody is the ps the server and gx brief find first. A script shows up in
// the real ps under its interpreter's name, and the developer's own `go test`
// (the one running this fixture) would hold the gate, so it lists the real
// processes except every `go`, plus a `go` for each live pid in go-pids. Any
// other ps call (the health scenario's lstart lookups) goes to the real one.
const PsBody = `#!/bin/sh
dir=$(dirname "$0")/..
[ "$*" = "-axo comm=" ] || exec /bin/ps "$@"
/bin/ps -axo comm= | while read -r comm; do
	[ "${comm##*/}" = go ] || echo "$comm"
done
while read -r pid; do
	kill -0 "$pid" 2>/dev/null && echo go
done < "$dir/go-pids" 2>/dev/null
exit 0
`
