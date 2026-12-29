package ticketspec

import (
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/elentok/gx/tickets/schema"
)

func story(n int, group string, flows int, states ...string) PlanStory {
	return PlanStory{Story: strconv.Itoa(n), Group: group, WebFlows: flows, MockStates: states}
}

func slugs(es []VerifyEntry) []string {
	var out []string
	for _, e := range es {
		out = append(out, e.Slug)
	}
	return out
}

func TestVerifyPlan_PackSetsEntryRoles(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		stories []PlanStory
		want    []VerifyRole
	}{
		"one part":  {[]PlanStory{story(1, "", 1)}, []VerifyRole{RoleLone}},
		"two parts": {[]PlanStory{story(1, "", 7), story(2, "", 1)}, []VerifyRole{RolePart, RolePart, RoleCollect}},
	} {
		var got []VerifyRole
		for _, e := range PackVerifyPlan(VerifyPlan{Stories: tc.stories}) {
			got = append(got, e.Role)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: roles = %v, want %v", name, got, tc.want)
		}
	}
}

func TestVerifyPlan_PackPartsKeepsEveryStoryWithinBudget(t *testing.T) {
	t.Parallel()
	random := rand.New(rand.NewPCG(67, 2))
	for trial := range 200 {
		var plan VerifyPlan
		byNumber := map[string]PlanStory{}
		for n := range 1 + random.IntN(18) {
			group := []string{"", "", "a", "b"}[random.IntN(4)]
			s := story(n+1, group, random.IntN(3))
			s.CLIChecks, s.GoTests, s.SkillQuotes = random.IntN(2), random.IntN(2), random.IntN(2)
			for _, state := range []string{"calm", "busy"} {
				if random.IntN(4) == 0 {
					s.MockStates = append(s.MockStates, state)
				}
			}
			plan.Stories = append(plan.Stories, s)
			byNumber[s.Story] = s
		}
		seen := map[string]bool{}
		for _, p := range PackVerifyParts(plan) {
			if p.Role != RolePart || len(p.Stories) == 0 {
				t.Fatalf("trial %d: invalid part %+v", trial, p)
			}
			want := 25_000
			states := map[string]bool{}
			for _, n := range p.Stories {
				s, ok := byNumber[n]
				if !ok || seen[n] {
					t.Fatalf("trial %d: unexpected or duplicate story %s", trial, n)
				}
				seen[n] = true
				want += 10_000*s.WebFlows + 3_000*s.CLIChecks + 4_000*s.GoTests + 2_000*s.SkillQuotes
				for _, state := range s.MockStates {
					states[state] = true
				}
			}
			want += 14_000 * len(states)
			if p.ExpectedContextWindow != want {
				t.Fatalf("trial %d: part %+v, want estimate %d", trial, p, want)
			}
			if want > 45_000 && (len(p.Stories) != 1 || !strings.Contains(p.Note, "over budget")) {
				t.Fatalf("trial %d: invalid over-budget part %+v", trial, p)
			}
		}
		if len(seen) != len(plan.Stories) {
			t.Fatalf("trial %d: packed %d stories, want %d", trial, len(seen), len(plan.Stories))
		}
	}
}

func TestVerifyPlan_PackStoriesAtTheLimitFitOnePart(t *testing.T) {
	t.Parallel()
	es := PackVerifyPlan(VerifyPlan{Stories: []PlanStory{story(1, "", 1), story(2, "", 1)}})
	if got := slugs(es); !slices.Equal(got, []string{"verify"}) {
		t.Fatalf("slugs = %v, want [verify]", got)
	}
	if got := es[0].ExpectedContextWindow; got != 45_000 {
		t.Errorf("window = %d, want 45000", got)
	}
	if len(es[0].BlockedBy) != 0 || !slices.Equal(es[0].Stories, []string{"1", "2"}) || es[0].Note != "" {
		t.Errorf("entry = %+v", es[0])
	}
}

func TestVerifyPlan_PackOverLimitGivesPartsAndCollect(t *testing.T) {
	t.Parallel()
	over := story(2, "", 1)
	over.CLIChecks = 1 // 48K together: over the part limit, under the implement one
	es := PackVerifyPlan(VerifyPlan{Stories: []PlanStory{story(1, "", 1), over}})
	if got := slugs(es); !slices.Equal(got, []string{"verify-part-1", "verify-part-2", "verify-collect"}) {
		t.Fatalf("slugs = %v", got)
	}
	c := es[2]
	if !slices.Equal(c.BlockedBy, []string{"verify-part-1", "verify-part-2"}) || c.ExpectedContextWindow != 42_000 {
		t.Errorf("collect = %+v, want window 42000", c)
	}
	for _, p := range es[:2] {
		if len(p.BlockedBy) != 0 || p.ExpectedContextWindow == 0 {
			t.Errorf("part = %+v", p)
		}
	}
}

func TestVerifyPlan_CollectWindowScalesWithParts(t *testing.T) {
	t.Parallel()
	for parts, want := range map[int]int{2: 42_000, 3: 45_500, 4: 49_000} {
		var stories []PlanStory
		for i := 1; i <= parts; i++ {
			stories = append(stories, story(i, "", 8))
		}
		es := PackVerifyPlan(VerifyPlan{Stories: stories})
		if len(es) != parts+1 {
			t.Fatalf("%d stories: %d entries, want %d", parts, len(es), parts+1)
		}
		if got := es[parts].ExpectedContextWindow; got != want {
			t.Errorf("%d parts: collect window = %d, want %d", parts, got, want)
		}
	}
}

func TestVerifyPlan_PackSharedGroupStaysTogether(t *testing.T) {
	t.Parallel()
	es := PackVerifyPlan(VerifyPlan{Stories: []PlanStory{
		story(1, "a", 1), story(2, "b", 3), story(3, "a", 1),
	}})
	if !slices.Equal(es[0].Stories, []string{"1", "3"}) || !slices.Equal(es[1].Stories, []string{"2"}) {
		t.Errorf("parts = %v / %v", es[0].Stories, es[1].Stories)
	}
}

func TestVerifyPlan_PackGroupOverLimitSplits(t *testing.T) {
	t.Parallel()
	es := PackVerifyPlan(VerifyPlan{Stories: []PlanStory{story(1, "a", 1), story(2, "a", 2)}})
	if got := slugs(es); !slices.Equal(got, []string{"verify-part-1", "verify-part-2", "verify-collect"}) {
		t.Fatalf("slugs = %v", got)
	}
	if !slices.Equal(es[0].Stories, []string{"1"}) || !slices.Equal(es[1].Stories, []string{"2"}) {
		t.Errorf("stories = %v / %v", es[0].Stories, es[1].Stories)
	}
}

func TestVerifyPlan_PackSingleStoryOverLimitOwnPartWithNote(t *testing.T) {
	t.Parallel()
	es := PackVerifyPlan(VerifyPlan{Stories: []PlanStory{story(1, "", 1), story(2, "", 3)}})
	if es[0].Note != "" {
		t.Errorf("part 1 note = %q", es[0].Note)
	}
	if !slices.Equal(es[1].Stories, []string{"2"}) || !strings.Contains(es[1].Note, "over budget") {
		t.Errorf("part 2 = %+v", es[1])
	}
}

func TestVerifyPlan_PackSharedMockStateCountsOnce(t *testing.T) {
	t.Parallel()
	es := PackVerifyPlan(VerifyPlan{Stories: []PlanStory{story(1, "", 0, "s"), story(2, "", 0, "s")}})
	if want := VerifyPartBaseTokens + MockStateTokens; len(es) != 1 || es[0].ExpectedContextWindow != want {
		t.Errorf("entries = %+v, want one with window %d", es, want)
	}
}

func TestVerifyPlan_PartEstimateIsBasePlusStories(t *testing.T) {
	t.Parallel()
	s := PlanStory{Story: "1", WebFlows: 1, CLIChecks: 2, GoTests: 3, SkillQuotes: 4, MockStates: []string{"m"}}
	want := VerifyPartBaseTokens + WebFlowTokens + 2*CLICheckTokens + 3*GoTestRunTokens + 4*SkillQuoteTokens + MockStateTokens
	if got := PackVerifyPlan(VerifyPlan{Stories: []PlanStory{s}})[0].ExpectedContextWindow; got != want {
		t.Errorf("window = %d, want %d", got, want)
	}
}

func TestVerifyPlan_ParseRejectsBadPlans(t *testing.T) {
	t.Parallel()
	for name, src := range map[string]string{
		"empty":         "stories: []\n",
		"not yaml":      ":\n  - [",
		"unknown field": "stories:\n  - story: 1\n    bogus: 2\n",
		"no number":     "stories:\n  - web_flows: 1\n",
		"duplicate":     "stories:\n  - story: 1\n  - story: 1\n",
		"negative":      "stories:\n  - story: 1\n    web_flows: -1\n",
	} {
		if _, err := ParseVerifyPlan([]byte(src)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := ParseVerifyPlan([]byte("stories:\n  - story: 1\n    group: g\n    web_flows: 2\n    mock_states: [a]\n")); err != nil {
		t.Errorf("good plan: %v", err)
	}
}

func TestVerifyBodies_PerStoryScenarios(t *testing.T) {
	t.Parallel()
	plan := VerifyPlan{Scenario: "mixed", Stories: []PlanStory{
		{Story: "1", Scenarios: []string{"squash-merge"}},
		{Story: "2", Scenarios: []string{"epic-diff", "squash-merge"}},
		{Story: "3"},
		{Story: "4", Scenarios: []string{"epic-diff"}},
	}}
	entries := []VerifyEntry{
		{Role: RolePart, Slug: "verify-part-1", Type: "verify", Stories: []string{"1", "2"}},
		{Role: RolePart, Slug: "verify-part-2", Type: "verify", Stories: []string{"3"}},
		{Role: RolePart, Slug: "verify-part-3", Type: "verify", Stories: []string{"4"}},
	}
	ts, err := BuildVerifyTicketBodies(plan, entries, groupedSpec, "docs/specs/x.md", 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"squash-merge, epic-diff", "mixed", "epic-diff"} {
		if line := "Fixture scenario: " + want + "\n"; !strings.Contains(ts[i].Body, line) {
			t.Errorf("part %d body lacks %q:\n%s", i+1, line, ts[i].Body)
		}
	}
	plan = VerifyPlan{Stories: []PlanStory{{Story: "1"}}}
	entries[0].Stories = []string{"1"}
	ts, err = BuildVerifyTicketBodies(plan, entries[:1], groupedSpec, "docs/specs/x.md", 1, nil)
	if err != nil || !strings.Contains(ts[0].Body, "Fixture scenario: none\n") {
		t.Errorf("no scenario anywhere: err %v, body:\n%s", err, ts[0].Body)
	}
}

func TestVerifyBodies_NoneScenarioLeftOutOfLine(t *testing.T) {
	t.Parallel()
	plan := VerifyPlan{Scenario: "none", Stories: []PlanStory{
		{Story: "1", Scenarios: []string{"a"}},
		{Story: "2"},
	}}
	entries := []VerifyEntry{
		{Role: RolePart, Slug: "verify-part-1", Type: "verify", Stories: []string{"1", "2"}},
		{Role: RolePart, Slug: "verify-part-2", Type: "verify", Stories: []string{"2"}},
	}
	ts, err := BuildVerifyTicketBodies(plan, entries, groupedSpec, "docs/specs/x.md", 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ts[0].Body, "Fixture scenario: a\n") {
		t.Errorf("mixed part lacks %q:\n%s", "Fixture scenario: a", ts[0].Body)
	}
	if !strings.Contains(ts[1].Body, "Fixture scenario: none\n") {
		t.Errorf("all-none part lacks %q:\n%s", "Fixture scenario: none", ts[1].Body)
	}
}

func TestVerifyPlan_DropFixtureItemsClearsStoryScenarios(t *testing.T) {
	t.Parallel()
	plan := VerifyPlan{Scenario: "mixed", Stories: []PlanStory{
		{Story: "1", Scenarios: []string{"squash-merge"}},
		{Story: "2", Scenarios: []string{"epic-diff", "squash-merge"}},
	}}
	note := plan.DropFixtureItems()
	for _, s := range plan.Stories {
		if len(s.Scenarios) != 0 {
			t.Errorf("story %s kept scenarios %v", s.Story, s.Scenarios)
		}
	}
	if want := "fixture scenarios mixed, squash-merge, epic-diff"; note != want {
		t.Errorf("note = %q, want %q", note, want)
	}
}

func TestVerifyPlan_ParseStoryScenarios(t *testing.T) {
	t.Parallel()
	plan, err := ParseVerifyPlan([]byte("stories:\n  - story: 1\n    scenarios: [a, b]\n"))
	if err != nil || !slices.Equal(plan.Stories[0].Scenarios, []string{"a", "b"}) {
		t.Errorf("plan = %+v, err %v", plan, err)
	}
	if _, err := ParseVerifyPlan([]byte("stories:\n  - story: 1\n    scenarios: [\"\"]\n")); err == nil {
		t.Error("blank scenario name accepted")
	}
}

func TestVerifyPlan_ParseAcceptsNeedsHuman(t *testing.T) {
	t.Parallel()
	plan, err := ParseVerifyPlan([]byte("stories:\n  - story: 1\n    needs_human: true\n"))
	if err != nil {
		t.Fatalf("needs_human plan: %v", err)
	}
	if len(plan.Stories) != 1 || plan.Stories[0].Story != "1" {
		t.Errorf("stories = %+v", plan.Stories)
	}
}

func TestVerifyPlan_ParseLetteredStoryNumbers(t *testing.T) {
	t.Parallel()
	plan, err := ParseVerifyPlan([]byte("stories:\n  - story: 36\n  - story: 36a\n"))
	if err != nil {
		t.Fatalf("36 and 36a: %v", err)
	}
	if len(plan.Stories) != 2 || plan.Stories[0].Story != "36" || plan.Stories[1].Story != "36a" {
		t.Errorf("stories = %+v", plan.Stories)
	}
	for name, src := range map[string]string{
		"zero":         "stories:\n  - story: 0\n",
		"upper case":   "stories:\n  - story: 36A\n",
		"two letters":  "stories:\n  - story: 36ab\n",
		"missing":      "stories:\n  - web_flows: 1\n",
		"repeated 36a": "stories:\n  - story: 36a\n  - story: 36a\n",
	} {
		if _, err := ParseVerifyPlan([]byte(src)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestVerifyBodies_LetteredStoryIsItsOwnUnit(t *testing.T) {
	t.Parallel()
	spec := "## User Stories\n\n1. One\n1a. One more\n\n## Verification\n\n1. check one\n1a. check one more\n"
	ts, err := BuildVerifyTickets(VerifyPlan{Stories: []PlanStory{story(1, "", 0), {Story: "1a"}}}, spec, "x.md")
	if err != nil {
		t.Fatal(err)
	}
	body := ts[0].Body
	if got, want := schema.ParseStories(body), []string{"Story 1", "Story 1a"}; !slices.Equal(got, want) {
		t.Errorf("units = %q, want %q\n%s", got, want, body)
	}
	_, own, _ := strings.Cut(body, "## Story 1a ")
	for _, want := range []string{"1a. One more", "1a. check one more", "--unit 'Story 1a'"} {
		if !strings.Contains(own, want) {
			t.Errorf("missing %q under story 1a:\n%s", want, body)
		}
	}
}

func TestSpecGroupBlock_LetteredStory(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		section string
		want    string // the held block's heading; empty means not held
	}{
		"inside a range":        {"Range (stories 30 to 40)\n\n- a\n", "Range ("},
		"single number":         {"Single (story 36)\n\n- a\n", ""},
		"single lettered":       {"Own (story 36a)\n\n- a\n", "Own ("},
		"including":             {"Extra (stories 1 to 3, including 36a and 39b)\n\n- a\n", "Extra ("},
		"name beats range":      {"Range (stories 30 to 40)\n\n- a\n\nOwn (story 36a)\n\n- b\n", "Own ("},
		"include beats range":   {"Range (stories 30 to 40)\n\n- a\n\nExtra (story 5, including 36a)\n\n- b\n", "Extra ("},
		"other letter not held": {"Own (story 36b)\n\n- a\n", ""},
	} {
		got, ok := SpecVerificationEntry(tc.section, "36a")
		if ok != (tc.want != "") || !strings.HasPrefix(got, tc.want) {
			t.Errorf("%s: got %q, %v; want heading %q", name, got, ok, tc.want)
		}
	}
	got, _ := SpecGroupBlock("Above (stories 1 to 3)\n\n- above\n\nOwn (story 36a)\n\n- own\n", "2")
	if !strings.HasSuffix(got, "- above") {
		t.Errorf("a lettered heading must end the block above: %q", got)
	}
}

const groupedSpec = "## User Stories\n\n1. One\n2. Two\n3. Three\n4. Four\n\n## Verification\n\nAlpha (stories 1 to 3)\n\n- check a\n- check b\n\nBeta (stories 4 to 4)\n\n- check c\n"

func buildBody(t *testing.T, spec string, nums ...int) (string, error) {
	t.Helper()
	var plan VerifyPlan
	for _, n := range nums {
		plan.Stories = append(plan.Stories, story(n, "", 0))
	}
	ts, err := BuildVerifyTickets(plan, spec, "docs/specs/x.md")
	if err != nil {
		return "", err
	}
	return ts[0].Body, nil
}

func TestVerifyBodies_StoriesSectionListsEveryUnitCollectHasNone(t *testing.T) {
	t.Parallel()
	spec := groupedSpec + "\n**Mock states**\n\n- m1\n"
	lone, err := BuildVerifyTickets(VerifyPlan{Stories: []PlanStory{story(1, "", 0, "m1"), story(4, "", 0)}}, spec, "docs/specs/x.md")
	if err != nil {
		t.Fatal(err)
	}
	got := schema.ParseStories(lone[0].Body)
	if want := []string{"Story 1", "Story 4", "Mock states: m1"}; !slices.Equal(got, want) {
		t.Errorf("units = %q, want %q\n%s", got, want, lone[0].Body)
	}
	parts, err := BuildVerifyTickets(VerifyPlan{Stories: []PlanStory{story(1, "", 7), story(4, "", 1)}}, groupedSpec, "x.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) != 3 {
		t.Fatalf("want two parts and a collect, got %d", len(parts))
	}
	for _, p := range parts {
		if has, collect := schema.HasSection(p.Body, schema.StoriesHeading), p.Slug == "verify-collect"; has == collect {
			t.Errorf("%s: has ## Stories = %v", p.Slug, has)
		}
	}
}

func TestVerifyBodies_EachStoryAndMockLineEndsWithItsRecordCommand(t *testing.T) {
	t.Parallel()
	spec := strings.Replace(groupedSpec, "## Verification\n\n", "## Verification\n\n2. numbered two\n\n", 1) +
		"\n**Mock states**\n\n- m1\n"
	ts, err := BuildVerifyTickets(VerifyPlan{Stories: []PlanStory{story(2, "", 0), story(3, "", 0, "m1")}}, spec, "x.md")
	if err != nil {
		t.Fatal(err)
	}
	body := ts[0].Body
	const rec = "gx tickets verified add <addr> --unit "
	story2, rest, _ := strings.Cut(body, "## Story 3")
	story3, mock, _ := strings.Cut(rest, "## Mock states")
	for _, c := range []struct{ name, section, want string }{
		{"numbered", story2, rec + "'Story 2' --verdict <pass|fail|unchecked> --note '<note>'\n```"},
		{"shared", story3, rec + "'Story 3' --verdict <pass|fail|unchecked> --note '<note>'\n```"},
		{"mock", mock, "gx tickets mock check <addr> (for a terminal mock: gx tickets mock add <addr> --terminal --mock '<mock path>' --state m1 --width <width> --part <part> --verdict <pass|fail|unchecked> --note '<note>', and a pass also needs --png twice: the mock shot, then the built shot)\n```"},
	} {
		if !strings.Contains(c.section, c.want) {
			t.Errorf("%s: missing %q in:\n%s", c.name, c.want, c.section)
		}
		// The terminal form beside a mock check is not a second record command.
		if n := strings.Count(strings.ReplaceAll(c.section, "gx tickets mock add <addr> --terminal", ""), "<addr>"); n != 1 {
			t.Errorf("%s: %d record commands, want 1", c.name, n)
		}
	}
	if i := strings.Index(story3, "Verification: Block"); i < 0 || strings.Index(story3, rec) < i {
		t.Errorf("shared story's command must follow its Verification line:\n%s", story3)
	}
	parts, err := BuildVerifyTickets(VerifyPlan{Stories: []PlanStory{story(1, "", 7), story(4, "", 1)}}, groupedSpec, "x.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range parts {
		if p.Slug == "verify-collect" && strings.Contains(p.Body, "verified add") {
			t.Errorf("collect body holds a record command:\n%s", p.Body)
		}
	}
}

func TestVerifyBodies_GroupHeadingGivesWholeBlock(t *testing.T) {
	t.Parallel()
	body, err := buildBody(t, groupedSpec, 1, 4)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Alpha (stories 1 to 3)\n\n- check a\n- check b", "Beta (stories 4 to 4)\n\n- check c"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q in:\n%s", want, body)
		}
	}
	alpha, _, _ := strings.Cut(body, "### Block 2")
	if strings.Contains(alpha, "check c") {
		t.Errorf("next group leaked into block 1:\n%s", body)
	}
}

func TestVerifyBodies_SharedBlockPrintsOnce(t *testing.T) {
	t.Parallel()
	body, err := buildBody(t, groupedSpec, 1, 3, 4)
	if err != nil {
		t.Fatal(err)
	}
	for _, once := range []string{"## Verification blocks\n", "- check a", "- check c"} {
		if n := strings.Count(body, once); n != 1 {
			t.Errorf("%q appears %d times, want 1:\n%s", once, n, body)
		}
	}
	for _, want := range []string{
		"### Block 1: Alpha (stories 1 to 3)\n\nCovers: Story 1, Story 3\n",
		"### Block 2: Beta (stories 4 to 4)\n\nCovers: Story 4\n",
		"Three\n```\n\nVerification: Block 1 in `## Verification blocks`.\n",
		"Four\n```\n\nVerification: Block 2 in `## Verification blocks`.\n",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q in:\n%s", want, body)
		}
	}
}

func TestSpecGroupBlock_MultiRangeHeading(t *testing.T) {
	t.Parallel()
	section := "Skill size (stories 29 to 31)\n\n- size\n\n" +
		"Triage (stories 32 to 43, 55 to 57, including 36a and 39b)\n\n- triage\n\n" +
		"Last (stories 60 to 60)\n\n- last\n"
	for _, n := range []int{32, 43, 55, 57} {
		got, ok := SpecGroupBlock(section, strconv.Itoa(n))
		if !ok || !strings.HasPrefix(got, "Triage (") || !strings.HasSuffix(got, "- triage") {
			t.Errorf("story %d: got %q, %v", n, got, ok)
		}
	}
	for _, n := range []int{44, 54, 58} {
		if got, ok := SpecGroupBlock(section, strconv.Itoa(n)); ok {
			t.Errorf("story %d in a gap got block %q", n, got)
		}
	}
	got, _ := SpecGroupBlock(section, "30")
	if strings.Contains(got, "triage") || !strings.HasSuffix(got, "- size") {
		t.Errorf("previous group runs past the multi-range heading: %q", got)
	}
	if got, ok := SpecVerificationEntry(section, "56"); !ok || !strings.Contains(got, "- triage") {
		t.Errorf("entry for 56: %q, %v", got, ok)
	}
}

func TestSpecGroupBlock_SingleStoryHeading(t *testing.T) {
	t.Parallel()
	section := "Old (stories 1 to 3)\n\n- old\n\n" +
		"Mixed (stories 18, 24 to 27)\n\n- mixed\n\n" +
		"Alone (stories 31)\n\n- alone\n\n" +
		"Singular (story 33)\n\n- singular\n\n" +
		"Tail (stories 40 to 42, 47, including 36a, 39b)\n\n- tail\n\n" +
		"Last (stories 60 to 60)\n\n- last\n"
	cases := map[int]string{
		1: "- old", 18: "- mixed", 24: "- mixed", 27: "- mixed", 31: "- alone",
		33: "- singular", 41: "- tail", 47: "- tail", 60: "- last",
	}
	for n, want := range cases {
		got, ok := SpecGroupBlock(section, strconv.Itoa(n))
		if !ok || !strings.HasSuffix(got, want) || strings.Count(got, "\n- ") != 1 {
			t.Errorf("story %d: got %q, %v; want block ending %q", n, got, ok, want)
		}
	}
	for _, n := range []int{19, 23, 28, 30, 32, 48} {
		if got, ok := SpecGroupBlock(section, strconv.Itoa(n)); ok {
			t.Errorf("story %d got block %q", n, got)
		}
	}
	if got, ok := SpecVerificationEntry(section, "31"); !ok || !strings.HasPrefix(got, "Alone (") {
		t.Errorf("entry for 31: %q, %v", got, ok)
	}
}

func TestVerifyBodies_NumberedItemBeatsGroup(t *testing.T) {
	t.Parallel()
	spec := strings.Replace(groupedSpec, "## Verification\n\n", "## Verification\n\n2. numbered two\n\n", 1)
	body, err := buildBody(t, spec, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, "numbered two") || strings.Contains(body, "check a") {
		t.Errorf("numbered item should win:\n%s", body)
	}
	_, own, _ := strings.Cut(body, "## Story 2")
	if !strings.Contains(own, "numbered two") || strings.Contains(body, "## Verification blocks") {
		t.Errorf("numbered item should stay under its story:\n%s", body)
	}
}

func TestVerifyBodies_LastBlockStopsBeforeMockStates(t *testing.T) {
	t.Parallel()
	body, err := buildBody(t, groupedSpec+"\n**Mock states**\n\n- m1\n", 4)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, "- check c\n```") || strings.Contains(body, "**Mock states**") {
		t.Errorf("last block runs into the Mock states list:\n%s", body)
	}
}

func TestVerifyBodies_MissingMockLineNamesTheListForm(t *testing.T) {
	t.Parallel()
	spec := groupedSpec + "\n### Mock states\n\n- m1\n"
	_, err := BuildVerifyTickets(VerifyPlan{Stories: []PlanStory{story(1, "", 0, "m1")}}, spec, "docs/specs/x.md")
	if err == nil {
		t.Fatal("err = nil, want a missing Mock states line")
	}
	for _, want := range []string{`"m1"`, "docs/specs/x.md", "starting **Mock states**", "one `- ` bullet per state"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("err = %q, want it to hold %q", err, want)
		}
	}
}

func TestVerifyBodies_CopiesEveryLineOfAState(t *testing.T) {
	t.Parallel()
	const wide, phone = "- m1, 1100px", "- `m1`, 390px"
	spec := groupedSpec + "\n**Mock states**\n\n" + wide + "\n" + phone + "\n"
	ts, err := BuildVerifyTickets(VerifyPlan{Stories: []PlanStory{story(4, "", 0, "m1")}}, spec, "docs/specs/x.md")
	if err != nil || !strings.Contains(ts[0].Body, wide+"\n"+phone) {
		t.Errorf("err = %v, tickets = %+v; want a body with both lines", err, ts)
	}
}

func TestVerifyBodies_StoryOutsideGroupsFails(t *testing.T) {
	t.Parallel()
	spec := strings.Replace(groupedSpec, "(stories 4 to 4)", "(stories 9 to 9)", 1)
	_, err := buildBody(t, spec, 4)
	if err == nil || !strings.Contains(err.Error(), "story 4 has no entry in ## Verification") {
		t.Fatalf("err = %v", err)
	}
}
