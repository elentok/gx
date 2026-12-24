package schema

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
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
		" (a \"Mock states\" unit is recorded by `gx tickets mock check`, a terminal mock by `gx tickets mock add --terminal`)"
}

// UnitRecordCommand is the command that records one unit of the verify ticket
// named ticket: `mock check` for a Mock states unit (`mock add --terminal` for a
// terminal mock), `verified add` otherwise.
// Bodies pass the literal <addr>, as addresses are unknown when they are written.
func UnitRecordCommand(ticket, unit string) string {
	if state, ok := strings.CutPrefix(unit, MockStatesKey("")); ok {
		return "gx tickets mock check " + shellQuote(ticket) +
			" (for a terminal mock: gx tickets mock add " + shellQuote(ticket) + " --terminal --mock '<mock path>' --state " + shellQuote(state) +
			" --width <width> --part <part> --verdict <pass|fail|unchecked> --note '<note>'," +
			" and a pass also needs --png twice: the mock shot, then the built shot)"
	}
	return "gx tickets verified add " + shellQuote(ticket) + " --unit " + shellQuote(unit) +
		" --verdict <pass|fail|unchecked> --note '<note>'"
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
	if strings.HasPrefix(unit, MockStatesKey("")) || label != "" {
		return body, fmt.Errorf("a Mock states unit and a mock label are not recorded here (unit %q): record each part with `%s`",
			unit, UnitRecordCommand("<addr>", MockStatesKey("<state>")))
	}
	return recordUnit(body, unit, unit, r.Verdict, note, r.Commit)
}

// recordUnit writes the "## Verified" entry of unit and its "## Results" line
// labelled label.
func recordUnit(body, unit, label, verdict, note, commit string) (string, error) {
	e := VerifiedEntry{Story: unit, Verdict: verdict, Commit: commit}
	if verdict == "unchecked" {
		// "—" separates the key from the verdict, so a reason must not hold it.
		e.Verdict += " " + strings.ReplaceAll(note, "—", "-")
	}
	body = closeUnclosedFence(body)
	if err := ValidateVerifiedKeys(body, e.line()); err != nil {
		return body, err
	}
	body = upsertVerified(body, e)
	return upsertResult(body, label, "- "+label+": "+verdict+", "+note), nil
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

// MockPartResult is one recorded part of a Mock row of a verify ticket.
type MockPartResult struct {
	Part    string
	Verdict string // pass, fail or unchecked
	Note    string
	// Unapproved are the differences of a fail that no approval covers.
	Unapproved []string
}

// MockRowLabel is the "## Results" label of the row of file, state and width.
func MockRowLabel(file, state, width string) string {
	return "Mock " + file + " " + state + " " + width
}

// CheckMockPart refuses a part that is not one of allowed, naming them all.
func CheckMockPart(allowed []string, part string) error {
	if slices.Contains(allowed, part) {
		return nil
	}
	if len(allowed) == 0 {
		return fmt.Errorf("no implement ticket of this epic lists part %q for that mock, state and width", part)
	}
	return fmt.Errorf("part %q is not one the epic's implement tickets list for that mock, state and width (allowed parts: %s)",
		part, strings.Join(allowed, ", "))
}

// MockRowVerdict settles a row from its recorded parts. ok is false until every
// allowed part has a record. The row is pass only when every allowed part is a
// pass or a fail whose differences are all approved; an unapproved fail makes it
// fail, else any unchecked part makes it unchecked.
func MockRowVerdict(allowed []string, got []MockPartResult) (verdict, note string, ok bool) {
	var fails, unchecked []string
	for _, part := range allowed {
		i := slices.IndexFunc(got, func(r MockPartResult) bool { return r.Part == part })
		if i < 0 {
			return "", "", false
		}
		switch r := got[i]; {
		case r.Verdict == "unchecked":
			unchecked = append(unchecked, part+": "+r.Note)
		case r.Verdict == "fail" && len(r.Unapproved) > 0:
			fails = append(fails, r.Unapproved...)
		}
	}
	switch {
	case len(fails) > 0:
		return "fail", strings.Join(fails, "; "), true
	case len(unchecked) > 0:
		return "unchecked", strings.Join(unchecked, "; "), true
	}
	return "pass", fmt.Sprintf("%d parts recorded", len(allowed)), true
}

// RecordMockRow writes the row's "## Results" line and "## Verified" entry for
// the unit of state, replacing the earlier ones.
func RecordMockRow(body, state, label, verdict, note, commit string) (string, error) {
	return recordUnit(body, MockStatesKey(state), label, verdict, oneLine(note), commit)
}

// UnitRange is one item of a story-units list: a number (From == To) or a range.
type UnitRange struct {
	Text     string // the item as written
	From, To int
}

// ParseStoryUnits parses a comma list of positive numbers and ascending
// ranges, such as "1-10,13". One bad item refuses the whole list.
func ParseStoryUnits(s string) ([]UnitRange, error) {
	var out []UnitRange
	for raw := range strings.SplitSeq(s, ",") {
		item := strings.TrimSpace(raw)
		lo, hi, isRange := strings.Cut(item, "-")
		from, err := strconv.Atoi(lo)
		to := from
		if err == nil && isRange {
			to, err = strconv.Atoi(hi)
		}
		if err != nil || from < 1 || to < from {
			return nil, fmt.Errorf("bad --units item %q: want a positive number or an ascending range like 1-10", item)
		}
		out = append(out, UnitRange{Text: item, From: from, To: to})
	}
	return out, nil
}
