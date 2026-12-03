package agent

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/elentok/gx/cmdrules"
)

var (
	// gxConfigPath matches the person's own config file, as a whole word with
	// its quotes removed. A temporary HOME elsewhere does not match.
	gxConfigPath   = regexp.MustCompile(`^(?:~|\$HOME|\$\{HOME\}|/Users/[^/]+|/home/[^/]+)/\.config/gx/config\.json$`)
	inputRedirect  = regexp.MustCompile(`^\d*<`)
	outputRedirect = regexp.MustCompile(`^(?:\d*|&)>>?\|?$`)
	unquote        = strings.NewReplacer(`"`, "", `'`, "")
)

var fileReaders = []string{"cat", "sed", "head", "tail", "less", "more", "grep", "rg", "jq", "awk", "bat", "nl", "od", "xxd", "strings", "cut", "diff"}

// readsGxConfig reports whether command prints the gx config file, which holds
// secrets that would then sit in the transcript.
func readsGxConfig(command string) bool {
	command = cmdrules.WithoutHeredocBodies(command)
	for _, words := range cmdrules.SimpleCommands(command) {
		words = cmdrules.WithoutCommandPrefixes(words)
		if len(words) == 0 {
			continue
		}
		name := path.Base(unquote.Replace(words[0]))
		if !slices.Contains(fileReaders, name) {
			continue
		}
		// The search tools take their pattern first, and it may be the path
		// itself, as in a search of the docs.
		skipPattern := name == "grep" || name == "rg"
		for i := 1; i < len(words); i++ {
			word := words[i]
			switch {
			case outputRedirect.MatchString(word):
				i++
				continue
			case skipPattern && !strings.HasPrefix(word, "-") && !inputRedirect.MatchString(word):
				skipPattern = false
				continue
			}
			if gxConfigPath.MatchString(unquote.Replace(inputRedirect.ReplaceAllString(word, ""))) {
				return true
			}
		}
	}
	return slices.ContainsFunc(substitutions(withoutComments(command)), readsGxConfig)
}

// substitutions returns the commands inside command's `$(...)` and backticks.
// SimpleCommands does not see the ones in double quotes or in backticks.
func substitutions(command string) []string {
	var found []string
	inDouble := false
	for i := 0; i < len(command); i++ {
		switch c := command[i]; {
		case c == '\\':
			i++
		case c == '"':
			inDouble = !inDouble
		case c == '\'' && !inDouble:
			i = max(i, closingQuote(command, i))
		case c == '`':
			if end := strings.IndexByte(command[i+1:], '`'); end >= 0 {
				found = append(found, command[i+1:i+1+end])
				i += end + 1
			}
		case strings.HasPrefix(command[i:], "$("):
			depth := 0
			for j := i + 1; j < len(command); j++ {
				switch command[j] {
				case '(':
					depth++
				case ')':
					depth--
				}
				if depth == 0 {
					found = append(found, command[i+2:j])
					i = j
					break
				}
			}
		}
	}
	return found
}
