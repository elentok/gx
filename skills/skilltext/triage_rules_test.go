package skilltext

import (
	"strings"
	"testing"
)

func TestTriageSkillAnchors(t *testing.T) {
	skill := collapseSpace(readFile(t, "gx-triage-follow-ups/SKILL.md"))
	for _, want := range []string{
		"## 0. Link and detect the step", "## 1. Verify", "## 2. Route", "## 3. Questions",
		"## 4. Write", "## 5. Done", "## Prefer the correct fix",
		"gx agent link --triage", "gx agent step <verify|route|questions|write|done>",
		"gx agent model worker", "--fits", "Decided unless you object", "Write this plan?",
		"`✅ <step>: <what was done>. Next: <what runs next>`",
		"never grills outside the Questions step", "expensive to reverse",
		"(old-epic-backlogs.txt)", "gx tickets triage oldepics", "decided by agent",
		"(../gx-local-tracker.md)", "(../gx-tracker-follow-ups.md)",
	} {
		if n := strings.Count(strings.ToLower(skill), strings.ToLower(want)); n < 1 {
			t.Errorf("triage skill lacks %q", want)
		}
	}
	if n := strings.Count(skill, "gx tickets triage open-round"); n != 1 {
		t.Errorf("triage skill has open-round %d times, want once", n)
	}
	startDesign := collapseSpace(readFile(t, "gx-start-design/SKILL.md"))
	if n := strings.Count(startDesign, `gx agent actionable "<reason>"`); n != 1 {
		t.Errorf("gx-start-design has the actionable form %d times, want once", n)
	}
	for _, gone := range []string{
		"## 2. Plan", "## 3. Approve", `"auto": true`, "`quick`", "send-back", "`earlier`",
		"more than 2 questions", "--kind map",
	} {
		if strings.Contains(skill, gone) {
			t.Errorf("triage skill still has %q", gone)
		}
	}
}

func TestTriageQuestionsPrintsCards(t *testing.T) {
	skill := collapseSpace(readFile(t, "gx-triage-follow-ups/SKILL.md"))
	start := strings.Index(skill, "## 3. Questions")
	end := strings.Index(skill, "## 4. Write")
	if start < 0 || end < start {
		t.Fatal("triage skill lacks the Questions section")
	}
	section := skill[start:end]
	for _, want := range []string{
		"`gx-question`", "`type: options`", "`recommended`",
		"(../gx-tracker-questions.md#the-question-block)",
		"(../gx-grilling/SKILL.md)", "after a `---` line",
	} {
		if !strings.Contains(section, want) {
			t.Errorf("Questions section lacks %q", want)
		}
	}
}

func TestTriageSkillTeachesGrouping(t *testing.T) {
	skill := collapseSpace(readFile(t, "gx-triage-follow-ups/SKILL.md"))
	for _, want := range []string{"`estimate`", "--ungroup", "oldest first"} {
		if n := strings.Count(skill, want); n != 1 {
			t.Errorf("triage skill has %q %d times, want once", want, n)
		}
	}
}

func TestTriageEstimateReachesTheManifest(t *testing.T) {
	skill := normalizeSpace(readFile(t, "gx-triage-follow-ups/SKILL.md"))
	section := func(from, to string) string {
		start, end := strings.Index(skill, from), strings.Index(skill, to)
		if start < 0 || end < start {
			t.Fatalf("triage skill lacks the %q section", from)
		}
		return skill[start:end]
	}
	for from, wants := range map[string]struct {
		to    string
		wants []string
	}{
		"## 1. Verify": {"## 2. Route", []string{"(../gx-to-tickets/SKILL.md)", "`--evidence`", "`est 35K`"}},
		"## 2. Route":  {"## 3. Questions", []string{"`est 35K`", "45K"}},
		"## 4. Write":  {"## 5. Done", []string{"`expected_context_window`", "`35000`", "sum", "split"}},
	} {
		text := section(from, wants.to)
		for _, want := range wants.wants {
			if !strings.Contains(text, want) {
				t.Errorf("%s lacks %q", from, want)
			}
		}
	}
	if strings.Contains(skill, "verify-plan --table") {
		t.Error("triage skill still sizes tickets from verify-plan --table")
	}
	toTickets := normalizeSpace(readFile(t, "gx-to-tickets/SKILL.md"))
	start := strings.Index(toTickets, "#### No spec mode")
	end := strings.Index(toTickets, "### 2. Explore")
	if start < 0 || end < start {
		t.Fatal("gx-to-tickets lacks the No spec mode section")
	}
	for _, want := range []string{"`expected_context_window`", "Triage row", "`verify-plan --table`", "not implement estimates"} {
		if !strings.Contains(toTickets[start:end], want) {
			t.Errorf("No spec mode lacks %q", want)
		}
	}
}

func TestTriageWritePublishesThroughToTickets(t *testing.T) {
	skill := collapseSpace(readFile(t, "gx-triage-follow-ups/SKILL.md"))
	for _, want := range []string{
		"gx-to-tickets", "from:", "drop-rows", "retry at most once", "no retry", "Row loop",
	} {
		if !strings.Contains(strings.ToLower(skill), strings.ToLower(want)) {
			t.Errorf("triage skill lacks %q", want)
		}
	}
	for _, gone := range []string{"epic add <project>:follow-ups-<date>", "**Last pass**"} {
		if strings.Contains(skill, gone) {
			t.Errorf("triage skill still has %q", gone)
		}
	}
	toTickets := normalizeSpace(readFile(t, "gx-to-tickets/SKILL.md"))
	for _, want := range []string{"#### No spec mode", "skip `verify-plan`, `ensure-verify` and the quiz"} {
		if !strings.Contains(toTickets, normalizeSpace(want)) {
			t.Errorf("gx-to-tickets lacks %q", want)
		}
	}
}

func TestTrackerDocHasTriageRecord(t *testing.T) {
	doc := readFile(t, "gx-tracker-follow-ups.md")
	if !strings.Contains(doc, "\n## Triage record\n") {
		t.Error("gx-tracker-follow-ups.md lacks the `## Triage record` heading")
	}
	if !strings.Contains(doc, ".triage") || !strings.Contains(doc, "gx tickets triage") {
		t.Error("Triage record section lacks the .triage folder or the verbs")
	}
}
