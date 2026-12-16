package schema

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// ResultsHeading is the verify ticket section with one line per checked unit,
// and the findings below the lines.
const ResultsHeading = "Results"

// StoryResult is the outcome of one verify unit at one commit.
type StoryResult struct {
	Unit    string
	Verdict string // pass, fail or unchecked
	Note    string // covering check, failure or reason
	Commit  string
	// MockLabel names the "## Results" line of a Mock states unit, which has
	// one line per mock, state and width.
	MockLabel string
}

var (
	resultVerdict = regexp.MustCompile(`^(pass|fail|unchecked)\b`)
	resultLine    = regexp.MustCompile(`^- (Story [1-9][0-9]*[a-z]?|Mock .+?): (pass|fail|unchecked)\b`)
)

// VerifiedAddCommand is the command a verify agent runs to record one verdict
// for the ticket at path. Prompts to verify agents use it, so none asks for a
// hand-written line.
func VerifiedAddCommand(path string) string {
	return "gx tickets verified add " + shellQuote(path) +
		" --unit '<unit key>' --verdict pass|fail|unchecked --note '<note>'" +
		" (for a \"Mock states\" unit, add --mock-label 'Mock <mock path> <state> <width>')"
}

// VerifiedAddUnitCommand is the record command printed at the end of one unit's
// block in a verify body. The ticket stays the literal <addr>: addresses are
// unknown when bodies are written. A Mock states unit also gets the label template.
func VerifiedAddUnitCommand(unit string, mock bool) string {
	cmd := "gx tickets verified add <addr> --unit " + shellQuote(unit) +
		" --verdict <pass|fail|unchecked> --note '<note>'"
	if mock {
		cmd += " --mock-label 'Mock <mock path> <state> <width>'"
	}
	return cmd
}

func shellQuote(s string) string {
	if !strings.ContainsAny(s, " \t'\"\\$`") {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// RecordResult writes r into body's "## Results" and "## Verified" sections,
// replacing the unit's earlier line and live entry. A refused r returns body
// unchanged.
func RecordResult(body string, r StoryResult) (string, error) {
	unit, note, label := oneLine(r.Unit), oneLine(r.Note), oneLine(r.MockLabel)
	switch {
	case unit == "":
		return body, fmt.Errorf("unit is blank")
	case note == "":
		return body, fmt.Errorf("note is blank")
	case !slices.Contains([]string{"pass", "fail", "unchecked"}, r.Verdict):
		return body, fmt.Errorf("invalid verdict %q: want pass, fail or unchecked", r.Verdict)
	}
	if strings.HasPrefix(unit, MockStatesKey("")) {
		if !strings.HasPrefix(label, "Mock ") {
			return body, fmt.Errorf("unit %q needs a mock label: Mock <mock path> <state> <width>", unit)
		}
	} else if label != "" {
		return body, fmt.Errorf("a mock label is only for a Mock states unit, not %q", unit)
	} else {
		label = unit
	}

	e := VerifiedEntry{Story: unit, Verdict: r.Verdict, Commit: r.Commit}
	if r.Verdict == "unchecked" {
		// "—" separates the key from the verdict, so a reason must not hold it.
		e.Verdict += " " + strings.ReplaceAll(note, "—", "-")
	}
	if err := ValidateVerifiedKeys(body, e.line()); err != nil {
		return body, err
	}
	body = upsertVerified(body, e)
	return upsertResult(body, label, "- "+label+": "+r.Verdict+", "+note), nil
}

// upsertVerified puts e in place of its unit's live entries, or last. Every
// other line stays.
func upsertVerified(body string, e VerifiedEntry) string {
	var lines []string
	placed := false
	for _, line := range sectionLines(body, VerifiedHeading) {
		old := ParseVerified(SetSection("", VerifiedHeading, line))
		if len(old) == 0 || old[0].History || old[0].Story != e.Story {
			lines = append(lines, line)
		} else if !placed {
			lines = append(lines, e.line())
			placed = true
		}
	}
	if !placed {
		lines = append(lines, e.line())
	}
	return SetSection(body, VerifiedHeading, strings.Join(lines, "\n"))
}

// upsertResult replaces label's result line with line. A new label goes after
// the last result line, so the findings stay below.
func upsertResult(body, label, line string) string {
	lines := sectionLines(body, ResultsHeading)
	at := 0
	for i, l := range lines {
		// The verdict is required, so a finding that starts with the label stays.
		if rest, ok := strings.CutPrefix(l, "- "+label+": "); ok && resultVerdict.MatchString(rest) {
			lines[i] = line
			return SetSection(body, ResultsHeading, strings.Join(lines, "\n"))
		}
		if resultLine.MatchString(l) {
			at = i + 1
		}
	}
	if at == 0 && len(lines) > 0 {
		lines = append([]string{""}, lines...)
	}
	lines = slices.Insert(lines, at, line)
	return SetSection(body, ResultsHeading, strings.Join(lines, "\n"))
}

// sectionLines returns the lines of body's "## heading" section, none when it is
// missing or empty.
func sectionLines(body, heading string) []string {
	s := Section(body, heading)
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}
