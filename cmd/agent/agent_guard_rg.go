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
		if len(words) > 0 && path.Base(cmdrules.Unquote(words[0])) == "rg" && scanRgArgs(words[1:]).sawShortH {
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
		if scanRgArgs(words[1:]).lacksPath() {
			return true
		}
	}
	return slices.ContainsFunc(cmdrules.Substitutions(command), rgWithoutPath)
}

// rgScan is what one walk over rg's arguments found.
type rgScan struct {
	sawShortH      bool // short `h` in a cluster, before `--` and any value flag
	sawNoSearch    bool // a mode that never searches stdin: `h`, `V` or a rgNoSearchLongFlags flag
	positional     int
	hasPatternFlag bool // -e, -f, --regexp or --file
}

// lacksPath reports a search with a pattern and no path.
func (s rgScan) lacksPath() bool {
	if s.sawNoSearch {
		return false
	}
	if s.hasPatternFlag {
		return s.positional == 0
	}
	return s.positional == 1
}

// peekShortH sets sawShortH for a word the walk consumed as another flag's
// value. rg's `-h` check has always read such a word as a flag; no other flag
// in it counts, and it stops at the first value flag like shortCluster.
func (s *rgScan) peekShortH(word string) {
	word = cmdrules.Unquote(word)
	if !strings.HasPrefix(word, "-") || strings.HasPrefix(word, "--") {
		return
	}
	for j := 1; j < len(word); j++ {
		if word[j] == 'h' {
			s.sawShortH = true
		}
		if strings.IndexByte(rgValueFlags, word[j]) >= 0 {
			return
		}
	}
}

// shortCluster reads the flags of one short cluster up to its first value flag
// and reports whether that flag takes the next word.
func (s *rgScan) shortCluster(arg string) (takesNext bool) {
	for j := 1; j < len(arg); j++ {
		switch arg[j] {
		case 'h':
			s.sawShortH, s.sawNoSearch = true, true
		case 'V':
			s.sawNoSearch = true
		}
		if strings.IndexByte(rgValueFlags, arg[j]) >= 0 {
			s.hasPatternFlag = s.hasPatternFlag || arg[j] == 'e' || arg[j] == 'f'
			return j == len(arg)-1
		}
	}
	return false
}

// scanRgArgs walks rg's arguments once for both guard rules.
func scanRgArgs(args []string) rgScan {
	var s rgScan
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if m := rgOutputRedirect.FindStringSubmatch(arg); m != nil {
			if m[1] == "" && i+1 < len(args) {
				i++
				s.peekShortH(args[i])
			}
			continue
		}
		arg = cmdrules.Unquote(arg)
		switch {
		case arg == "--":
			s.positional += len(args) - i - 1
			return s
		case strings.HasPrefix(arg, "--"):
			name, _, hasValue := strings.Cut(arg[2:], "=")
			switch {
			case slices.Contains(rgNoSearchLongFlags, name):
				s.sawNoSearch = true
			case name == "regexp" || name == "file":
				s.hasPatternFlag = true
				if !hasValue && i+1 < len(args) {
					i++
					if name == "file" {
						s.peekShortH(args[i])
					}
				}
			case slices.Contains(rgValueLongFlags, name) && !hasValue && i+1 < len(args):
				i++
				s.peekShortH(args[i])
			}
		case arg == "-" || !strings.HasPrefix(arg, "-"):
			s.positional++
		default:
			if s.shortCluster(arg) {
				i++
			}
		}
	}
	return s
}
