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
		name := path.Base(cmdrules.Unquote(words[0]))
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
			if gxConfigPath.MatchString(cmdrules.Unquote(inputRedirect.ReplaceAllString(word, ""))) {
				return true
			}
		}
	}
	return slices.ContainsFunc(cmdrules.Substitutions(command), readsGxConfig)
}
