package ticketspec

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var (
	// A letter suffix (`36a.`) makes an item of its own.
	specItemRe = regexp.MustCompile(`^(\d+[a-z]?)\. `)
	// specHeadingRe matches any level-2 heading line.
	specHeadingRe = regexp.MustCompile(`^## `)
)

// SpecSection returns the lines under the `## heading` of spec, up to the next
// level-2 heading, with surrounding blank lines trimmed. ok is false when the
// heading is missing.
func SpecSection(spec, heading string) (string, bool) {
	lines := strings.Split(spec, "\n")
	start := -1
	for i, l := range lines {
		if strings.TrimRight(l, " \t") == "## "+heading {
			start = i + 1
			break
		}
	}
	if start < 0 {
		return "", false
	}
	end := len(lines)
	for i := start; i < len(lines); i++ {
		if specHeadingRe.MatchString(lines[i]) {
			end = i
			break
		}
	}
	return strings.Trim(strings.Join(lines[start:end], "\n"), "\n"), true
}

// continuation reads the lines after lines[i] that belong to the same block:
// indented lines, and blank lines followed by an indented line. It returns the
// index of the first line outside the block.
func continuation(lines []string, i int) int {
	j := i + 1
	for j < len(lines) {
		switch {
		case strings.HasPrefix(lines[j], " ") || strings.HasPrefix(lines[j], "\t"):
			j++
		case strings.TrimSpace(lines[j]) == "" && j+1 < len(lines) &&
			(strings.HasPrefix(lines[j+1], " ") || strings.HasPrefix(lines[j+1], "\t")):
			j++
		default:
			return j
		}
	}
	return j
}

// SpecListItem returns numbered item n of a section, word for word, with its
// indented continuation lines.
func SpecListItem(section string, n int) (string, bool) {
	lines := strings.Split(section, "\n")
	for i, l := range lines {
		m := specItemRe.FindStringSubmatch(l)
		if m == nil || m[1] != fmt.Sprint(n) {
			continue
		}
		return strings.Join(lines[i:continuation(lines, i)], "\n"), true
	}
	return "", false
}

var (
	// specGroupRe matches `(stories A to B[, C][, D to E ...][, including ...])`
	// (or `(story A)`) at the end of a line; group 1 holds the parts, each a range
	// or a single story number.
	specGroupRe = regexp.MustCompile(`\(stor(?:ies|y) (\d+(?: to \d+)?(?:, \d+(?: to \d+)?)*)(?:, including [^)]*)?\)\s*$`)
	// specRangeRe matches one part; a part with no `to` has the same start and end.
	specRangeRe = regexp.MustCompile(`(\d+)(?: to (\d+))?`)
)

// isListOrIndentedLine reports whether l is a list item or an indented line,
// which never counts as a group heading.
func isListOrIndentedLine(l string) bool {
	return strings.HasPrefix(l, " ") || strings.HasPrefix(l, "\t") || specItemRe.MatchString(l) ||
		strings.HasPrefix(l, "- ") || strings.HasPrefix(l, "* ")
}

// groupHeadingHolds reports whether l is a group heading, and whether n falls
// in one of its ranges.
func groupHeadingHolds(l string, n int) (heading, holds bool) {
	if isListOrIndentedLine(l) {
		return false, false
	}
	m := specGroupRe.FindStringSubmatch(l)
	if m == nil {
		return false, false
	}
	for _, r := range specRangeRe.FindAllStringSubmatch(m[1], -1) {
		a, errA := strconv.Atoi(r[1])
		b, errB := a, error(nil)
		if r[2] != "" {
			b, errB = strconv.Atoi(r[2])
		}
		if errA == nil && errB == nil && a <= n && n <= b {
			return true, true
		}
	}
	return true, false
}

// mockStatesMarker starts the line that opens the Mock states list.
const mockStatesMarker = "**Mock states**"

// SpecGroupBlock returns the block of the group heading whose `(stories A to
// B[, C][, D to E ...])` parts (ranges or single numbers) hold n, word for word: the heading and everything
// up to the next group heading or the Mock states list. A group heading is a
// line outside any list that ends in the ranges; list lines and indented lines
// never count.
func SpecGroupBlock(section string, n int) (string, bool) {
	lines := strings.Split(section, "\n")
	start := -1
	for i, l := range lines {
		heading, holds := groupHeadingHolds(l, n)
		if start >= 0 && (heading || strings.HasPrefix(l, mockStatesMarker)) {
			return strings.TrimRight(strings.Join(lines[start:i], "\n"), "\n"), true
		}
		if holds && start < 0 {
			start = i
		}
	}
	if start < 0 {
		return "", false
	}
	return strings.TrimRight(strings.Join(lines[start:], "\n"), "\n"), true
}

// SpecVerificationEntry returns story n's entry of a Verification section: a
// numbered item n when there is one, else the group block holding n.
func SpecVerificationEntry(section string, n int) (string, bool) {
	if item, ok := SpecListItem(section, n); ok {
		return item, true
	}
	return SpecGroupBlock(section, n)
}

// SpecMockLine returns the bullet of the section's `**Mock states**` list
// whose fields (split on commas and middle dots) include state, word for word.
func SpecMockLine(section, state string) (string, bool) {
	lines := strings.Split(section, "\n")
	inList := false
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		if strings.HasPrefix(l, mockStatesMarker) {
			inList = true
			continue
		}
		if !inList || !strings.HasPrefix(l, "- ") {
			continue
		}
		end := continuation(lines, i)
		item := strings.Join(lines[i:end], "\n")
		flat := strings.Join(strings.Fields(strings.TrimPrefix(item, "- ")), " ")
		for _, f := range strings.FieldsFunc(flat, func(r rune) bool { return r == ',' || r == '·' }) {
			if strings.Trim(strings.TrimSpace(f), "`") == state {
				return item, true
			}
		}
		i = end - 1
	}
	return "", false
}

// EscapePlaceholders writes every `{{` as `\{{` so publish leaves quoted
// placeholders alone.
func EscapePlaceholders(s string) string {
	return strings.ReplaceAll(s, "{{", `\{{`)
}
