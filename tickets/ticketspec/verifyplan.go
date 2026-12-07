package ticketspec

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	epicslices "github.com/elentok/gx/tickets/slices"
)

// VerifyPlan is the verify plan the agent writes: one entry per story with
// user-visible behaviour.
type VerifyPlan struct {
	Scenario string      `yaml:"scenario"` // fixture scenario to start; empty means none
	Stories  []PlanStory `yaml:"stories"`
}

// PlanStory is one story's verify items. MockStates are names, so a state
// shared by two stories in a part is counted once.
type PlanStory struct {
	Story       string   `yaml:"story"` // a number with an optional letter: "36", "36a"
	Group       string   `yaml:"group"` // scenario group; empty means none
	WebFlows    int      `yaml:"web_flows"`
	CLIChecks   int      `yaml:"cli_checks"`
	GoTests     int      `yaml:"go_tests"`
	SkillQuotes int      `yaml:"skill_quotes"`
	MockStates  []string `yaml:"mock_states"`
	NeedsHuman  bool     `yaml:"needs_human"` // a person must check it; planned like any story
}

// VerifyRole is a verify ticket's place in the plan.
type VerifyRole string

const (
	RoleLone    VerifyRole = "lone" // the only ticket: no parts, no collect
	RolePart    VerifyRole = "part"
	RoleCollect VerifyRole = "collect"
)

// VerifyEntry is one planned verify ticket, before its body is written.
type VerifyEntry struct {
	Role                  VerifyRole
	Slug                  string
	Type                  string
	ExpectedContextWindow int
	BlockedBy             []string
	Stories               []string
	Note                  string // set when a lone story is over the limit
	Slice                 int    // 1-based position in the manifest's `slices`; 0 without a split
}

// ParseVerifyPlan reads a plan and rejects unknown fields, empty plans,
// missing or repeated story numbers and negative counts.
func ParseVerifyPlan(data []byte) (VerifyPlan, error) {
	var p VerifyPlan
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&p); err != nil && err != io.EOF {
		return VerifyPlan{}, fmt.Errorf("parse plan: %w", err)
	}
	if len(p.Stories) == 0 {
		return VerifyPlan{}, fmt.Errorf("plan has no stories")
	}
	seen := map[string]bool{}
	for _, s := range p.Stories {
		switch {
		case !epicslices.IsStoryNumber(s.Story):
			return VerifyPlan{}, fmt.Errorf("plan story needs a positive number with an optional lower-case letter, got %q", s.Story)
		case seen[s.Story]:
			return VerifyPlan{}, fmt.Errorf("story %s appears twice", s.Story)
		case min(s.WebFlows, s.CLIChecks, s.GoTests, s.SkillQuotes) < 0:
			return VerifyPlan{}, fmt.Errorf("story %s has a negative count", s.Story)
		}
		seen[s.Story] = true
	}
	return p, nil
}

// CheckSliceStories refuses a verify plan for the split's Slice at position
// (1-based) that the Slice cannot have: any plan for a pure refactor, or a story
// of another Slice.
func (m ManifestSplit) CheckSliceStories(position int, plan VerifyPlan, project string) error {
	own := m.Slices[position-1]
	if own.Refactor {
		return fmt.Errorf("Slice %s:%s is a pure refactor, so it gets no verify ticket", project, own.Epic)
	}
	var errs []error
	for _, s := range plan.Stories {
		for i, other := range m.Slices {
			if i != position-1 && slices.Contains(other.Stories, s.Story) {
				errs = append(errs, fmt.Errorf("story %s is a story of Slice %s:%s, not of %s:%s", s.Story, project, other.Epic, project, own.Epic))
			}
		}
	}
	return errors.Join(errs...)
}

// InSlice makes ts the verify tickets of a split's Slice: its position in the
// manifest, and names that carry the number of its epic name, so they are unique
// across the manifest.
func InSlice(ts []VerifyTicket, number, position int) {
	name := func(slug string) string {
		return fmt.Sprintf("verify-s%d%s", number, strings.TrimPrefix(slug, "verify"))
	}
	for i := range ts {
		ts[i].Slug, ts[i].Slice = name(ts[i].Slug), position
		for j, ref := range ts[i].BlockedBy {
			ts[i].BlockedBy[j] = name(ref)
		}
	}
}

// DropFixtureItems removes what only the gx fixture can run: the scenario and
// every mock state. It returns a description of what it removed, empty when
// nothing was. Call it before packing, so part sizes use the smaller estimate.
func (p *VerifyPlan) DropFixtureItems() string {
	var dropped, states []string
	if p.Scenario != "" && p.Scenario != "none" {
		dropped = append(dropped, "fixture scenario "+p.Scenario)
	}
	p.Scenario = ""
	for i := range p.Stories {
		for _, m := range p.Stories[i].MockStates {
			if !slices.Contains(states, m) {
				states = append(states, m)
			}
		}
		p.Stories[i].MockStates = nil
	}
	if len(states) > 0 {
		dropped = append(dropped, "mock states "+strings.Join(states, ", "))
	}
	return strings.Join(dropped, ", ")
}

// storyTokens is a story's estimate without its mock states, which are counted
// once per distinct state.
func storyTokens(s PlanStory) int {
	return s.WebFlows*WebFlowTokens + s.CLIChecks*CLICheckTokens +
		s.GoTests*GoTestRunTokens + s.SkillQuotes*SkillQuoteTokens
}

// partTokens is a part's expected tokens: the base, every story's items, and
// each distinct mock state once.
func partTokens(stories []PlanStory) int {
	total := VerifyPartBaseTokens
	states := map[string]bool{}
	for _, s := range stories {
		total += storyTokens(s)
		for _, m := range s.MockStates {
			states[m] = true
		}
	}
	return total + len(states)*MockStateTokens
}

// PackVerifyPlan packs stories greedily, in story order, into parts at or
// under VerifySplitLimitTokens. Stories sharing a group stay together unless the
// group alone is over the limit; a lone story over the limit gets its own part
// with a note. One part gives a lone `verify` entry; more give `verify-part-N`
// entries plus a `verify-collect` blocked by all of them.
func PackVerifyPlan(plan VerifyPlan) []VerifyEntry {
	var parts [][]PlanStory
	var cur []PlanStory
	flush := func() {
		if len(cur) > 0 {
			parts = append(parts, cur)
			cur = nil
		}
	}
	place := func(unit []PlanStory) {
		if len(cur) > 0 && partTokens(append(slices.Clone(cur), unit...)) > VerifySplitLimitTokens {
			flush()
		}
		cur = append(cur, unit...)
	}
	for _, unit := range groupUnits(plan.Stories) {
		if len(unit) > 1 && partTokens(unit) > VerifySplitLimitTokens {
			for _, s := range unit {
				place([]PlanStory{s})
			}
			continue
		}
		place(unit)
	}
	flush()

	var out []VerifyEntry
	for i, p := range parts {
		e := VerifyEntry{Role: RoleLone, Slug: "verify", Type: "verify", ExpectedContextWindow: partTokens(p)}
		for _, s := range p {
			e.Stories = append(e.Stories, s.Story)
		}
		if len(parts) > 1 {
			e.Role, e.Slug = RolePart, fmt.Sprintf("verify-part-%d", i+1)
		}
		if len(p) == 1 && e.ExpectedContextWindow > VerifySplitLimitTokens {
			e.Note = fmt.Sprintf("over budget: story %s alone needs %d tokens, limit %d",
				p[0].Story, e.ExpectedContextWindow, VerifySplitLimitTokens)
		}
		out = append(out, e)
	}
	if len(out) > 1 {
		collect := VerifyEntry{Role: RoleCollect, Slug: "verify-collect", Type: "verify", ExpectedContextWindow: collectTokens(len(out))}
		for _, e := range out {
			collect.BlockedBy = append(collect.BlockedBy, e.Slug)
		}
		out = append(out, collect)
	}
	return out
}

// groupUnits turns the stories into packing units in order of first
// appearance: a scenario group is one unit, an ungrouped story its own.
func groupUnits(stories []PlanStory) [][]PlanStory {
	var units [][]PlanStory
	index := map[string]int{}
	for _, s := range stories {
		if s.Group == "" {
			units = append(units, []PlanStory{s})
			continue
		}
		if i, ok := index[s.Group]; ok {
			units[i] = append(units[i], s)
			continue
		}
		index[s.Group] = len(units)
		units = append(units, []PlanStory{s})
	}
	return units
}

// formatK prints tokens in thousands, keeping one decimal only when needed.
func formatK(n int) string {
	if n%1000 == 0 {
		return fmt.Sprintf("%dK", n/1000)
	}
	return fmt.Sprintf("%.1fK", float64(n)/1000)
}

// WriteEstimateTable prints every estimate verify-plan uses.
func WriteEstimateTable(w io.Writer) {
	collectLine := fmt.Sprintf("%-18s %s + %s/part\n", "collect estimate", formatK(VerifyCollectBaseTokens), formatK(VerifyCollectPartTokens))
	rows := []struct {
		name   string
		tokens int
		after  string // printed after the row
	}{
		{"web flow", WebFlowTokens, ""},
		{"CLI check", CLICheckTokens, ""},
		{"Go test run", GoTestRunTokens, ""},
		{"skill quote", SkillQuoteTokens, ""},
		{"mock state", MockStateTokens, ""},
		{"part base", VerifyPartBaseTokens, collectLine},
		{"split limit", VerifySplitLimitTokens, ""},
	}
	for _, r := range rows {
		fmt.Fprintf(w, "%-18s %dK\n%s", r.name, r.tokens/1000, r.after)
	}
}
