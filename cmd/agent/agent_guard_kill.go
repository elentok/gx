package agent

import (
	"path"
	"regexp"
	"slices"

	"github.com/elentok/gx/cmdrules"
)

// pkillParent matches pkill's parent option as a word with its quotes removed:
// -P, a lowercase flag cluster ending in P (-fP), either with the value attached
// (-P123), or --parent. A signal word (-HUP, -PIPE) does not match.
var pkillParent = regexp.MustCompile(`^(?:-[a-z]*P(?:[^A-Za-z]|$)|--parent(?:=|$))`)

// killsByName reports whether command runs killall, or pkill without a parent
// option. A kill by name can end the person's own run of the same program.
func killsByName(command string) bool {
	command = cmdrules.WithoutHeredocBodies(command)
	for _, words := range cmdrules.SimpleCommands(command) {
		words = cmdrules.WithoutCommandPrefixes(words)
		for len(words) > 0 && (words[0] == "nohup" || words[0] == "exec") {
			words = cmdrules.WithoutCommandPrefixes(words[1:])
		}
		if len(words) == 0 {
			continue
		}
		switch path.Base(cmdrules.Unquote(words[0])) {
		case "killall":
			return true
		case "pkill":
			if !slices.ContainsFunc(words[1:], func(w string) bool { return pkillParent.MatchString(cmdrules.Unquote(w)) }) {
				return true
			}
		}
	}
	return slices.ContainsFunc(cmdrules.Substitutions(command), killsByName)
}
