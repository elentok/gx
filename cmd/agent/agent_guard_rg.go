package agent

import (
	"path"
	"regexp"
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

var (
	// rgValueLongFlags take their value as the next word when written without "=".
	rgValueLongFlags = []string{"after-context", "before-context", "context", "glob", "iglob", "type", "type-not", "type-add", "type-clear", "max-count", "max-depth", "maxdepth", "max-columns", "max-filesize", "replace", "color", "colors", "sort", "sortr", "threads", "encoding", "engine", "pre", "pre-glob", "ignore-file", "dfa-size-limit", "regex-size-limit", "context-separator", "field-context-separator", "field-match-separator", "hostname-bin", "hyperlink-format", "path-separator"}
	// rgNoSearchLongFlags are the modes that never search stdin.
	rgNoSearchLongFlags = []string{"files", "type-list", "help", "version", "pcre2-version", "generate"}
	// rgPipeIntoGroup matches input fed into a group or loop, whose commands are not tracked.
	rgPipeIntoGroup  = regexp.MustCompile(`\|&?\s*(\(|\{|(while|for|if)\b)|(\bdone|\}|\))\s*<`)
	rgOutputRedirect = regexp.MustCompile(`^(?:[0-9]*|&)>>?&?(.*)$`)
	rgInputRedirect  = regexp.MustCompile(`^[0-9]*<`)
)

// rgWithoutPath reports whether command runs a ripgrep search that has a
// pattern, no path and no input. It reads stdin, which never closes in an agent
// shell, so it hangs. When in doubt it allows.
func rgWithoutPath(command string) bool {
	if rgPipeIntoGroup.MatchString(command) {
		return false
	}
	command = cmdrules.WithoutHeredocBodies(command)
	for _, pc := range cmdrules.PipedCommands(command) {
		words := cmdrules.WithoutCommandPrefixes(pc.Words)
		if pc.Piped || len(words) == 0 || path.Base(cmdrules.Unquote(words[0])) != "rg" {
			continue
		}
		if slices.ContainsFunc(words, rgInputRedirect.MatchString) {
			continue
		}
		if rgArgsLackPath(words[1:]) {
			return true
		}
	}
	return slices.ContainsFunc(cmdrules.Substitutions(command), rgWithoutPath)
}

func rgArgsLackPath(args []string) bool {
	positional, hasPatternFlag := 0, false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if m := rgOutputRedirect.FindStringSubmatch(arg); m != nil {
			if m[1] == "" {
				i++
			}
			continue
		}
		arg = cmdrules.Unquote(arg)
		switch {
		case arg == "--":
			positional += len(args) - i - 1
			i = len(args)
		case strings.HasPrefix(arg, "--"):
			name, _, hasValue := strings.Cut(arg[2:], "=")
			switch {
			case slices.Contains(rgNoSearchLongFlags, name):
				return false
			case name == "regexp" || name == "file":
				hasPatternFlag = true
				if !hasValue {
					i++
				}
			case slices.Contains(rgValueLongFlags, name) && !hasValue:
				i++
			}
		case arg == "-" || !strings.HasPrefix(arg, "-"):
			positional++
		default:
			for j := 1; j < len(arg); j++ {
				if arg[j] == 'h' || arg[j] == 'V' {
					return false
				}
				if strings.IndexByte(rgValueFlags, arg[j]) >= 0 {
					hasPatternFlag = hasPatternFlag || arg[j] == 'e' || arg[j] == 'f'
					if j == len(arg)-1 {
						i++
					}
					break
				}
			}
		}
	}
	if hasPatternFlag {
		return positional == 0
	}
	return positional == 1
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
