package schema

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Optional, additive body sections: a ticket without them parses as before.
const (
	VerifiedHeading         = "Verified"
	IterationSummaryHeading = "Iteration summaries"
	SpecDeviationsHeading   = "Spec deviations"
	PersonOnlyChecksHeading = "Person-only checks"
	// ReviewNotesHeading holds the notes a ticket hands to the mock review.
	ReviewNotesHeading = "Notes for the mock review"

	historyMarker = " [history]"
)

// optionalSections are headings a ticket or epic may lack until the first entry
// is written; reading one that is missing yields nothing instead of an error.
var optionalSections = []string{
	IterationSummaryHeading, StoriesHeading,
	SpecDeviationsHeading, PersonOnlyChecksHeading, ResultsHeading,
	ReviewNotesHeading,
}

// IsOptionalSection reports whether heading is on optionalSections.
func IsOptionalSection(heading string) bool {
	return slices.Contains(optionalSections, heading)
}

// VerifiedEntry is one "## Verified" bullet: a story, the verdict reached and
// the commit that was checked. History entries predate a Start over.
type VerifiedEntry struct {
	Story   string
	Verdict string
	Commit  string
	History bool
}

// bareUnchecked is an `unchecked` verdict with no letter or digit after the word.
var bareUnchecked = regexp.MustCompile(`(?i)^unchecked[^\pL\pN]*$`)

// HasReason reports false only for an `unchecked` verdict that does not say why.
func (e VerifiedEntry) HasReason() bool { return !bareUnchecked.MatchString(e.Verdict) }

// Counts reports whether the entry still stands at head: only a live entry
// with a reason, whose commit equals the worktree HEAD, counts.
func (e VerifiedEntry) Counts(head string) bool {
	return !e.History && e.HasReason() && e.Commit != "" && e.Commit == head
}

func (e VerifiedEntry) line() string {
	l := "- " + oneLine(e.Story) + " — " + oneLine(e.Verdict) + " @ " + oneLine(e.Commit)
	if e.History {
		l += historyMarker
	}
	return l
}

var verifiedLine = regexp.MustCompile(`^- (.*) — (\S+(?: .*)?) @ (\S+)( \[history\])?$`)

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// AppendVerified adds e to body's "## Verified" section, creating it if needed.
func AppendVerified(body string, e VerifiedEntry) string {
	return appendEntry(body, VerifiedHeading, e.line(), "\n")
}

// ParseVerified returns the entries of body's "## Verified" section in order;
// a body without one yields none.
func ParseVerified(body string) []VerifiedEntry {
	var out []VerifiedEntry
	for line := range strings.SplitSeq(Section(body, VerifiedHeading), "\n") {
		m := verifiedLine.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		out = append(out, VerifiedEntry{Story: m[1], Verdict: m[2], Commit: m[3], History: m[4] != ""})
	}
	return out
}

// VerifiedLineFormat is the shape of one "## Verified" line, for prompts.
const VerifiedLineFormat = "- <unit key> — pass|fail|unchecked <reason> @ <sha>"

// ValidateVerifiedKeys refuses "## Verified" content with an `unchecked` line
// that gives no reason, or whose line keys match no unit of body's
// "## Stories". A ticket without Stories has no unit list, so keys are not
// checked. History lines are left alone.
func ValidateVerifiedKeys(body, content string) error {
	units := ParseStories(body)
	var bad, bare []string
	for _, e := range ParseVerified(SetSection("", VerifiedHeading, content)) {
		if e.History {
			continue
		}
		if !e.HasReason() {
			bare = append(bare, e.Story)
		}
		if len(units) > 0 && !slices.Contains(units, e.Story) {
			bad = append(bad, e.Story)
		}
	}
	if len(bare) > 0 {
		return fmt.Errorf("## Verified unit %q is unchecked with no reason (line format: %s)",
			strings.Join(bare, `", "`), VerifiedLineFormat)
	}
	if len(bad) == 0 {
		return nil
	}
	return fmt.Errorf("## Verified has no unit %q; valid keys: %s (line format: %s)",
		strings.Join(bad, `", "`), strings.Join(units, ", "), VerifiedLineFormat)
}

// MarkVerifiedHistory flags every Verified entry as history, so none counts
// after a Start over. A body without the section is returned unchanged.
func MarkVerifiedHistory(body string) string {
	entries := ParseVerified(body)
	if len(entries) == 0 {
		return body
	}
	lines := make([]string, len(entries))
	for i, e := range entries {
		e.History = true
		lines[i] = e.line()
	}
	return SetSection(body, VerifiedHeading, strings.Join(lines, "\n"))
}

// The text of gx's own Iteration summaries entry, shared by its writer and
// IsEmptyGx so the two cannot drift.
const (
	GxSummaryLabel     = "gx"
	GxDidNothing       = "launched the agent and settled the run"
	GxWentWrongNothing = "none recorded"
	GxNone             = "none"
)

// IterationSummary is one "## Iteration summaries" entry.
type IterationSummary struct {
	SessionID string
	Time      time.Time
	Label     string // agent or gx
	Did       string
	WentWrong string
	Decisions string
	Left      string
	// RedFirst and Overrun are written only when set: gx's own entries leave
	// them empty.
	RedFirst string
	Overrun  string // what cost the tokens of a run over its context budget
}

type summaryField struct {
	label string
	field func(*IterationSummary) *string
}

var summaryFields = []summaryField{
	{"Did", func(s *IterationSummary) *string { return &s.Did }},
	{"Went wrong", func(s *IterationSummary) *string { return &s.WentWrong }},
	{"Decisions", func(s *IterationSummary) *string { return &s.Decisions }},
	{"Left", func(s *IterationSummary) *string { return &s.Left }},
}

// optionalSummaryFields follow summaryFields, each written only when set.
var optionalSummaryFields = []summaryField{
	{"Red-first", func(s *IterationSummary) *string { return &s.RedFirst }},
	{"Overrun", func(s *IterationSummary) *string { return &s.Overrun }},
}

var allSummaryFields = slices.Concat(summaryFields, optionalSummaryFields)

func (s IterationSummary) block() string {
	var b strings.Builder
	fmt.Fprintf(&b, "### %s — %s — %s\n", oneLine(s.SessionID), s.Time.UTC().Format(time.RFC3339), oneLine(s.Label))
	for _, f := range summaryFields {
		fmt.Fprintf(&b, "\n- %s: %s", f.label, oneLine(*f.field(&s)))
	}
	for _, f := range optionalSummaryFields {
		if v := *f.field(&s); v != "" {
			fmt.Fprintf(&b, "\n- %s: %s", f.label, oneLine(v))
		}
	}
	return b.String()
}

// AppendIterationSummary adds s to body's "## Iteration summaries" section,
// creating it if needed.
func AppendIterationSummary(body string, s IterationSummary) string {
	return appendEntry(body, IterationSummaryHeading, s.block(), "\n\n")
}

// ParseIterationSummaries returns the entries of body's "## Iteration
// summaries" section in order; a body without one yields none.
func ParseIterationSummaries(body string) []IterationSummary {
	var out []IterationSummary
	var cur *IterationSummary
	for line := range strings.SplitSeq(Section(body, IterationSummaryHeading), "\n") {
		if head, ok := strings.CutPrefix(line, "### "); ok {
			parts := strings.SplitN(head, " — ", 3)
			if len(parts) != 3 {
				cur = nil
				continue
			}
			t, _ := time.Parse(time.RFC3339, parts[1])
			out = append(out, IterationSummary{SessionID: parts[0], Time: t, Label: parts[2]})
			cur = &out[len(out)-1]
			continue
		}
		if cur == nil {
			continue
		}
		for _, f := range allSummaryFields {
			if v, ok := strings.CutPrefix(line, "- "+f.label+":"); ok {
				*f.field(cur) = strings.TrimSpace(v)
			}
		}
	}
	return out
}

// IsEmptyGx reports whether s is a gx entry that records no action and nothing
// wrong.
func (s IterationSummary) IsEmptyGx() bool {
	return s.Label == GxSummaryLabel && s.Did == GxDidNothing &&
		s.WentWrong == GxWentWrongNothing && s.Decisions == GxNone && s.Left == GxNone
}

// WithoutEmptyGxEntries returns the content of an "## Iteration summaries"
// section without its empty gx entries. Text that belongs to no entry stays.
func WithoutEmptyGxEntries(section string) string {
	var kept []string
	var chunk []string
	flush := func() {
		if len(chunk) > 0 && strings.HasPrefix(chunk[0], "### ") {
			// The entry is its heading and bullets; free text may follow it.
			end := 1
			for end < len(chunk) && (strings.TrimSpace(chunk[end]) == "" || isSummaryField(chunk[end])) {
				end++
			}
			entry := ParseIterationSummaries(SetSection("", IterationSummaryHeading, strings.Join(chunk[:end], "\n")))
			if len(entry) == 1 && entry[0].IsEmptyGx() {
				chunk = chunk[end:]
			}
		}
		if text := strings.TrimSpace(strings.Join(chunk, "\n")); text != "" {
			kept = append(kept, text)
		}
		chunk = nil
	}
	for line := range strings.SplitSeq(section, "\n") {
		if strings.HasPrefix(line, "### ") {
			flush()
		}
		chunk = append(chunk, line)
	}
	flush()
	return strings.Join(kept, "\n\n")
}

// isSummaryField reports whether line is one of an entry's own bullets.
func isSummaryField(line string) bool {
	return slices.ContainsFunc(allSummaryFields, func(f summaryField) bool {
		return strings.HasPrefix(line, "- "+f.label+":")
	})
}

// appendEntry appends entry to body's "## heading" section, creating the
// section when body has none. sep separates entries within the section.
func appendEntry(body, heading, entry, sep string) string {
	if !HasSection(body, heading) {
		return SetSection(body, heading, entry)
	}
	existing := Section(body, heading)
	if existing == "" {
		return SetSection(body, heading, entry)
	}
	return SetSection(body, heading, existing+sep+entry)
}
