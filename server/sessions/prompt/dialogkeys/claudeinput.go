package dialogkeys

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
)

// chatAboutReason is what Claude reads for "Chat about this". It must read as
// the person's reply: other wordings made Claude report a blocked hook.
const chatAboutReason = `The user chose "Chat about this": they want to clarify these questions before answering. This is their reply, not an error, so do not mention a hook, a block or an error. Ask them what they want to discuss, then wait.`

// AnswerAt is answers[i], or the empty answer past the end.
func AnswerAt(answers []wire.SessionAnswer, i int) wire.SessionAnswer {
	if i < len(answers) {
		return answers[i]
	}
	return wire.SessionAnswer{}
}

// HasPreviews says whether the card shows a preview.
func HasPreviews(held ops.AskHookRequest) bool {
	return slices.ContainsFunc(held.Questions, ops.AskHookQuestion.HasPreview)
}

// ChatReason is chatAboutReason with one line per noted question.
func ChatReason(held ops.AskHookRequest, answers []wire.SessionAnswer) string {
	var titles []string
	for _, q := range held.Questions {
		titles = append(titles, q.Question)
	}
	return strings.Join(append([]string{chatAboutReason}, ChatNoteLines(titles, answers)...), "\n")
}

// ChatNoteLines is one line per noted question; answers line up with titles.
func ChatNoteLines(titles []string, answers []wire.SessionAnswer) []string {
	var lines []string
	for i, title := range titles {
		if n := NoteLine(AnswerAt(answers, i).Note); n != "" {
			lines = append(lines, fmt.Sprintf(`Their note on "%s": "%s"`, title, n))
		}
	}
	return lines
}

// ClaudeUpdatedInput is the AskUserQuestion input that answers the call: the
// original questions, answers keyed by question text (multi-select labels
// joined with ", "), and the per-question notes as annotations. A refusal
// message says which question is not answered right.
func ClaudeUpdatedInput(held ops.AskHookRequest, answers []wire.SessionAnswer) (json.RawMessage, string) {
	type option struct {
		Label       string `json:"label"`
		Description string `json:"description"`
		Preview     string `json:"preview,omitempty"`
	}
	type question struct {
		Question    string   `json:"question"`
		Header      string   `json:"header"`
		MultiSelect bool     `json:"multiSelect"`
		Options     []option `json:"options"`
	}
	type annotation struct {
		Notes string `json:"notes"`
	}
	var qs []question
	given := map[string]string{}
	notes := map[string]annotation{}
	for i, q := range held.Questions {
		a := AnswerAt(answers, i)
		text := strings.TrimSpace(a.Text)
		cq := question{Question: q.Question, Header: q.Header, MultiSelect: q.MultiSelect, Options: []option{}}
		for _, o := range q.Options {
			cq.Options = append(cq.Options, option{o.Label, o.Description, o.Preview})
		}
		picks, err := PickedIDs(a, len(q.Options))
		if err != nil {
			return nil, fmt.Sprintf("%v of question %d", err, i+1)
		}
		other := slices.Contains(picks, PickOther)
		if q.HasPreview() && (other || text != "") {
			return nil, fmt.Sprintf("question %d takes only a listed option", i+1)
		}
		if other && text == "" {
			return nil, fmt.Sprintf("question %d needs text for Other", i+1)
		}
		var parts []string
		for _, p := range picks {
			if p == PickOther {
				parts = append(parts, text)
			} else {
				parts = append(parts, q.Options[p].Label)
			}
		}
		if text != "" && !other {
			parts = append(parts, text)
		}
		if len(parts) == 0 {
			return nil, fmt.Sprintf("question %d needs an answer", i+1)
		}
		if !q.MultiSelect && len(parts) > 1 {
			return nil, fmt.Sprintf("question %d takes one answer", i+1)
		}
		qs = append(qs, cq)
		given[q.Question] = strings.Join(parts, ", ")
		if n := strings.TrimSpace(a.Note); n != "" {
			notes[q.Question] = annotation{Notes: n}
		}
	}
	in := map[string]any{"questions": qs, "answers": given}
	if len(notes) > 0 {
		in["annotations"] = notes
	}
	b, err := json.Marshal(in)
	if err != nil {
		return nil, err.Error()
	}
	return b, ""
}
