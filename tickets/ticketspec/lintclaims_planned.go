package ticketspec

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// A missing name is planned only when the planning text says it is created. A
// bare mention is not enough: a ticket quoting a wrong name would plan it for
// itself.

// markerReach is how many words before a name a creation word may stand.
const markerReach = 5

var (
	creationWords  = []string{"new", "add", "adds", "added", "adding"}
	newSuffixRe    = regexp.MustCompile(`(?i)^\s*\(new\b`)
	wordTrimCutset = ".,:;!?()[]{}*_\"'"
)

// created reports whether sections mark name as created.
func created(name string) func(string) bool {
	return func(sections string) bool {
		for line := range strings.SplitSeq(sections, "\n") {
			if markedOnLine(line, name) {
				return true
			}
		}
		return false
	}
}

// createdCommand is created for a command problem. An unknown flag may be marked
// itself, or through its command on a line that carries the flag.
func createdCommand(command, flag string) func(string) bool {
	if flag == "" {
		return created(command)
	}
	return func(sections string) bool {
		if len(nameStarts(sections, command)) == 0 || len(nameStarts(sections, flag)) == 0 {
			return false
		}
		for line := range strings.SplitSeq(sections, "\n") {
			if markedOnLine(line, flag) || (markedOnLine(line, command) && len(nameStarts(line, flag)) > 0) {
				return true
			}
		}
		return false
	}
}

func markedOnLine(line, name string) bool {
	for _, i := range nameStarts(line, name) {
		if markerBefore(line[:i]) {
			return true
		}
		after := line[i+len(name):]
		// Inside a span, "(new" follows the closing backtick, past any arguments.
		if strings.Count(line[:i], "`")%2 == 1 {
			_, after, _ = strings.Cut(after, "`")
		}
		if newSuffixRe.MatchString(after) {
			return true
		}
	}
	return false
}

// nameStarts returns where name stands in s as a whole name, not as part of a
// longer one.
func nameStarts(s, name string) []int {
	var starts []int
	for from := 0; name != ""; {
		i := strings.Index(s[from:], name)
		if i < 0 {
			break
		}
		i += from
		prev, _ := utf8.DecodeLastRuneInString(s[:i])
		next, _ := utf8.DecodeRuneInString(s[i+len(name):])
		if !isNameRune(prev) && !isNameRune(next) {
			starts = append(starts, i)
		}
		from = i + 1
	}
	return starts
}

func isNameRune(r rune) bool {
	return r == '_' || r == '-' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

// markerBefore reports whether a creation word is among the last words of prefix.
// Words in a code span count towards the distance but never mark: the "add" of
// `gx tickets add` creates nothing.
func markerBefore(prefix string) bool {
	tokens := strings.Fields(prefix)
	inCode := make([]bool, len(tokens))
	open := false
	for i, tok := range tokens {
		ticks := strings.Count(tok, "`")
		inCode[i] = open || ticks > 0
		open = open != (ticks%2 == 1)
	}
	// A token that touches the name is part of it (a quote, a directory).
	if r, _ := utf8.DecodeLastRuneInString(prefix); len(tokens) > 0 && !unicode.IsSpace(r) {
		tokens = tokens[:len(tokens)-1]
	}
	words := 0
	for i := len(tokens) - 1; i >= 0 && words < markerReach; i-- {
		if !strings.ContainsFunc(tokens[i], func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
			continue
		}
		words++
		if !inCode[i] && slices.Contains(creationWords, strings.ToLower(strings.Trim(tokens[i], wordTrimCutset))) {
			return true
		}
	}
	return false
}
