package schema

import (
	"fmt"
	"strings"
)

// fenceRun reads a code fence marker at the start of line (up to three spaces
// of indent): the fence character, its length, and whether anything but
// whitespace follows the run.
func fenceRun(line string) (char byte, n int, hasInfo bool) {
	s := strings.TrimLeft(line, " ")
	if len(line)-len(s) > 3 || len(s) == 0 || (s[0] != '`' && s[0] != '~') {
		return 0, 0, false
	}
	for n < len(s) && s[n] == s[0] {
		n++
	}
	if n < 3 {
		return 0, 0, false
	}
	rest := strings.TrimSpace(s[n:])
	if s[0] == '`' && strings.Contains(rest, "`") {
		return 0, 0, false
	}
	return s[0], n, rest != ""
}

// Fence wraps content in a backtick fence longer than any inside it, so that no
// line of it counts as a heading.
func Fence(content string) string {
	content = strings.Trim(content, "\n")
	width := 3
	for line := range strings.SplitSeq(content, "\n") {
		if c, n, _ := fenceRun(line); c == '`' && n >= width {
			width = n + 1
		}
	}
	fence := strings.Repeat("`", width)
	return fence + "\n" + content + "\n" + fence
}

// Unfence returns the content of a text that is one whole code fence, and any
// other text unchanged.
func Unfence(text string) string {
	lines := strings.Split(text, "\n")
	char, width, _ := fenceRun(lines[0])
	if width == 0 {
		return text
	}
	for i := 1; i < len(lines); i++ {
		if c, n, info := fenceRun(lines[i]); c == char && n >= width && !info {
			if i == len(lines)-1 {
				return strings.Join(lines[1:i], "\n")
			}
			break
		}
	}
	return text
}

// bodyLinesOutsideFences reports, for each line, whether it is plain body text:
// neither a fence marker nor inside a fence. A fence closes on a line of the
// same character, at least as long as the opener, with no info string
// (CommonMark), so a longer fence may hold an inner ``` line. opener is the
// 0-based index of the opener of a fence still open at the end, or -1.
func bodyLinesOutsideFences(lines []string) (outside []bool, opener int) {
	outside = make([]bool, len(lines))
	opener = -1
	var char byte
	var width int
	for i, line := range lines {
		c, n, info := fenceRun(strings.TrimSuffix(line, "\n"))
		switch {
		case opener < 0 && n > 0:
			opener, char, width = i, c, n
		case opener >= 0 && n > 0 && c == char && n >= width && !info:
			opener = -1
		case opener < 0:
			outside[i] = true
		}
	}
	return outside, opener
}

// HasHeading reports whether the markdown text has a heading of any level with
// exactly the text heading, outside code fences.
func HasHeading(text, heading string) bool {
	lines := strings.Split(text, "\n")
	outside, _ := bodyLinesOutsideFences(lines)
	for i, line := range lines {
		rest := strings.TrimLeft(line, "#")
		level := len(line) - len(rest)
		if outside[i] && level >= 1 && level <= 6 && strings.HasPrefix(rest, " ") && strings.TrimSpace(rest) == heading {
			return true
		}
	}
	return false
}

// UnclosedFenceLine returns the 1-based line of a code fence opener that body
// never closes, or 0 when the fences are balanced.
func UnclosedFenceLine(body string) int {
	_, opener := bodyLinesOutsideFences(strings.Split(body, "\n"))
	return opener + 1
}

// ValidateFences errors when body ends inside a code fence, naming the opener.
func ValidateFences(body string) error {
	if line := UnclosedFenceLine(body); line > 0 {
		return fmt.Errorf("unclosed code fence opened at body line %d", line)
	}
	return nil
}

// closeUnclosedFence inserts a closing fence line before the first "## "
// heading after an unclosed opener, or at the end of body when none follows.
// A balanced body comes back unchanged.
func closeUnclosedFence(body string) string {
	lines := strings.Split(body, "\n")
	_, opener := bodyLinesOutsideFences(lines)
	if opener < 0 {
		return body
	}
	char, n, _ := fenceRun(lines[opener])
	closer := strings.Repeat(string(char), n)
	for i := opener + 1; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "## ") {
			out := append(append(append([]string{}, lines[:i]...), closer, ""), lines[i:]...)
			return strings.Join(out, "\n")
		}
	}
	return strings.TrimRight(body, "\n") + "\n" + closer + "\n"
}

// SetSection returns body with the "## heading" section's content replaced,
// or appended as a new section when body has none. A section runs to the next
// "## " line; lines inside code fences never count as headings.
func SetSection(body, heading, content string) string {
	section := "## " + heading + "\n\n" + strings.Trim(content, "\n") + "\n"

	lines := strings.SplitAfter(body, "\n")
	start, end := -1, len(lines)
	outside, _ := bodyLinesOutsideFences(lines)
	for i, line := range lines {
		if !outside[i] || !strings.HasPrefix(line, "## ") {
			continue
		}
		if start >= 0 {
			end = i
			break
		}
		if strings.TrimSpace(line[3:]) == heading {
			start = i
		}
	}

	if start < 0 {
		return strings.TrimRight(body, "\n") + "\n\n" + section
	}
	rest := strings.Join(lines[end:], "")
	if rest != "" {
		section += "\n"
	}
	return strings.Join(lines[:start], "") + section + rest
}

// AppendSection adds content to the end of the "## heading" section, after one
// blank line, keeping the existing text. A missing section is created.
func AppendSection(body, heading, content string) string {
	old := Section(body, heading)
	if old == "" {
		return SetSection(body, heading, content)
	}
	return SetSection(body, heading, old+"\n\n"+strings.Trim(content, "\n"))
}
