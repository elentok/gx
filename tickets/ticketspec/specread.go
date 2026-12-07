package ticketspec

import (
	"regexp"
	"slices"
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
func SpecListItem(section, n string) (string, bool) {
	lines := strings.Split(section, "\n")
	for i, l := range lines {
		m := specItemRe.FindStringSubmatch(l)
		if m == nil || m[1] != n {
			continue
		}
		return strings.Join(lines[i:continuation(lines, i)], "\n"), true
	}
	return "", false
}

// specGroupPart is one range or single story number of a group heading.
const specGroupPart = `(?:\d+ to \d+|\d+[a-z]?)`

var (
	// specGroupRe matches `(stories A to B[, C][, D to E ...][, including ...])`
	// (or `(story A)`) at the end of a line; group 1 holds the parts and group 2
	// the including list.
	specGroupRe = regexp.MustCompile(`\(stor(?:ies|y) (` + specGroupPart + `(?:, ` + specGroupPart + `)*)(?:, including ([^)]*))?\)\s*$`)
	// specLetteredRe finds the lettered stories of an including list.
	specLetteredRe = regexp.MustCompile(`\b\d+[a-z]\b`)
)

// isListOrIndentedLine reports whether l is a list item or an indented line,
// which never counts as a group heading.
func isListOrIndentedLine(l string) bool {
	return strings.HasPrefix(l, " ") || strings.HasPrefix(l, "\t") || specItemRe.MatchString(l) ||
		strings.HasPrefix(l, "- ") || strings.HasPrefix(l, "* ")
}

// groupHold is how a line relates to a story.
type groupHold int

const (
	notHeading    groupHold = iota
	headingOnly             // a group heading that does not hold the story
	holdsStory              // by a range, or by a plain single number
	namesLettered           // names a lettered story itself; beats a range
)

// groupHeadingHolds reports how l holds story. A range holds a lettered story
// when its number is inside; a single number does not.
func groupHeadingHolds(l, story string) groupHold {
	if isListOrIndentedLine(l) {
		return notHeading
	}
	m := specGroupRe.FindStringSubmatch(l)
	if m == nil {
		return notHeading
	}
	number := strings.TrimRight(story, "abcdefghijklmnopqrstuvwxyz")
	lettered := number != story
	parts := strings.Split(m[1], ", ")
	if lettered && (slices.Contains(parts, story) || slices.Contains(specLetteredRe.FindAllString(m[2], -1), story)) {
		return namesLettered
	}
	n, err := strconv.Atoi(number)
	for _, part := range parts {
		from, to, isRange := strings.Cut(part, " to ")
		if !isRange {
			if part == story {
				return holdsStory
			}
			continue
		}
		a, errA := strconv.Atoi(from)
		b, errB := strconv.Atoi(to)
		if err == nil && errA == nil && errB == nil && a <= n && n <= b {
			return holdsStory
		}
	}
	return headingOnly
}

// mockStatesMarker starts the line that opens the Mock states list.
const mockStatesMarker = "**Mock states**"

// SpecGroupBlock returns the block of the group heading that holds story n, word
// for word: the heading and everything up to the next group heading or the Mock
// states list. A heading that names a lettered story wins over an earlier range.
// A group heading is a line outside any list that ends in the ranges; list lines
// and indented lines never count.
func SpecGroupBlock(section, n string) (string, bool) {
	lines := strings.Split(section, "\n")
	start, best := -1, headingOnly
	for i, l := range lines {
		if hold := groupHeadingHolds(l, n); hold > best {
			start, best = i, hold
		}
	}
	if start < 0 {
		return "", false
	}
	end := start + 1
	for end < len(lines) && groupHeadingHolds(lines[end], n) == notHeading && !strings.HasPrefix(lines[end], mockStatesMarker) {
		end++
	}
	return strings.TrimRight(strings.Join(lines[start:end], "\n"), "\n"), true
}

// SpecVerificationEntry returns story n's entry of a Verification section: a
// numbered item n when there is one, else the group block holding n.
func SpecVerificationEntry(section, n string) (string, bool) {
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
