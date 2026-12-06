package agent

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/elentok/gx/cmdrules"
)

var (
	// redirect matches a redirect with its target (`> f`, `2>&1`, `&>f`).
	redirect = regexp.MustCompile(`(?:&>>?|\d*[<>]+[&|]?)[ \t]*[^\s;&|()<>]*`)
	// commandEnd matches what ends one simple command and starts the next.
	commandEnd = regexp.MustCompile("[;&|()\n`]")
)

// dumpsEnvironment reports whether command prints the whole environment, which
// can put secrets into the transcript.
//
// It does not split with cmdrules.SimpleCommands: when a quote never closes, the text
// stays unstripped and this check must still see a command after that quote.
func dumpsEnvironment(command string) bool {
	// Comments go first: an apostrophe in one would pair with a later quote and
	// hide the commands between them.
	bare := cmdrules.WithoutQuotedText(cmdrules.WithoutComments(cmdrules.WithoutHeredocBodies(command)))
	bare = redirect.ReplaceAllString(strings.ReplaceAll(bare, "\\\n", " "), " ")
	for _, simple := range commandEnd.Split(bare, -1) {
		if isEnvironmentDump(cmdrules.WithoutCommandPrefixes(strings.Fields(simple))) {
			return true
		}
	}
	return false
}

// isEnvironmentDump reports whether one simple command, redirects removed, is a
// dump: it names no command (env) and no variable (the others).
func isEnvironmentDump(words []string) bool {
	if len(words) == 0 {
		return false
	}
	args := words[1:]
	isName := func(w string) bool { return !strings.HasPrefix(w, "-") && !strings.HasPrefix(w, "+") }
	switch path.Base(words[0]) {
	case "env":
		for len(args) > 0 {
			switch w := args[0]; {
			case w == "-u" || w == "-C" || w == "--unset" || w == "--chdir":
				args = args[min(2, len(args)):]
			case strings.HasPrefix(w, "-") || strings.Contains(w, "="):
				args = args[1:]
			default:
				// env runs this command, which may itself be a dump.
				return isEnvironmentDump(args)
			}
		}
		return true
	case "printenv", "export", "declare":
		return !slices.ContainsFunc(args, isName)
	case "set":
		return len(args) == 0
	}
	return false
}
