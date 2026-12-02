package agent

import (
	"regexp"
	"slices"

	"github.com/elentok/gx/cmdrules"
)

// bareVarPath matches a raw shell word that starts with a variable and then a
// slash. `${VAR:?}` does not match, and neither does a single-quoted or escaped
// "$".
var bareVarPath = regexp.MustCompile(`^"?\$(?:[A-Za-z_]\w*|\{[A-Za-z_]\w*\})"?/`)

// rmOnVariablePath reports whether command runs rm on a `$VAR/...` target.
// Claude Code asks permission for one, and no one answers an unattended agent.
func rmOnVariablePath(command string) bool {
	for _, words := range cmdrules.SimpleCommands(cmdrules.WithoutHeredocBodies(command)) {
		words = cmdrules.WithoutCommandPrefixes(words)
		if len(words) > 0 && (words[0] == "rm" || words[0] == "/bin/rm") &&
			slices.ContainsFunc(words[1:], bareVarPath.MatchString) {
			return true
		}
	}
	return false
}
