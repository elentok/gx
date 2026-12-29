// Package mocklist reads the `**Mock states**` list of a spec's Verification
// section.
package mocklist

import (
	"slices"
	"strings"
)

// Marker starts the line that opens the list.
const Marker = "**Mock states**"

// BlockEnd reads the lines after lines[i] that belong to the same block:
// indented lines, and blank lines followed by an indented line. It returns the
// index of the first line outside the block.
func BlockEnd(lines []string, i int) int {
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

// items returns the bullets of the list, word for word. Prose after a bullet
// ends the list, so that later bullet lists of the section are not read as mock
// states.
func items(section string) []string {
	lines := strings.Split(section, "\n")
	var out []string
	inList, seen := false, false
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		switch {
		case strings.HasPrefix(l, Marker):
			inList, seen = true, false
		case !inList:
		case strings.HasPrefix(l, "- "):
			end := BlockEnd(lines, i)
			out = append(out, strings.Join(lines[i:end], "\n"))
			seen = true
			i = end - 1
		case seen && strings.TrimSpace(l) != "":
			inList = false
		}
	}
	return out
}

// hasState reports whether one of the bullet's fields (split on commas and
// middle dots) is state.
func hasState(item, state string) bool {
	flat := strings.Join(strings.Fields(strings.TrimPrefix(item, "- ")), " ")
	fields := strings.FieldsFunc(flat, func(r rune) bool { return r == ',' || r == '·' })
	return slices.ContainsFunc(fields, func(f string) bool {
		return strings.Trim(strings.TrimSpace(f), "`") == state
	})
}

// Lines returns every bullet of the section's list that has state as a field.
func Lines(section, state string) []string {
	return slices.DeleteFunc(items(section), func(item string) bool { return !hasState(item, state) })
}

// Uncovered returns the bullets of the section's list that none of states name.
func Uncovered(section string, states []string) []string {
	return slices.DeleteFunc(items(section), func(item string) bool {
		return slices.ContainsFunc(states, func(state string) bool { return hasState(item, state) })
	})
}
