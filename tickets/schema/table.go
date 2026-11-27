package schema

import (
	"slices"
	"strings"
)

// TableHeading is the body heading of a verify ticket's story table.
const TableHeading = "Table"

// TableWithoutSummary returns the content of a Table section up to its first
// "###" line (the Summary and what follows belong to the ticket that wrote it).
func TableWithoutSummary(content string) string {
	lines := strings.Split(content, "\n")
	inFence := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
		} else if !inFence && strings.HasPrefix(trimmed, "###") {
			lines = lines[:i]
			break
		}
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// TableRowIDs returns the first cell of every markdown table row in a Table
// section, with whitespace collapsed. Headers, separators, fenced lines and
// everything from the first "###" line on are not rows.
func TableRowIDs(content string) []string {
	var ids []string
	inFence := false
	// header is true while the last id came from the line just above, which a
	// separator then reveals to be a header.
	header := false
	for line := range strings.SplitSeq(TableWithoutSummary(content), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "```") {
			inFence = !inFence
		}
		if inFence || !strings.HasPrefix(line, "|") {
			header = false
			continue
		}
		cell, _, _ := strings.Cut(line[1:], "|")
		id := strings.Join(strings.Fields(cell), " ")
		if strings.Trim(line, "|-: \t") == "" {
			if header {
				ids = ids[:len(ids)-1]
			}
			header = false
			continue
		}
		header = id != ""
		if header {
			ids = append(ids, id)
		}
	}
	return ids
}

// MissingTableRows returns the row ids of the Table section old that updated
// lacks.
func MissingTableRows(old, updated string) []string {
	kept := TableRowIDs(updated)
	return slices.DeleteFunc(TableRowIDs(old), func(id string) bool { return slices.Contains(kept, id) })
}
