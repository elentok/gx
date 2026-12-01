package ticketspec

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/elentok/gx/tickets/schema"
)

// DraftMarker stands in for the two agent-written parts of a drafted body.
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
	Scenario string        `yaml:"scenario"`
	Tickets  []DraftTicket `yaml:"tickets"`

	// The rest is only in the stored plan of a Design,
	// `docs/specs/<epic>.tickets.yaml`.

	// Verify is the verify plan, in the format of `gx tickets verify-plan`.
	Verify *VerifyPlan `yaml:"verify"`
	// Claims lists every claim about current code or behaviour in the spec and
	// the plan. WrongClaims and ClaimPasses are written by `gx tickets claims`.
	Claims      []CodeClaim  `yaml:"claims"`
	WrongClaims []WrongClaim `yaml:"wrong_claims"`
	ClaimPasses int          `yaml:"claim_passes"`
}

// DraftTicket is one ticket of a draft plan. MockStates are lines such as
// `$(gx tickets root)/demo/mocks/01.html, calm, 1100px, parts: top-bar`.
type DraftTicket struct {
	Slug  string `yaml:"slug"`
	Title string `yaml:"title"`
	Type  string `yaml:"type"`
	// Writer is the number of the writer subagent that writes the ticket. 0 is
	// the main session.
	Writer         int      `yaml:"writer"`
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
	// Stories are the spec's user stories the ticket covers. Creates are the
	// names (paths, symbols, commands, flows) the ticket adds.
	Stories []string `yaml:"stories"`
	Creates []string `yaml:"creates"`

	// Callers maps an entry or changed symbol to its caller list, already
	// labelled; `draft` fills it in, the plan file does not.
	Callers map[string]string `yaml:"-"`
	// SeamFacts are printed lines under Test seams. Consumers and FieldTests
	// map a changed field to its non-test and test mentions.
	SeamFacts []string `yaml:"-"`
	// Facts are the verified claims of the ticket; `draft` fills them in.
	Facts      []string          `yaml:"-"`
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
	p, err := DecodeDraftPlan(data)
	if err != nil {
		return p, err
	}
	return p, errors.Join(p.Problems()...)
}

// DecodeDraftPlan reads a draft plan, rejecting unknown fields, and fills in
// the default ticket type. Problems says whether its content is usable.
func DecodeDraftPlan(data []byte) (DraftPlan, error) {
	var p DraftPlan
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&p); err != nil {
		return p, fmt.Errorf("draft plan: %w", err)
	}
	for i := range p.Tickets {
		if p.Tickets[i].Type == "" {
			p.Tickets[i].Type = string(schema.TypeImplement)
		}
	}
	return p, nil
}

// Problems lists what is wrong with the plan's tickets, writer groups and claim
// list.
func (p DraftPlan) Problems() []error {
	var errs []error
	if len(p.Tickets) == 0 {
		errs = append(errs, errors.New("draft plan has no tickets"))
	}
	seen := map[string]bool{}
	for i, t := range p.Tickets {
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
	return append(errs, claimErrors(p)...)
}

// CreatesName reports whether the ticket slug, or a ticket it waits on, adds name.
func (p DraftPlan) CreatesName(slug, name string) bool {
	return created(name)(p.PlannedNames(slug))
}

// PlannedNames is the text that marks as created every name that the ticket
// slug, or a ticket it waits on, adds. An empty slug takes every ticket's.
func (p DraftPlan) PlannedNames(slug string) string {
	bySlug := map[string]DraftTicket{}
	for _, t := range p.Tickets {
		bySlug[t.Slug] = t
	}
	var b strings.Builder
	seen := map[string]bool{}
	var visit func(string)
	visit = func(s string) {
		if seen[s] {
			return
		}
		seen[s] = true
		for _, name := range bySlug[s].Creates {
			fmt.Fprintf(&b, "new %s\n", name)
		}
		for _, ref := range bySlug[s].BlockedBy {
			visit(ref)
		}
	}
	if slug != "" {
		visit(slug)
		return b.String()
	}
	for _, t := range p.Tickets {
		visit(t.Slug)
	}
	return b.String()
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

// detailsHeading starts the writer's own text under a generated section.
const detailsHeading = "### Details"

// WriterParts are the parts of a drafted body that its writer owns. A re-run of
// draft keeps them; it rewrites everything else.
type WriterParts struct {
	WhatToBuild, Acceptance string
	// SeamDetails and LookDetails stand under "### Details" in Test seams and
	// Where to look.
	SeamDetails, LookDetails string
}

// RenderDraftBody writes the body of t. The command owns the header, Test
// seams, Where to look and Mock check, apart from the writer parts; an empty
// What to build or Acceptance criteria becomes the marker. Plan text has `{{`
// escaped.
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
	if len(t.EntrySymbols)+len(t.ChangedSymbols)+len(t.ChangedFields)+len(t.Stories)+len(t.Creates)+len(t.Facts) == 0 && parts.LookDetails == "" {
		b.WriteString("none — the plan names no entry symbols.\n")
	}
	if len(t.Stories) > 0 {
		fmt.Fprintf(&b, "- Spec user stories: %s\n", EscapePlaceholders(strings.Join(t.Stories, ", ")))
	}
	// Plain text: the writer still marks each new name where the claim lint
	// looks for it.
	if len(t.Creates) > 0 {
		fmt.Fprintf(&b, "- Creates: %s\n", EscapePlaceholders(strings.Join(t.Creates, ", ")))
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

	if len(t.Facts) > 0 {
		b.WriteString("- Verified facts (checked against the code):\n")
		for _, f := range t.Facts {
			fmt.Fprintf(&b, "  - %s\n", EscapePlaceholders(f))
		}
	}

	details(parts.LookDetails)

	if len(t.MockStates) > 0 {
		b.WriteString("\n## Mock check\n\n")
		if scenario != "" {
			fmt.Fprintf(&b, "Fixture scenario: %s\n\n", EscapePlaceholders(scenario))
		}
		for _, m := range t.MockStates {
			fmt.Fprintf(&b, "- %s\n", EscapePlaceholders(m))
		}
	}

	fmt.Fprintf(&b, "\n## Acceptance criteria\n\n%s\n", agent(parts.Acceptance))
	return b.String()
}

// ParseWriterParts returns the writer parts of an earlier body, with the marker
// counted as unwritten.
func ParseWriterParts(body string) WriterParts {
	keep := func(s string) string {
		if s == DraftMarker {
			return ""
		}
		return s
	}
	// A "### Details" line inside a code fence is text, not the heading.
	details := func(section string) string {
		fenced := false
		lines := strings.Split(schema.Section(body, section), "\n")
		for i, line := range lines {
			switch trimmed := strings.TrimSpace(line); {
			case strings.HasPrefix(trimmed, "```"):
				fenced = !fenced
			case !fenced && trimmed == detailsHeading:
				return strings.TrimSpace(strings.Join(lines[i+1:], "\n"))
			}
		}
		return ""
	}
	return WriterParts{
		WhatToBuild: keep(schema.Section(body, "What to build")),
		Acceptance:  keep(schema.Section(body, "Acceptance criteria")),
		SeamDetails: details("Test seams"),
		LookDetails: details("Where to look"),
	}
}

// ManifestRow is one manifest entry that a command writes.
type ManifestRow struct {
	Slug      string   `yaml:"slug"`
	Type      string   `yaml:"type"`
	BlockedBy []string `yaml:"blocked_by,omitempty"`
	Window    int      `yaml:"expected_context_window"`
	Body      string   `yaml:"body"`
}

// AppendDraftManifest returns manifest with the draft rows of an earlier run
// replaced by rows, plus the body files of the dropped rows that rows no longer
// name. Rows of other commands stay.
func AppendDraftManifest(manifest []byte, rows []ManifestRow) (out []byte, removedBodies []string, err error) {
	isDraft := func(body string) bool { return strings.HasPrefix(body, DraftBodyPrefix) }
	out, dropped, err := dropRows(manifest, func(_, body string) bool { return isDraft(body) })
	if err != nil {
		return nil, nil, err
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
	out, err = appendRows(out, rows)
	return out, removedBodies, err
}
