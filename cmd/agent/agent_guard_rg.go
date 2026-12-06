package agent

import (
	"path"
	"slices"
	"strings"

	"github.com/elentok/gx/cmdrules"
)

// rgValueFlags are the ripgrep short flags that take a value: the rest of the
// cluster, or the next word, is that value and never a flag.
const rgValueFlags = "ABCEMTdefgjmrt"

// rgShortH reports whether command runs ripgrep with the short `-h` flag, which
// prints the help text instead of searching. Agents mean grep's `-h`.
func rgShortH(command string) bool {
	command = cmdrules.WithoutHeredocBodies(command)
	for _, words := range cmdrules.SimpleCommands(command) {
		words = cmdrules.WithoutCommandPrefixes(words)
		if len(words) == 0 {
			continue
		}
		if path.Base(cmdrules.Unquote(words[0])) == "xargs" {
			i := 1
			for i < len(words) && path.Base(cmdrules.Unquote(words[i])) != "rg" {
				i++
			}
			words = words[i:]
		}
		if len(words) > 0 && path.Base(cmdrules.Unquote(words[0])) == "rg" && rgArgsHaveH(words[1:]) {
			return true
		}
	}
	return slices.ContainsFunc(cmdrules.Substitutions(command), rgShortH)
}

func rgArgsHaveH(args []string) bool {
	for i := 0; i < len(args); i++ {
		arg := cmdrules.Unquote(args[i])
		switch {
		case arg == "--":
			return false
		case arg == "--regexp":
			i++
		case strings.HasPrefix(arg, "--") || !strings.HasPrefix(arg, "-"):
		default:
			for j := 1; j < len(arg); j++ {
				if arg[j] == 'h' {
					return true
				}
				if strings.IndexByte(rgValueFlags, arg[j]) >= 0 {
					if j == len(arg)-1 {
						i++
					}
					break
				}
			}
		}
	}
	return false
}
