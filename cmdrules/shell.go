package cmdrules

import (
	"regexp"
	"strings"
)

// HeredocStart matches a line that opens a heredoc, capturing its delimiter.
var HeredocStart = regexp.MustCompile(`<<-?\s*['"]?([A-Za-z_][A-Za-z0-9_]*)`)

// commandPrefix matches the words that may stand before a command's name.
var commandPrefix = regexp.MustCompile(`^(?:[A-Za-z_]\w*=.*|if|then|elif|else|while|until|do|\{|!|time|sudo|command)$`)

// WithoutHeredocBodies drops the lines a heredoc feeds to stdin, keeping the
// command lines. A ">" in a body (a ticket's prose, say) is not a redirect.
func WithoutHeredocBodies(command string) string {
	var kept []string
	delim := ""
	for line := range strings.SplitSeq(command, "\n") {
		if delim != "" {
			if strings.TrimSpace(line) == delim {
				delim = ""
			}
			continue
		}
		kept = append(kept, line)
		if m := HeredocStart.FindStringSubmatch(line); m != nil {
			delim = m[1]
		}
	}
	return strings.Join(kept, "\n")
}

// WithoutCommandPrefixes drops the words before a simple command's name.
func WithoutCommandPrefixes(words []string) []string {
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

// Unquote returns word without the quote characters that open and close its
// quoted runs. Backslashes stay as written. A quote that never closes is dropped.
func Unquote(word string) string {
	var out strings.Builder
	var open byte
	for i := 0; i < len(word); i++ {
		switch c := word[i]; {
		case c == '\\' && open != '\'' && i+1 < len(word):
			i++
			out.WriteByte(c)
			out.WriteByte(word[i])
		case open == 0 && (c == '"' || c == '\''):
			open = c
		case c == open:
			open = 0
		default:
			out.WriteByte(c)
		}
	}
	return out.String()
}

// SimpleCommands splits command into its simple commands, each a list of words
// that keep their quotes. It is not WithoutQuotedText because the rm rule must
// tell a single-quoted target from a double-quoted one.
func SimpleCommands(command string) [][]string {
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
