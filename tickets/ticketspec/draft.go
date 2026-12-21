package ticketspec

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/elentok/gx/tickets/schema"
)

// DraftMarker stands in for an unwritten agent part of a drafted body.
// lint-claims and publish refuse a body that still has one.
const DraftMarker = "<!-- TODO -->"

// DraftBodyPrefix starts the body file name of every ticket `draft` writes, so
// a re-run can tell its own manifest rows from the rows of other commands.
const DraftBodyPrefix = "draft-body-"

// HasDraftMarker reports whether body still holds an unwritten agent part.
func HasDraftMarker(body string) bool { return strings.Contains(body, DraftMarker) }

// DraftPlan is the input of `gx tickets draft`.
type DraftPlan struct {
	// Scenario is the fixture scenario named in every Mock check section.
	Scenario string `yaml:"scenario"`
	// NoSplitReason keeps a plan above the size limit in one epic.
	NoSplitReason string        `yaml:"no_split_reason"`
	Tickets       []DraftTicket `yaml:"tickets"`
	// Slices splits the plan, in Slice order.
	Slices []DraftSlice `yaml:"slices"`
}

// DraftTicket is one ticket of a draft plan. MockStates are lines such as
// `$(gx tickets root)/demo/mocks/01.html, calm, 1100px, parts: top-bar`.
type DraftTicket struct {
	Slug  string `yaml:"slug"`
	Title string `yaml:"title"`
	Type  string `yaml:"type"`
	// Writer is the number of the writer subagent that writes the ticket. 0 is
	// the main session.
	Writer int `yaml:"writer"`
	// Area names a block of the map's code-areas section, or NoArea.
	Area           string   `yaml:"area"`
	BlockedBy      []string `yaml:"blocked_by"`
	Window         int      `yaml:"window"`
	EntrySymbols   []string `yaml:"entry_symbols"`
	TestFiles      []string `yaml:"test_files"`
	MockStates     []string `yaml:"mock_states"`
	ChangedSymbols []string `yaml:"changed_symbols"`
	ChangedFields  []string `yaml:"changed_fields"`
	// MakeTargets must exist in the Makefile; Helpers are Go symbols whose
	// declaration and comment are printed; Migrations asks for the highest
	// migration number; Playwright checks one -g pattern per flow file.
	MakeTargets []string          `yaml:"make_targets"`
	Helpers     []string          `yaml:"helpers"`
	Migrations  bool              `yaml:"migrations"`
	Playwright  []PlaywrightCheck `yaml:"playwright"`

	// Callers maps an entry or changed symbol to its caller list, already
	// labelled; `draft` fills it in, the plan file does not.
	Callers map[string]string `yaml:"-"`
	// AreaPointers is the map's block of Area; ApplyCodeAreas fills it in.
	AreaPointers string `yaml:"-"`
	// SeamFacts are printed lines under Test seams. Consumers and FieldTests
	// map a changed field to its non-test and test mentions.
	SeamFacts  []string          `yaml:"-"`
	Consumers  map[string]string `yaml:"-"`
	FieldTests map[string]string `yaml:"-"`
}

// PlaywrightCheck names a flow file, the flow numbers to run and the -g pattern.
type PlaywrightCheck struct {
	File  string `yaml:"file"`
	Flows []int  `yaml:"flows"`
	Grep  string `yaml:"grep"`
}

// BodyFileName is the body file written next to the manifest.
func (t DraftTicket) BodyFileName() string { return DraftBodyPrefix + t.Slug + ".md" }

// ParseDraftPlan reads a draft plan and reports every problem.
func ParseDraftPlan(data []byte) (DraftPlan, error) {
	var p DraftPlan
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&p); err != nil {
		return p, fmt.Errorf("draft plan: %w", err)
	}
	var errs []error
	if len(p.Tickets) == 0 {
		errs = append(errs, errors.New("draft plan has no tickets"))
	}
	seen := map[string]bool{}
	for i := range p.Tickets {
		t := &p.Tickets[i]
		if t.Type == "" {
			t.Type = string(schema.TypeImplement)
		}
		switch {
		case !manifestSlugRe.MatchString(t.Slug):
			errs = append(errs, fmt.Errorf("ticket %d: slug %q must match [a-z][a-z0-9-]*", i+1, t.Slug))
		case seen[t.Slug]:
			errs = append(errs, fmt.Errorf("duplicate slug %q", t.Slug))
		}
		seen[t.Slug] = true
		if strings.TrimSpace(t.Title) == "" {
			errs = append(errs, fmt.Errorf("%s: title is required", t.Slug))
		}
	}
	errs = append(errs, writerErrors(p.Tickets)...)
	if err := errors.Join(errs...); err != nil {
		return p, err
	}
	return p, nil
}

const (
	// MaxTicketsPerWriter keeps a writer's context small.
	MaxTicketsPerWriter = 3
	// MinTicketsForWriters is the number of agent-written tickets from which
	// writers are used; under it the main session writes the bodies.
	MinTicketsForWriters = 4
)

// writerErrors checks the plan's writer groups. Verify tickets are not
// agent-written: they need no writer and do not count towards the minimum.
func writerErrors(plan []DraftTicket) []error {
	agentWritten := 0
	for _, t := range plan {
		if t.Type != string(schema.TypeVerify) {
			agentWritten++
		}
	}
	var errs []error
	fail := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }
	groups := map[int][]string{}
	var order []int
	for _, t := range plan {
		switch {
		case t.Writer < 0:
			fail("%s: writer %d must be 1 or more", t.Slug, t.Writer)
		case t.Writer > 0 && agentWritten < MinTicketsForWriters:
			fail("%s: remove `writer`: under %d agent-written tickets the main session writes them", t.Slug, MinTicketsForWriters)
		case t.Writer == 0 && agentWritten >= MinTicketsForWriters && t.Type != string(schema.TypeVerify):
			fail("%s: name its `writer`: from %d agent-written tickets every one has a writer", t.Slug, MinTicketsForWriters)
		case t.Writer > 0:
			if groups[t.Writer] == nil {
				order = append(order, t.Writer)
			}
			groups[t.Writer] = append(groups[t.Writer], t.Slug)
		}
	}
	for _, w := range order {
		if n := len(groups[w]); n > MaxTicketsPerWriter {
			fail("writer %d has %d tickets (%s); the limit is %d", w, n, strings.Join(groups[w], ", "), MaxTicketsPerWriter)
		}
	}
	return errs
}

// detailsHeading and stylingFactsHeading start the writer's own text under a
// generated section.
const (
	detailsHeading      = "### Details"
	stylingFactsHeading = "### Styling facts"
)

// WriterParts are the parts of a drafted body that its writer owns. A re-run of
// draft keeps them; it rewrites everything else.
type WriterParts struct {
	WhatToBuild, Acceptance string
	// SeamDetails and LookDetails stand under "### Details" in Test seams and
	// Where to look.
	SeamDetails, LookDetails string
	// StylingFacts stands under "### Styling facts" at the end of Mock check.
	StylingFacts string
}

// splitHeading splits section content at the line heading; a heading inside a
// code fence is text. found is false when the heading line is not there.
func splitHeading(content, heading string) (before, after string, found bool) {
	fenced := false
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		switch trimmed := strings.TrimSpace(line); {
		case strings.HasPrefix(trimmed, "```"):
			fenced = !fenced
		case !fenced && trimmed == heading:
			return strings.TrimSpace(strings.Join(lines[:i], "\n")), strings.TrimSpace(strings.Join(lines[i+1:], "\n")), true
		}
	}
	return "", "", false
}

// RenderDraftBody writes the body of t. The command owns the header, Test
// seams, Where to look and Mock check, apart from the writer parts; an empty
// What to build, Acceptance criteria or Styling facts (only with a Mock check)
// becomes the marker. Plan text has `{{` escaped.
func RenderDraftBody(t DraftTicket, scenario string, parts WriterParts) string {
	agent := func(s string) string {
		if s == "" {
			return DraftMarker
		}
		return s
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n## What to build\n\n%s\n", EscapePlaceholders(t.Title), agent(parts.WhatToBuild))

	details := func(s string) {
		if s != "" {
			fmt.Fprintf(&b, "\n%s\n\n%s\n", detailsHeading, s)
		}
	}

	b.WriteString("\n## Test seams\n\n")
	if len(t.TestFiles) == 0 && parts.SeamDetails == "" {
		b.WriteString("none — the plan names no test files.\n")
	}
	list := func(items []string) {
		for _, it := range items {
			fmt.Fprintf(&b, "- `%s`\n", EscapePlaceholders(it))
		}
	}
	list(t.TestFiles)
	for _, f := range t.SeamFacts {
		fmt.Fprintf(&b, "- %s\n", EscapePlaceholders(f))
	}

	details(parts.SeamDetails)

	b.WriteString("\n## Where to look\n\n")
	if len(t.EntrySymbols)+len(t.ChangedSymbols)+len(t.ChangedFields) == 0 && parts.LookDetails == "" {
		b.WriteString("none — the plan names no entry symbols.\n")
	}
	for _, g := range []struct {
		label string
		items []string
	}{{"Entry points", t.EntrySymbols}, {"Changed symbols", t.ChangedSymbols}, {"Changed fields", t.ChangedFields}} {
		if len(g.items) == 0 {
			continue
		}
		fmt.Fprintf(&b, "- %s:\n", g.label)
		for _, it := range g.items {
			fmt.Fprintf(&b, "  - `%s`\n", EscapePlaceholders(it))
			if c, ok := t.Callers[it]; ok {
				fmt.Fprintf(&b, "    - callers (%s)\n", EscapePlaceholders(c))
			}
			if c, ok := t.Consumers[it]; ok {
				fmt.Fprintf(&b, "    - consumers (%s)\n", EscapePlaceholders(c))
				fmt.Fprintf(&b, "    - existing tests mentioning it (%s)\n", EscapePlaceholders(t.FieldTests[it]))
			}
		}
	}

	details(parts.LookDetails)

	if t.AreaPointers != "" {
		fmt.Fprintf(&b, "\n## %s\n\n%s\n", areaPointersHeading, EscapePlaceholders(t.AreaPointers))
	}

	if len(t.MockStates) > 0 {
		b.WriteString("\n## Mock check\n\n")
		if scenario != "" {
			fmt.Fprintf(&b, "Fixture scenario: %s\n\n", EscapePlaceholders(scenario))
		}
		for _, m := range t.MockStates {
			fmt.Fprintf(&b, "- %s\n", EscapePlaceholders(m))
		}
		fmt.Fprintf(&b, "\n%s\n\n%s\n", stylingFactsHeading, agent(parts.StylingFacts))
	}

	fmt.Fprintf(&b, "\n## Acceptance criteria\n\n%s\n", agent(parts.Acceptance))
	return b.String()
}

// ParseWriterParts returns the writer parts of an earlier body, with the marker
// counted as unwritten. ParseWriterFileParts reads a writer file: a section with
// no line heading at all is read whole as the writer's text.
func ParseWriterParts(body string) WriterParts     { return parseParts(body, false) }
func ParseWriterFileParts(file string) WriterParts { return parseParts(file, true) }

func parseParts(body string, wholeWithoutHeading bool) WriterParts {
	var parts WriterParts
	for section, p := range writerPartTable {
		text := schema.Section(body, section)
		if _, after, found := splitHeading(text, p.heading); p.heading != "" && (found || !wholeWithoutHeading) {
			text = after
		}
		if p.marker && text == DraftMarker {
			text = ""
		}
		*p.field(&parts) = text
	}
	return parts
}

// writerPartTable declares each writer part once, by section: the line heading
// it is read from ("" reads the whole section), whether the marker counts as
// unwritten, and its field.
var writerPartTable = map[string]struct {
	heading string
	marker  bool
	field   func(*WriterParts) *string
}{
	"What to build":       {"", true, func(p *WriterParts) *string { return &p.WhatToBuild }},
	"Test seams":          {detailsHeading, false, func(p *WriterParts) *string { return &p.SeamDetails }},
	"Where to look":       {detailsHeading, false, func(p *WriterParts) *string { return &p.LookDetails }},
	"Mock check":          {stylingFactsHeading, true, func(p *WriterParts) *string { return &p.StylingFacts }},
	"Acceptance criteria": {"", true, func(p *WriterParts) *string { return &p.Acceptance }},
}

// ManifestRow is one manifest entry that a command writes.
type ManifestRow struct {
	Slug      string   `yaml:"slug"`
	Type      string   `yaml:"type"`
	BlockedBy []string `yaml:"blocked_by,omitempty"`
	Slice     int      `yaml:"slice,omitempty"`
	Window    int      `yaml:"expected_context_window"`
	Body      string   `yaml:"body"`
}

// AppendDraftManifest returns manifest with the draft rows of an earlier run
// replaced by rows and its split by split, plus the body files of the dropped
// rows that rows no longer name. Rows of other commands stay, except the verify
// rows of a Slice that split changed: rerun lists those Slices' epics (empty for
// an unnamed one).
func AppendDraftManifest(manifest []byte, split ManifestSplit, rows []ManifestRow) (out []byte, removedBodies, rerun []string, err error) {
	var old ManifestSplit
	if doc, _, err := parseEntryList(manifest); err == nil && isMappingForm(doc) {
		if err := doc.Content[0].Decode(&old); err != nil {
			return nil, nil, nil, err
		}
	}
	out, dropped, err := dropRows(manifest, func(row *yaml.Node, body string) bool {
		if strings.HasPrefix(body, DraftBodyPrefix) {
			return true
		}
		if !strings.HasPrefix(body, verifyBodyPrefix) {
			return false
		}
		epic, keep := redraftVerifyRow(old, split, row)
		if !keep && !slices.Contains(rerun, epic) {
			rerun = append(rerun, epic)
		}
		return !keep
	})
	if err != nil {
		return nil, nil, nil, err
	}
	for _, d := range dropped {
		keep := false
		for _, r := range rows {
			keep = keep || r.Body == d
		}
		if !keep {
			removedBodies = append(removedBodies, d)
		}
	}
	if out, err = appendRows(out, rows); err != nil {
		return nil, nil, nil, err
	}
	out, err = setSplit(out, split)
	return out, removedBodies, rerun, err
}

// redraftVerifyRow reports whether a verify row survives the change from old to
// split, moving its `slice` to the Slice's new position. Between two plans of one
// Slice it always does. In a split it needs a Slice with the same epic and
// stories. epic names the row's old Slice.
func redraftVerifyRow(old, split ManifestSplit, row *yaml.Node) (epic string, keep bool) {
	wasSplit, isSplit := len(old.Slices) > 1, len(split.Slices) > 1
	n := rowSlice(row)
	switch {
	case !wasSplit && len(old.Slices) == 1:
		epic = old.Slices[0].Epic
	case wasSplit && n > 0 && n <= len(old.Slices):
		epic = old.Slices[n-1].Epic
	}
	if !wasSplit || !isSplit {
		return epic, wasSplit == isSplit
	}
	if n < 1 || n > len(old.Slices) {
		return epic, false
	}
	sorted := func(s []string) []string { return slices.Sorted(slices.Values(s)) }
	for i, s := range split.Slices {
		if s.Epic == epic && slices.Equal(sorted(s.Stories), sorted(old.Slices[n-1].Stories)) {
			rowValue(row, "slice").Value = strconv.Itoa(i + 1)
			return epic, true
		}
	}
	return epic, false
}
