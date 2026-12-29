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
	// perStateUnit is "<mock file>, <state>, <width>, parts: <parts>".
	perStateUnit = regexp.MustCompile("^`?([^`,\\s]+)`?,\\s*`?([^`,\\s]+)`?,\\s*([^,]*),\\s*parts:\\s*(.*)$")
	widthAfter   = regexp.MustCompile("^\\s*`?(\\d+)")
)

// bareWidth says the width of a per-state line stands alone, at most wrapped in
// backticks. A line with more there (a note) is no Unit, though Misses still
// checks its names.
func bareWidth(width string) bool {
	return !strings.Contains(strings.TrimSuffix(strings.TrimPrefix(width, "`"), "`"), "`")
}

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
		m := perStateUnit.FindStringSubmatch(text)
		perState = perState || m != nil && bareWidth(m[3])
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
	listed, wantParts := parseSection(projectDir, schema.Section(body, mockCheckSection))
	for _, l := range listed {
		switch {
		case l.oldForm:
			l.Parts = wantParts
			old = append(old, l.Unit)
		case !l.noteInWidth:
			units = append(units, l.Unit)
		}
	}
	return append(units, old...)
}

// listedUnit is a Unit as its line wrote it.
type listedUnit struct {
	Unit
	noteInWidth bool // per-state form: see bareWidth
	oldForm     bool // a state of a "States:" line, without parts
	ownPath     bool // old form: the state's ";" segment names File
}

// parseSection is the units a "## Mock check" section lists, in line order, and
// the parts its old-form lines build, which stand even when no state is listed.
func parseSection(projectDir, section string) (listed []listedUnit, wantParts []string) {
	var refs []string
	for _, l := range CheckLines(strings.ReplaceAll(section, ticketsRootExpr, rootToken)) {
		line := l.Text
		if m := perStateUnit.FindStringSubmatch(line); m != nil {
			width := NormalizeWidth(strings.Trim(m[3], "` "))
			unit := Unit{mockPath(projectDir, trimRef(m[1])), m[2], width, partNames(m[4])}
			note := !bareWidth(m[3])
			listed = append(listed, listedUnit{Unit: unit, noteInWidth: note})
			if !note {
				continue
			}
		}
		refs = append(refs, mockRefs(line)...)
		if !l.OldForm {
			continue
		}
		if rest, ok := strings.CutPrefix(line, "States:"); ok {
			listed = append(listed, oldStates(projectDir, rest, refs)...)
		} else if rest, ok := strings.CutPrefix(line, "Parts this ticket builds:"); ok {
			wantParts = append(wantParts, partNames(rest)...)
		}
	}
	return listed, wantParts
}

// oldStates is the units of one old-form "States:" line, without parts.
func oldStates(projectDir, rest string, refs []string) []listedUnit {
	var out []listedUnit
	for segment := range strings.SplitSeq(rest, ";") {
		file, ownPath := "", false
		if len(refs) > 0 {
			file = mockPath(projectDir, refs[0])
		}
		for _, word := range mockWord.FindAllString(segment, -1) {
			if strings.Contains(word, "/") && strings.HasSuffix(trimRef(word), ".html") {
				file, ownPath = mockPath(projectDir, trimRef(word)), true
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
			unit := Unit{File: file, State: name, Width: width}
			out = append(out, listedUnit{Unit: unit, oldForm: true, ownPath: ownPath})
		}
	}
	return out
}
