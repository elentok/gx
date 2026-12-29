package ticketlog

import (
	"strings"
	"testing"
)

func questionBody(summary, block string) string {
	b := "## Question\n\n" + summary + "\n\nMore detail.\n"
	if block != "" {
		b += "\n```gx-question\n" + block + "```\n"
	}
	return b + "\n## Handoff\n\nResume at step 2.\n"
}

func TestParseQuestion_Kinds(t *testing.T) {
	tests := []struct {
		name  string
		block string
		check func(t *testing.T, q Question)
	}{
		{"no block is free text", "", func(t *testing.T, q Question) {
			if q.Kind != QuestionText || q.Detail != "More detail." {
				t.Fatalf("got %+v", q)
			}
		}},
		{"text", "type: text\n", func(t *testing.T, q Question) {
			if q.Kind != QuestionText {
				t.Fatalf("got %+v", q)
			}
		}},
		{"yes-no", "type: yes-no\nyes: ship it\nno: wait\nrecommended: yes\n", func(t *testing.T, q Question) {
			if q.Kind != QuestionYesNo || q.Yes != "ship it" || q.No != "wait" || q.Recommended != "yes" {
				t.Fatalf("got %+v", q)
			}
		}},
		{"difference key", "type: yes-no\ndifference: \"default | badge | color\"\n", func(t *testing.T, q Question) {
			if q.Difference != "default | badge | color" || q.Unit != "" {
				t.Fatalf("got %+v", q)
			}
		}},
		{"unit key", "type: yes-no\nunit: \"default | badge\"\n", func(t *testing.T, q Question) {
			if q.Unit != "default | badge" || q.Difference != "" {
				t.Fatalf("got %+v", q)
			}
		}},
		{"options", "type: options\noptions:\n  - id: a\n    label: Use A\n    consequence: fast\n  - id: b\n    label: Use B\nrecommended: a\n", func(t *testing.T, q Question) {
			if q.Kind != QuestionOptions || len(q.Options) != 2 || q.Options[0].Consequence != "fast" || q.Recommended != "a" {
				t.Fatalf("got %+v", q)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := questionBody("Which one?", tt.block)
			strict, err := ParseQuestionStrict(body)
			if err != nil {
				t.Fatal(err)
			}
			tt.check(t, strict)
			if strict.Summary != "Which one?" || strict.Handoff != "Resume at step 2." {
				t.Fatalf("got %+v", strict)
			}
			tt.check(t, ParseQuestionLenient(body))
		})
	}
}

func TestParseQuestion_YesNoRecommendedNo(t *testing.T) {
	block := "type: yes-no\nyes: ship it\nno: wait\nrecommended: no\n"
	_, strictErr := ParseQuestionStrict(questionBody("Ship?", block))
	_, blockErr := ParseQuestionBlock(block)
	for name, err := range map[string]error{"strict": strictErr, "block": blockErr} {
		if err == nil || !strings.Contains(err.Error(), "must be yes") || !strings.Contains(err.Error(), "reword") {
			t.Errorf("%s: want a reword error naming yes, got %v", name, err)
		}
	}
	if q := ParseQuestionLenient(questionBody("Ship?", block)); q.Kind != QuestionYesNo || q.Recommended != "no" {
		t.Fatalf("lenient must keep the card, got %+v", q)
	}
	ev := LogEvent{Summary: "Ship?", Block: block}
	if q := QuestionOfEvent(ev); q.Kind != QuestionYesNo || q.Recommended != "no" {
		t.Fatalf("event read must keep the card, got %+v", q)
	}
	for _, ok := range []string{"type: yes-no\n", "type: yes-no\nrecommended: yes\n"} {
		if _, err := ParseQuestionBlock(ok); err != nil {
			t.Errorf("block %q: %v", ok, err)
		}
	}
}

func TestParseQuestionStrict_RecommendedCaseFold(t *testing.T) {
	two := "type: options\noptions:\n  - {id: a, label: A}\n  - {id: b, label: B}\n"
	q, err := ParseQuestionStrict(questionBody("Q?", two+"recommended: A\n"))
	if err != nil || q.Recommended != "a" {
		t.Fatalf("got %+v, %v", q, err)
	}
	ambiguous := "type: options\noptions:\n  - {id: a, label: A}\n  - {id: A, label: B}\n"
	if _, err := ParseQuestionStrict(questionBody("Q?", ambiguous+"recommended: \"a\"\n")); err != nil {
		t.Fatalf("exact match must win: %v", err)
	}
	three := "type: options\noptions:\n  - {id: ab, label: A}\n  - {id: aB, label: B}\n"
	if _, err := ParseQuestionStrict(questionBody("Q?", three+"recommended: AB\n")); err == nil || !strings.Contains(err.Error(), "not an option id") {
		t.Fatalf("ambiguous case-fold must error, got %v", err)
	}
}

func TestParseQuestion_Links(t *testing.T) {
	body := questionBody("Which one?", "type: yes-no\nlinks:\n  - label: Mock\n    url: https://claude.ai/artifact/abc\n")
	for name, q := range map[string]Question{"lenient": ParseQuestionLenient(body)} {
		if len(q.Links) != 1 || q.Links[0].Label != "Mock" || q.Links[0].URL != "https://claude.ai/artifact/abc" {
			t.Fatalf("%s: got %+v", name, q.Links)
		}
	}
	strict, err := ParseQuestionStrict(body)
	if err != nil || len(strict.Links) != 1 {
		t.Fatalf("strict: %+v, %v", strict.Links, err)
	}
	for _, bad := range []string{
		"type: text\nlinks:\n  - label: Mock\n    url: javascript:alert(1)\n",
		"type: text\nlinks:\n  - label: Mock\n",
		"type: text\nlinks:\n  - url: https://x.test\n",
	} {
		if _, err := ParseQuestionStrict(questionBody("Q?", bad)); err == nil {
			t.Errorf("block %q: want an error", bad)
		}
	}
}

func TestParseQuestionStrict_Errors(t *testing.T) {
	opts := func(n int) string {
		s := "type: options\noptions:\n"
		for i := 0; i < n; i++ {
			s += "  - id: o" + string(rune('a'+i)) + "\n    label: L\n"
		}
		return s
	}
	tests := []struct {
		name, block, want string
	}{
		{"bad yaml", "type: [\n", "invalid gx-question YAML"},
		{"nested yes map", "type: yes-no\nyes:\n  consequence: I go ahead.\nno: \"I stop.\"\n", "`yes` must be a string"},
		{"colon in label", "type: options\noptions:\n  - id: a\n    label: Fix: now\n  - id: b\n    label: B\n", "wrap the label, consequence, yes and no values in double quotes"},
		{"unknown type", "type: poll\n", "unknown question type"},
		{"question key", "type: yes-no\nquestion: \"Go ahead?\"\n", "`question` is not a block key (the question text goes in the card above the block"},
		{"prompt key on text", "type: text\nprompt: \"Why?\"\n", "`prompt` is not a block key (the question text goes in the card above the block"},
		{"unknown key", "type: text\nfoo: 1\n", "`foo` is not a block key (allowed: type, yes, no, options, recommended, links, difference, unit, fork)"},
		{"difference in an option", "type: options\noptions:\n  - {id: approve, label: A, difference: x}\n  - {id: b, label: B}\n", "`difference` is not an option key (allowed: id, label, consequence); put `difference` at the top level of the block"},
		{"unit in an option", "type: options\noptions:\n  - {id: approve, label: A, unit: x}\n  - {id: b, label: B}\n", "put `unit` at the top level of the block"},
		{"other key in an option", "type: options\noptions:\n  - {id: a, label: A, foo: x}\n  - {id: b, label: B}\n", "`foo` is not an option key (allowed: id, label, consequence)"},
		{"difference on text", "type: text\ndifference: \"a | b | c\"\n", "only on `type: yes-no`, or `type: options` with an option whose id is `approve`"},
		{"duplicate ids", "type: options\noptions:\n  - {id: a, label: A}\n  - {id: a, label: B}\n", "duplicate option id"},
		{"recommended outside options", opts(2) + "recommended: zz\n", "not an option id"},
		{"recommended not yes/no", "type: yes-no\nrecommended: maybe\n", "not yes or no"},
		{"one option", opts(1), "2 to 6 options, got 1"},
		{"seven options", opts(7), "2 to 6 options, got 7"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := questionBody("Which one?", tt.block)
			_, err := ParseQuestionStrict(body)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want containing %q", err, tt.want)
			}
			q := ParseQuestionLenient(body)
			if q.Kind != QuestionText || len(q.Options) != 0 || q.Summary != "Which one?" {
				t.Fatalf("lenient should read free text, got %+v", q)
			}
		})
	}
}

func TestParseQuestion_KeyForms(t *testing.T) {
	approve := "type: options\noptions:\n  - {id: approve, label: A}\n  - {id: b, label: B}\n"
	for _, block := range []string{
		"type: yes-no\nunit: \"a\"\n",
		approve + "difference: \"a | b | c\"\n",
		"type: text\nfork: chain\nunit: \"a\"\n",
	} {
		if _, err := ParseQuestionStrict(questionBody("Q?", block)); err != nil {
			t.Errorf("block %q: %v", block, err)
		}
	}

	noApprove := "type: options\noptions:\n  - {id: a, label: A}\n  - {id: b, label: B}\nunit: \"a\"\n"
	if _, err := ParseQuestionStrict(questionBody("Q?", noApprove)); err == nil || !strings.Contains(err.Error(), "id is `approve`") {
		t.Errorf("options with no approve id: got %v", err)
	}

	// A recorded card with a key on a form that cannot approve still reads.
	old := "type: text\nunit: \"a\"\n"
	if _, err := ParseQuestionStrict(questionBody("Q?", old)); err == nil {
		t.Error("a new text question with a key must be refused")
	}
	for name, q := range map[string]Question{
		"lenient": ParseQuestionLenient(questionBody("Q?", old)),
		"event":   QuestionOfEvent(LogEvent{Summary: "Q?", Block: old}),
	} {
		if q.Unit != "a" {
			t.Errorf("%s: got %+v", name, q)
		}
	}
}

func TestParseQuestion_SummaryTooLong(t *testing.T) {
	body := questionBody(strings.Repeat("é", MaxQuestionSummary+1), "")
	if _, err := ParseQuestionStrict(body); err == nil {
		t.Fatal("strict should fail on long summary")
	}
	if !ParseQuestionLenient(body).SummaryTooLong() {
		t.Fatal("lenient should flag long summary")
	}
	ok := questionBody(strings.Repeat("é", MaxQuestionSummary), "")
	if _, err := ParseQuestionStrict(ok); err != nil {
		t.Fatal(err)
	}
}

func TestParseQuestionStrict_MissingSection(t *testing.T) {
	if _, err := ParseQuestionStrict("## Handoff\n\nx\n"); err == nil {
		t.Fatal("want error")
	}
}
