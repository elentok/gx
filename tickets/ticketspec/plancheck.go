package ticketspec

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/elentok/gx/tickets/schema"
)

// MaxMockStatesPerTicket is the most mock states one implement ticket checks.
const MaxMockStatesPerTicket = 4

// MockState is one approved state of a stored mock, named by the mock's file
// name.
type MockState struct{ Mock, State string }

func (m MockState) String() string { return m.Mock + " state `" + m.State + "`" }

// PlanCheck is what the mechanical check of a stored plan reads. The names the
// plan and spec cite are looked up in the checkout by the caller.
type PlanCheck struct {
	Plan     DraftPlan
	Spec     string
	SpecPath string
	// MockStates are the states drawn in the stored mocks.
	MockStates []MockState
	// Fixtures is false for a project with no fixture package, whose tickets
	// and verify plan carry no mock states.
	Fixtures bool
}

// PlanFindings are the misses of a plan, and notes on what was not checked.
type PlanFindings struct{ Misses, Notes []string }

func (f *PlanFindings) miss(format string, a ...any) {
	f.Misses = append(f.Misses, fmt.Sprintf(format, a...))
}

// Check runs the checks that need no checkout: the plan's own shape, blockers,
// ticket sizes, story coverage, the verify plan and mock state coverage.
func (c PlanCheck) Check() PlanFindings {
	var f PlanFindings
	for _, err := range c.Plan.Problems() {
		f.miss("plan: %v", err)
	}
	c.checkBlockers(&f)
	c.checkSizes(&f)
	c.checkStories(&f)
	c.checkMocks(&f)
	return f
}

func (c PlanCheck) checkBlockers(f *PlanFindings) {
	slugs := map[string]bool{}
	for _, t := range c.Plan.Tickets {
		slugs[t.Slug] = true
	}
	var entries []ManifestEntry
	for _, t := range c.Plan.Tickets {
		for _, ref := range t.BlockedBy {
			if !slugs[ref] && !digitsOnlyRe.MatchString(ref) {
				f.miss("blockers: %s: blocked_by %q is not a ticket of the plan", t.Slug, ref)
			}
		}
		entries = append(entries, ManifestEntry{Slug: t.Slug, BlockedBy: t.BlockedBy})
	}
	if _, err := orderEntries(entries); err != nil {
		f.miss("blockers: %v", err)
	}
}

func (c PlanCheck) checkSizes(f *PlanFindings) {
	for _, t := range c.Plan.Tickets {
		if t.Type != string(schema.TypeImplement) {
			continue
		}
		if t.Window < schema.MinExpectedContextWindow || t.Window > SplitLimitTokens {
			f.miss("size: %s: window %d must be %d to %d", t.Slug, t.Window, schema.MinExpectedContextWindow, SplitLimitTokens)
		}
		if n := len(t.MockStates); n > MaxMockStatesPerTicket {
			f.miss("size: %s: %d mock states; the limit is %d", t.Slug, n, MaxMockStatesPerTicket)
		}
	}
}

var (
	storyIDRe = regexp.MustCompile(`(?m)^(\d+[a-z]?)\. `)
	// groupIncludingRe is the "including 36a, 39b" tail of a group heading.
	groupIncludingRe = regexp.MustCompile(`including ([^)]*)\)\s*$`)
)

// hasVerification reports whether the Verification section has an entry for
// story id.
func hasVerification(section, id string) bool {
	if n, err := strconv.Atoi(id); err == nil {
		_, ok := SpecVerificationEntry(section, n)
		return ok
	}
	for line := range strings.SplitSeq(section, "\n") {
		if strings.HasPrefix(line, id+". ") {
			return true
		}
		if m := groupIncludingRe.FindStringSubmatch(line); m != nil && !isListOrIndentedLine(line) {
			for ref := range strings.SplitSeq(m[1], ",") {
				if strings.TrimSpace(ref) == id {
					return true
				}
			}
		}
	}
	return false
}

func (c PlanCheck) checkStories(f *PlanFindings) {
	stories, ok := SpecSection(c.Spec, "User Stories")
	if !ok {
		f.miss("stories: the spec has no ## User Stories section")
		return
	}
	var ids []string
	for _, m := range storyIDRe.FindAllStringSubmatch(stories, -1) {
		ids = append(ids, m[1])
	}
	if len(ids) == 0 {
		f.miss("stories: ## User Stories has no numbered story")
		return
	}
	covered := map[string]bool{}
	for _, t := range c.Plan.Tickets {
		for _, id := range t.Stories {
			if !slices.Contains(ids, id) {
				f.miss("stories: %s: story %s is not in the spec", t.Slug, id)
			}
			if t.Type != string(schema.TypeVerify) {
				covered[id] = true
			}
		}
	}
	verification, ok := SpecSection(c.Spec, "Verification")
	if !ok {
		f.miss("verification: the spec has no ## Verification section")
	}
	var unverified []string
	for _, id := range ids {
		if !covered[id] {
			f.miss("stories: story %s is in no ticket", id)
		}
		if !hasVerification(verification, id) {
			unverified = append(unverified, id)
		}
	}
	// A spec with no user-visible behaviour says so in one line instead.
	if len(unverified) == len(ids) && c.Plan.Verify == nil {
		f.Notes = append(f.Notes, "verification: no story has an entry and the plan has no `verify`: right only for a spec with no user-visible behaviour")
		return
	}
	for _, id := range unverified {
		f.miss("verification: story %s has no entry in ## Verification", id)
	}
	if c.Plan.Verify == nil {
		f.miss("verify plan: the plan has no `verify` key")
		return
	}
	if err := c.Plan.Verify.validate(); err != nil {
		f.miss("verify plan: %v", err)
		return
	}
	if _, err := BuildVerifyTickets(*c.Plan.Verify, c.Spec, c.SpecPath); err != nil {
		for line := range strings.SplitSeq(err.Error(), "\n") {
			f.miss("verify plan: %s", line)
		}
	}
}

// mockStateFields cuts a Mock states line, or a plan's mock_states entry, into
// its fields.
func mockStateFields(line string) []string {
	flat := strings.Join(strings.Fields(strings.TrimPrefix(strings.TrimSpace(line), "- ")), " ")
	var out []string
	for _, f := range strings.FieldsFunc(flat, func(r rune) bool { return r == ',' || r == '·' }) {
		f = strings.TrimPrefix(strings.TrimSpace(f), "state ")
		out = append(out, strings.Trim(f, "` "))
	}
	return out
}

var mockFileRe = regexp.MustCompile(`([^/\s` + "`" + `]+\.html)`)

// specMockStates are the states of the spec's Mock states lines: the mock file
// of the first field and the name in the second.
func specMockStates(verification string) []MockState {
	var out []MockState
	_, list, ok := strings.Cut(verification, "**Mock states**")
	if !ok {
		return nil
	}
	lines := strings.Split(list, "\n")
	for i := 0; i < len(lines); i++ {
		if !strings.HasPrefix(lines[i], "- ") {
			continue
		}
		end := continuation(lines, i)
		fields := mockStateFields(strings.Join(lines[i:end], "\n"))
		if len(fields) > 1 {
			if m := mockFileRe.FindString(fields[0]); m != "" {
				out = append(out, MockState{m, fields[1]})
			}
		}
		i = end - 1
	}
	return out
}

func (c PlanCheck) checkMocks(f *PlanFindings) {
	verification, _ := SpecSection(c.Spec, "Verification")
	listed := specMockStates(verification)
	all := map[MockState]bool{}
	for _, m := range listed {
		all[m] = true
	}
	for _, m := range c.MockStates {
		if !slices.Contains(listed, m) {
			f.miss("mocks: %s has no line in the spec's Mock states list", m)
		}
		all[m] = true
	}
	if len(all) == 0 {
		return
	}
	if !c.Fixtures {
		f.Notes = append(f.Notes, "mocks: no testutil/gxfixture, so ticket and verify plan coverage of mock states is not checked")
		return
	}
	states := slices.SortedFunc(maps.Keys(all), func(a, b MockState) int { return strings.Compare(a.String(), b.String()) })
	for _, m := range states {
		inTicket := slices.ContainsFunc(c.Plan.Tickets, func(t DraftTicket) bool {
			return slices.ContainsFunc(t.MockStates, func(line string) bool {
				return mockFileRe.FindString(line) == m.Mock && slices.Contains(mockStateFields(line), m.State)
			})
		})
		if !inTicket {
			f.miss("mocks: %s is in no ticket's mock_states", m)
		}
		inVerify := c.Plan.Verify != nil && slices.ContainsFunc(c.Plan.Verify.Stories, func(s PlanStory) bool {
			return slices.Contains(s.MockStates, m.State)
		})
		if !inVerify {
			f.miss("mocks: %s is in no story of the verify plan", m)
		}
	}
}

var (
	mockStateAttrRe = regexp.MustCompile(`data-mock-state="([A-Za-z0-9_-]+)"`)
	testNameSpanRe  = regexp.MustCompile("`(Test[A-Z_]\\w*)`")
)

// MockStatesOf are the states a mock file draws, by its data-mock-state
// attributes.
func MockStatesOf(name, html string) []MockState {
	var out []MockState
	for _, m := range mockStateAttrRe.FindAllStringSubmatch(html, -1) {
		if s := (MockState{name, m[1]}); !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

// UnknownTestNames lists the backticked test names of text that no Go test file
// holds and that planned does not mark as created.
func UnknownTestNames(text string, env LintEnv, planned string) []string {
	if env.GoTests == nil {
		return nil
	}
	var out []string
	for _, m := range testNameSpanRe.FindAllStringSubmatch(stripFences(text), -1) {
		if name := m[1]; !slices.Contains(env.GoTests, name) && !created(name)(planned) {
			out = append(out, "`"+name+"`: no such test")
		}
	}
	return out
}

// FileOverlapMisses reports the pairs of plan tickets that `publish` would
// refuse because both name a file and neither waits on the other. body returns
// the drafted body of a ticket.
func (p DraftPlan) FileOverlapMisses(epicPath string, body func(DraftTicket) string) []string {
	var entries []ManifestEntry
	for _, t := range p.Tickets {
		entries = append(entries, ManifestEntry{Slug: t.Slug, BlockedBy: t.BlockedBy})
	}
	// A loop leaves nothing to compare; the blocker check reports it.
	if _, err := orderEntries(entries); err != nil {
		return nil
	}
	// Fake numbers, far above any real ticket of the epic.
	ids := map[string]string{}
	for i, t := range p.Tickets {
		ids[t.Slug] = strconv.Itoa(9000 + i)
	}
	var added []NewTicket
	for _, t := range p.Tickets {
		n := NewTicket{Name: t.Slug, ID: ids[t.Slug], Type: t.Type, Body: body(t)}
		for _, ref := range t.BlockedBy {
			if id, ok := ids[ref]; ok {
				n.BlockedBy = append(n.BlockedBy, schema.TicketID(id))
			}
		}
		added = append(added, n)
	}
	var out []string
	for _, err := range NewTicketOverlaps(epicPath, nil, added...) {
		text, _, _ := strings.Cut(err.Error(), ", or pass --")
		out = append(out, text)
	}
	return out
}
