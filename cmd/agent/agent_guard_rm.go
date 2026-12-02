package agent

import (
	"regexp"
	"slices"
	"strings"
)

var (
	// bareVarPath matches a raw shell word that starts with a variable and then
	// a slash. `${VAR:?}` does not match, and neither does a single-quoted or
	// escaped "$".
	bareVarPath = regexp.MustCompile(`^"?\$(?:[A-Za-z_]\w*|\{[A-Za-z_]\w*\})"?/`)
	// commandPrefix matches the words that may stand before a command's name.
	commandPrefix = regexp.MustCompile(`^(?:[A-Za-z_]\w*=.*|if|then|elif|else|while|until|do|\{|!|time|sudo|command)$`)
)

// rmOnVariablePath reports whether command runs rm on a `$VAR/...` target.
// Claude Code asks permission for one, and no one answers an unattended agent.
func rmOnVariablePath(command string) bool {
	for _, words := range simpleCommands(withoutHeredocBodies(command)) {
		words = withoutCommandPrefixes(words)
		if len(words) > 0 && (words[0] == "rm" || words[0] == "/bin/rm") &&
			slices.ContainsFunc(words[1:], bareVarPath.MatchString) {
			return true
		}
	}
	return false
}

// withoutCommandPrefixes drops the words before a simple command's name.
func withoutCommandPrefixes(words []string) []string {
	for len(words) > 0 {
		if words[0] == "timeout" && len(words) > 1 {
			words = words[2:]
		} else if commandPrefix.MatchString(words[0]) {
			words = words[1:]
		} else {
			break
		}
	}
	return words
}

// simpleCommands splits command into its simple commands, each a list of words
// that keep their quotes. It is not cmdrules.WithoutQuotedText because the rm rule must
// tell a single-quoted target from a double-quoted one.
func simpleCommands(command string) [][]string {
	var commands [][]string
	var words []string
	var word strings.Builder
	var quote byte
	endWord := func() {
		if word.Len() > 0 {
			words = append(words, word.String())
			word.Reset()
		}
	}
	endCommand := func() {
		endWord()
		if len(words) > 0 {
			commands = append(commands, words)
			words = nil
		}
	}
	for i := 0; i < len(command); i++ {
		c := command[i]
		switch {
		case c == '\\' && quote != '\'' && i+1 < len(command):
			i++
			if command[i] != '\n' {
				word.WriteByte(c)
				word.WriteByte(command[i])
			}
		case quote != 0:
			word.WriteByte(c)
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
			word.WriteByte(c)
		case c == '#' && word.Len() == 0:
			for i+1 < len(command) && command[i+1] != '\n' {
				i++
			}
		case c == ' ' || c == '\t':
			endWord()
		case c == '&' && (i > 0 && command[i-1] == '>' || i+1 < len(command) && command[i+1] == '>'):
			word.WriteByte(c) // a redirect (`2>&1`, `&>`), not a separator
		case strings.IndexByte(";&|()\n", c) >= 0:
			endCommand()
		default:
			word.WriteByte(c)
		}
	}
	endCommand()
	return commands
}
