package mockmisses

import (
	"regexp"
	"strings"

	"github.com/elentok/gx/tickets/schema"
)

// Unit is one mock file, state and width that a ticket's "## Mock check" lists,
// with the parts it builds there.
type Unit struct {
	File  string // resolved path
	State string
	Width string // digits only: "390" for "390px"
	Parts []string
}

var (
	// perStateUnit is perStateLine with the width kept.
	perStateUnit = regexp.MustCompile("^`?([^`,\\s]+)`?,\\s*`?([^`,\\s]+)`?,\\s*`?([^`,]*?)`?,\\s*parts:\\s*(.*)$")
	widthAfter   = regexp.MustCompile("^\\s*`?(\\d+)")
)

// NormalizeWidth is a width without its unit: "390px" is "390".
func NormalizeWidth(w string) string {
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(w), "px"))
}

// CheckLine is one line of a "## Mock check" section.
type CheckLine struct {
	Raw  string // as written, without the newline
	Text string // without the list bullet
	// OldForm says the line is a "States:" or "Parts this ticket builds:" line
	// that counts. None counts under a "###" (or deeper) heading, where notes
	// stand, nor in a section that has a per-state line.
	OldForm bool
}

// CheckLines is the lines of a "## Mock check" section.
func CheckLines(section string) []CheckLine {
	var lines []CheckLine
	notes, perState := false, false
	for raw := range strings.Lines(section) {
		raw = strings.TrimRight(raw, "\n")
		text := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "-"))
		notes = notes || strings.HasPrefix(text, "###")
		perState = perState || perStateUnit.MatchString(text)
		old := !notes && (strings.HasPrefix(text, "States:") || strings.HasPrefix(text, "Parts this ticket builds:"))
		lines = append(lines, CheckLine{raw, text, old})
	}
	if perState {
		for i := range lines {
			lines[i].OldForm = false
		}
	}
	return lines
}

// Units lists the units body's "## Mock check" section holds, in the per-state
// form ("<file>, <state>, <width>, parts: <parts>") and in the old two-line form
// ("States:" and "Parts this ticket builds:" lines, built in the section's first
// mock file unless a "States:" segment names another path; CheckLine.OldForm
// says which of them count). projectDir is that of the ticket holding body.
func Units(projectDir, body string) []Unit {
	var units, old []Unit
	var wantParts, refs []string
	for _, l := range CheckLines(strings.ReplaceAll(schema.Section(body, mockCheckSection), ticketsRootExpr, rootToken)) {
		line := l.Text
		if m := perStateUnit.FindStringSubmatch(line); m != nil {
			units = append(units, Unit{mockPath(projectDir, trimRef(m[1])), m[2], NormalizeWidth(m[3]), partNames(m[4])})
			continue
		}
		refs = append(refs, mockRefs(line)...)
		if !l.OldForm {
			continue
		}
		if rest, ok := strings.CutPrefix(line, "States:"); ok {
			old = append(old, oldStates(projectDir, rest, refs)...)
		} else if rest, ok := strings.CutPrefix(line, "Parts this ticket builds:"); ok {
			wantParts = append(wantParts, partNames(rest)...)
		}
	}
	for _, u := range old {
		u.Parts = wantParts
		units = append(units, u)
	}
	return units
}

// oldStates is the units of one old-form "States:" line, without parts.
func oldStates(projectDir, rest string, refs []string) []Unit {
	var out []Unit
	for segment := range strings.SplitSeq(rest, ";") {
		file := ""
		if len(refs) > 0 {
			file = mockPath(projectDir, refs[0])
		}
		for _, word := range mockWord.FindAllString(segment, -1) {
			if strings.Contains(word, "/") && strings.HasSuffix(trimRef(word), ".html") {
				file = mockPath(projectDir, trimRef(word))
			}
		}
		for _, idx := range stateName.FindAllStringSubmatchIndex(segment, -1) {
			name := ""
			for _, g := range [][2]int{{idx[2], idx[3]}, {idx[4], idx[5]}} {
				if g[0] >= 0 {
					name = segment[g[0]:g[1]]
				}
			}
			width := ""
			if w := widthAfter.FindStringSubmatch(segment[idx[1]:]); w != nil {
				width = w[1]
			}
			out = append(out, Unit{File: file, State: name, Width: width})
		}
	}
	return out
}
