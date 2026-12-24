package prompt

import (
	"regexp"
	"strings"
	"testing"

	"github.com/elentok/gx/grillround"
	"github.com/elentok/gx/server/sessions/chat/roundparse"
	"github.com/elentok/gx/skills"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/tickets/ticketlog"
)

// The skills print the text the design detector reads. These tests read the
// skills from the embedded bundle, so a wording change that breaks detection
// fails here.

// runEndShape is the structure the gx-design skill gives its closing line.
var runEndShape = regexp.MustCompile(`^✅ [^:\n]+: .+ Next: .+$`)

var choiceLine = regexp.MustCompile(`(?m)^\d+\. .+$`)

func skillText(t *testing.T, name string) string {
	t.Helper()
	b, err := skills.Bundle.ReadFile(name + "/SKILL.md")
	if err != nil {
		t.Fatalf("read skill %s: %v", name, err)
	}
	return string(b)
}

// fencedBlocks returns the contents of every block opened and closed by a line
// that is exactly fence.
func fencedBlocks(md, fence string) []string {
	var blocks []string
	var cur []string
	open := false
	for _, line := range strings.Split(md, "\n") {
		switch {
		case line == fence && open:
			blocks = append(blocks, strings.Join(cur, "\n"))
			cur, open = nil, false
		case line == fence:
			open = true
		case open:
			cur = append(cur, line)
		}
	}
	return blocks
}

// afterEveryRun returns the template block and the examples block of the
// gx-design "After every run" section.
func afterEveryRun(t *testing.T) (template string, examples []string) {
	t.Helper()
	_, section, ok := strings.Cut(skillText(t, "gx-design"), "## After every run")
	if !ok {
		t.Fatal("gx-design has no \"After every run\" section")
	}
	blocks := fencedBlocks(section, "```")
	if len(blocks) < 2 {
		t.Fatalf("After every run has %d fenced blocks, want the template and the examples", len(blocks))
	}
	return blocks[0], strings.Split(strings.TrimSpace(blocks[1]), "\n")
}

func continues(text string) bool {
	a, ok := designActionable(text, designRef, "claude", false)
	return ok && !a.Grilling && len(a.Action) == 2
}

func TestGxDesignRunEndTemplate_IsContinue(t *testing.T) {
	t.Parallel()
	template, _ := afterEveryRun(t)
	if !runEndShape.MatchString(template) {
		t.Fatalf("template %q does not have the ✅ <label>: ... Next: ... shape", template)
	}
	if !continues(template) {
		t.Errorf("template %q does not yield Continue", template)
	}
}

func TestGxDesignRunEndExamples_AreContinue(t *testing.T) {
	t.Parallel()
	_, examples := afterEveryRun(t)
	if len(examples) < 2 {
		t.Fatalf("got %d examples, want at least 2", len(examples))
	}
	for _, ex := range examples {
		if !continues(ex) {
			t.Errorf("example %q does not yield Continue", ex)
		}
	}
}

func TestGxDesignRunEndTemplate_WithoutNextFails(t *testing.T) {
	t.Parallel()
	template, _ := afterEveryRun(t)
	mutated := strings.ReplaceAll(template, "Next:", "")
	if continues(mutated) {
		t.Errorf("mutated template %q still yields Continue", mutated)
	}
	if runEndShape.MatchString(mutated) {
		t.Errorf("mutated template %q still matches the template shape", mutated)
	}
}

func TestAgentfakeDesignRunEnd_HasTemplateShape(t *testing.T) {
	t.Parallel()
	if !runEndShape.MatchString(agentfake.DesignRunEnd) {
		t.Errorf("agentfake.DesignRunEnd %q does not have the template shape", agentfake.DesignRunEnd)
	}
	if !grillround.RunEndLine.MatchString(agentfake.DesignRunEnd) {
		t.Errorf("agentfake.DesignRunEnd %q does not match runEndLine", agentfake.DesignRunEnd)
	}
}

func TestGxGrillingRoundTemplate_IsGrilling(t *testing.T) {
	t.Parallel()
	blocks := fencedBlocks(skillText(t, "gx-grilling"), "````")
	if len(blocks) == 0 {
		t.Fatal("gx-grilling has no question-round template")
	}
	a, ok := designActionable(blocks[0], designRef, "claude", false)
	if !ok || !a.Grilling || a.Reason != grillingReason {
		t.Errorf("round template yields (%+v, %v), want the grilling Actionable", a, ok)
	}
}

func TestAgentfakeDefaultedRounds_UseTheRealFormat(t *testing.T) {
	t.Parallel()
	for turn, wantCards := range map[string]int{
		agentfake.DesignTurnDefaulted: 1,
		agentfake.DesignTurnMixed:     1,
	} {
		text := agentfake.DesignRoundText(turn)
		before, after, ok := strings.Cut(text, "\n---\n")
		if !ok || !grillround.IsDefaultsHeading(strings.TrimSpace(after)) {
			t.Errorf("%s round has no defaults heading after a --- line: %q", turn, text)
			continue
		}
		if !strings.Contains(before, "❓") {
			t.Errorf("%s round = %q, want the card before the defaults", turn, text)
		}
		cards := roundparse.RoundCards(text)
		if len(cards) != wantCards || strings.Contains(cards[0].Body, "Q10") {
			t.Errorf("%s round cards = %+v, want %d card without the defaults", turn, cards, wantCards)
		}
	}
}

func TestAgentfakeTextRound_ParsesToOneTextCard(t *testing.T) {
	t.Parallel()
	cards := roundparse.RoundCards(agentfake.DesignRoundText(agentfake.DesignTurnText))
	if len(cards) != 1 {
		t.Fatalf("text round cards = %+v, want 1", cards)
	}
	if c := cards[0]; c.Kind != "text" || c.Label != "13" || len(c.Options) != 0 || c.Note != "" {
		t.Errorf("text round card = %+v, want a text card Q13 with no options and no note", c)
	}
}

func TestAgentfakeClaimCardsRound_ParsesToOneYesNoCardPerWrongClaim(t *testing.T) {
	t.Parallel()
	text := agentfake.DesignRoundText(agentfake.DesignTurnClaimCards)
	cards := roundparse.RoundCards(text)
	if len(cards) != 1 {
		t.Fatalf("claim round cards = %+v, want one for the one wrong claim", cards)
	}
	c := cards[0]
	if c.Kind != "yes-no" || c.Note != "" {
		t.Errorf("claim card = %+v, want a clean yes-no card", c)
	}
	for _, want := range []string{
		agentfake.WrongClaim, agentfake.WrongClaimProof, agentfake.WrongClaimFound, agentfake.WrongClaimFix,
		"**Not verified** (information, no answer needed)", agentfake.UnverifiedClaim, agentfake.UnverifiedClaimProof,
	} {
		if !strings.Contains(c.Body, want) {
			t.Errorf("claim card body %q lacks %q", c.Body, want)
		}
	}
}

func TestGxDesignFinalReviewTemplate_IsOneCard(t *testing.T) {
	t.Parallel()
	md, err := skills.Bundle.ReadFile("gx-design/final-review.md")
	if err != nil {
		t.Fatalf("read final-review.md: %v", err)
	}
	templates := fencedBlocks(string(md), "````")
	if len(templates) != 1 {
		t.Fatalf("got %d card templates, want 1", len(templates))
	}
	a, ok := designActionable(templates[0], designRef, "claude", false)
	if !ok || !a.Grilling {
		t.Errorf("template yields (%+v, %v), want the grilling Actionable", a, ok)
	}
	cards := roundparse.RoundCards(templates[0])
	if len(cards) != 1 {
		t.Fatalf("got %d cards, want 1", len(cards))
	}
	card := cards[0]
	if card.Title != "Final review" || card.Kind != ticketlog.QuestionYesNo || card.Recommended != "yes" {
		t.Errorf("card title, kind, recommended = %q, %q, %q", card.Title, card.Kind, card.Recommended)
	}
	if lines := choiceLine.FindAllString(card.Body, -1); len(lines) != 10 {
		t.Errorf("card body has %d choice lines, want 10:\n%s", len(lines), card.Body)
	}
	_, afterChoices, _ := strings.Cut(card.Body, "\n10. ")
	_, leftOut, ok := strings.Cut(afterChoices, "Left out:\n")
	if !ok || !strings.Contains(leftOut, "- <n> more left-out items are in the spec.") {
		t.Errorf("card body lacks the Left out block and its count of the rest after the choices:\n%s", card.Body)
	}
	if len(card.Links) != 3 {
		t.Errorf("card links = %+v, want the full list, a fixed mock and the spec", card.Links)
	}
	if card.Yes == "" || card.No == "" {
		t.Errorf("card buttons = %q, %q, want both texts", card.Yes, card.No)
	}
}

func TestGxGrillingAllDefaultedTemplate_IsGrilling(t *testing.T) {
	t.Parallel()
	var found string
	for _, b := range fencedBlocks(skillText(t, "gx-grilling"), "````") {
		if strings.Contains(b, "Accept these defaults?") {
			found = b
		}
	}
	if found == "" {
		t.Fatal("gx-grilling has no all-defaulted round template")
	}
	a, ok := designActionable(found, designRef, "claude", false)
	if !ok || !a.Grilling || a.Reason != grillingReason {
		t.Errorf("all-defaulted template yields (%+v, %v), want the grilling Actionable", a, ok)
	}
	if cards := roundparse.RoundCards(found); len(cards) != 1 || strings.Contains(cards[0].Body, "Decided unless") {
		t.Errorf("all-defaulted template cards = %+v, want one card without the defaults", cards)
	}
}
