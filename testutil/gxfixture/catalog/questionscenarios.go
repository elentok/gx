package catalog

import (
	"fmt"
	"slices"
	"strings"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/questionseed"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

// OptionPreviewShapes are the --shape names of the option-preview scenario; the
// first is the default.
var OptionPreviewShapes = []string{"all", "multi", "wide-long", "screen"}

// OptionPreviewScenario is the option-preview scenario in the given shape: one
// plain chat that holds a question with Option previews. "multi" asks two
// preview questions and one without previews in the same call. "wide-long" asks
// one question whose first preview is wider and longer than the pane. "screen"
// draws the dialog with no hook, so gx has to read it off the terminal.
func OptionPreviewScenario(shape string) (spec.Scenario, bool) {
	if !slices.Contains(OptionPreviewShapes, shape) {
		return spec.Scenario{}, false
	}
	questions := []agentfake.AskQuestion{{
		Question: "Which layout?",
		Options: []agentfake.AskOption{
			{Label: "Sidebar", Description: "left nav", Preview: `┌──────┬──────────────────────────┐
│ nav  │ main content             │
│      │                          │
│      │                          │
└──────┴──────────────────────────┘`},
			{Label: "Stacked", Description: "top nav", Preview: `┌─────────────────────────────────┐
│ nav                             │
├─────────────────────────────────┤
│ main content                    │
└─────────────────────────────────┘`},
			{Label: "Grid", Description: "cards", Preview: `┌──────────┬──────────┬──────────┐
│ card     │ card     │ card     │
├──────────┼──────────┼──────────┤
│ card     │ card     │ card     │
└──────────┴──────────┴──────────┘`},
		},
	}}
	if shape == "multi" {
		questions = append(questions,
			agentfake.AskQuestion{Question: "Which header?", Options: []agentfake.AskOption{
				{Label: "Compact", Description: "one line", Preview: "│ gx · search          │"},
				{Label: "Tall", Description: "two lines", Preview: "│ gx                   │\n│ search               │"},
			}},
			agentfake.AskQuestion{Question: "Which color?", Options: []agentfake.AskOption{
				{Label: "Red", Description: "warm"},
				{Label: "Blue", Description: "cool"},
			}},
		)
	}
	if shape == "wide-long" {
		questions = []agentfake.AskQuestion{wideLongQuestion()}
	}
	control := &agentfake.Control{Action: agentfake.ActionAskQuestion,
		Ask: &agentfake.AskCall{ToolUseID: "toolu_fixture_preview", Questions: questions}}
	if shape == "screen" {
		control = &agentfake.Control{Action: agentfake.ActionAskScreen,
			AskScreen: &agentfake.AskScreen{Questions: questions}}
	}
	return spec.Scenario{Chat: true, Sessions: []spec.SessionSpec{{Project: project, Prompt: "hello", Read: true,
		Control: control}}}, true
}

// wideLongQuestion has a preview that overflows the pane both ways.
func wideLongQuestion() agentfake.AskQuestion {
	var code strings.Builder
	code.WriteString("func (s *Server) registerClaudeQuestion(ctx context.Context, session SessionID, call ToolCall) (QuestionCard, error) {\n")
	for i := 1; i <= 22; i++ {
		fmt.Fprintf(&code, "\tif err := s.step%d(ctx, session, call); err != nil {\n\t\treturn QuestionCard{}, err\n\t}\n", i)
	}
	code.WriteString("}")
	return agentfake.AskQuestion{Question: "How should the handler be split?", Options: []agentfake.AskOption{
		{Label: "One function", Description: "all steps inline", Preview: code.String()},
		{Label: "Step table", Description: "a slice of steps", Preview: "var steps = []step{s.step1, s.step2}"},
	}}
}

// questionOptions is the options block both long-question tickets share.
const questionOptions = `type: options
recommended: b
options:
  - id: a
    label: Keep the current layout
    consequence: Nothing changes and the long question stays hard to read.
  - id: b
    label: Clamp the title and fold the body
    consequence: The page stays short, and a tap opens the full text.
  - id: c
    label: Move the question to its own page
    consequence: Every ask gets room, but answering takes one more tap.
`

// oneOffQuestion is the one-off-question scenario: a One-off (the one-offs
// epic) with one open agent question and no live agent, so the web shows Cancel.
func oneOffQuestion() scenario {
	return scenario{
		Epics: []epic{{Project: project, Name: "one-offs", Tickets: []ticket{
			{ID: "01", Slug: "asks", Opts: servertest.TicketOpts{PauseReason: "self-reported"}},
		}}},
		Questions: map[string]questionseed.Question{
			project + ":one-offs/01": {
				Summary: "Keep the card as it is?",
				Text:    "One line of context.",
				Block:   questionOptions,
				Handoff: "Nothing else changed.",
			},
		},
	}
}

// permissionQuestion is the permission scenario: the agent asks the fake's
// options question, the ticket pauses, then the live agent blocks on a Bash
// permission prompt (agentfake.BehaviourAskPermission).
func permissionQuestion() scenario {
	const addr = project + ":permission-epic/01"
	return scenario{
		Epics: []epic{{Project: project, Name: "permission-epic", Tickets: []ticket{
			{ID: "01", Slug: "asks-then-blocks", Opts: servertest.TicketOpts{}},
		}}},
		Behaviour: map[string]string{addr: agentfake.BehaviourAskPermission},
		Queue:     []string{project + ":permission-epic"},
	}
}

// longQuestion is the long-question scenario: one open agent question with a
// long title, a bullet body and two earlier rounds, and one short one. Its epic
// is not queued, so nothing launches under the paused tickets.
func longQuestion() scenario {
	const addr = project + ":long-question-epic/"
	pause := servertest.TicketOpts{PauseReason: "self-reported"}
	return scenario{
		Epics: []epic{{Project: project, Name: "long-question-epic", Tickets: []ticket{
			{ID: "01", Slug: "long-question", Opts: pause},
			{ID: "02", Slug: "short-question", Opts: pause},
		}}},
		Questions: map[string]questionseed.Question{
			addr + "01": {
				Summary: "Should the queue card clamp a long question title to three lines, or show all of it on a narrow phone screen?",
				Text: "The agent found a few ways to lay out a long ask on a phone:\n\n" +
					"- clamp the title to three lines and show the rest on a tap\n" +
					"- show the whole title and shrink the body text\n" +
					"- split the title from the body with a rule\n" +
					"- keep the options block above the fold\n" +
					"- move the notes under the options",
				Block:   questionOptions,
				Handoff: "I read the queue card and its tests. Both layouts pass them. The clamp keeps the card short.",
				Earlier: []questionseed.Round{
					{
						Summary: "Which heading level should the question use?",
						Text:    "The card has no heading yet.",
						Handoff: "I found two heading levels in the page styles.",
						Reply:   "Use the second level.",
					},
					{
						Summary: "Should the options sit above or below the body?",
						Text:    "The body is short in most asks.",
						Block:   questionOptions,
						Handoff: "Both orders read well in the mock.",
						Choice:  "a",
						Note:    "Below the body, so the context comes first.",
					},
				},
			},
			addr + "02": {
				Summary: "Keep the card as it is?",
				Text:    "One line of context.",
				Block:   questionOptions,
				Handoff: "Nothing else changed.",
			},
		},
	}
}
