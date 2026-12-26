package judges

import (
	"fmt"
	"slices"
	"strings"

	"github.com/elentok/gx/mockapprovals"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/tickets/ticketspec"
)

// submission is what a submit's checks know besides the result.
type submission struct {
	record
	// epicPath is the epic a ready result's parts would join.
	epicPath string
	command  func(words, flags []string) []ticketspec.CommandProblem
	// asked says an earlier judge already asked this follow-up's one question.
	asked bool
}

// submitChecks is every check of a submit. Each returns all its reasons to
// refuse, one short line each, so the Judge can fix them in one go.
var submitChecks = []func(submission, wirejudges.Result) []string{
	checkRead,
	checkFields,
	checkClose,
	checkParts,
	checkQuestion,
	checkBacklog,
}

// refusals lists why gx refuses result from s's Judge, none when it takes it.
func refusals(s submission, result wirejudges.Result) []string {
	var reasons []string
	for _, check := range submitChecks {
		reasons = append(reasons, check(s, result)...)
	}
	return reasons
}

// A refusal is a tool answer, which has a token limit.
const (
	maxReasonRunes  = 300
	maxRefusalBytes = 20_000
)

// refusalText joins reasons, cut to what a tool answer holds.
func refusalText(reasons []string) string {
	var b strings.Builder
	for i, reason := range reasons {
		if runes := []rune(reason); len(runes) > maxReasonRunes {
			reason = string(runes[:maxReasonRunes]) + "…"
		}
		if i > 0 {
			if b.Len()+len(reason) >= maxRefusalBytes {
				fmt.Fprintf(&b, "\nand %d more misses", len(reasons)-i)
				break
			}
			b.WriteByte('\n')
		}
		b.WriteString(reason)
	}
	return b.String()
}

func checkRead(s submission, _ wirejudges.Result) []string {
	if s.allRead() {
		return nil
	}
	// Nothing read yet leaves no list at all, which also means part 1.
	unread := max(slices.Index(s.Read, false), 0)
	return []string{fmt.Sprintf("read every part of your assignment first, from part %d", unread+1)}
}

// checkFields checks what every kind needs, and refuses the fields of other kinds.
func checkFields(_ submission, result wirejudges.Result) []string {
	var reasons []string
	if blank(result.Evidence) {
		reasons = append(reasons, "`evidence` is empty")
	}
	kind := result.Result
	isClose := kind == wirejudges.ResultClose
	isReady := hasParts(result)
	isBacklog := kind == wirejudges.ResultBacklog
	if !isClose && !isReady && !isBacklog {
		return append(reasons, fmt.Sprintf("unknown result %q", kind))
	}
	for _, field := range []struct {
		name         string
		set, allowed bool
	}{
		{"closeReason", result.CloseReason != "", isClose},
		{"duplicateOf", result.DuplicateOf != "", isClose},
		{"parts", len(result.Parts) > 0, isReady},
		{"sameCause", result.SameCause != "", isReady},
		{"decisions", len(result.Decisions) > 0, isReady},
		{"question", result.Question != nil, kind == wirejudges.ResultReadyQuestion},
		{"backlogType", result.BacklogType != "", isBacklog},
		{"backlog", result.Backlog != "", isBacklog},
		{"openQuestions", len(result.OpenQuestions) > 0, isBacklog},
	} {
		if field.set && !field.allowed {
			reasons = append(reasons, fmt.Sprintf("`%s` does not belong to a %s result", field.name, kind))
		}
	}
	return reasons
}

// hasParts reports whether result's kind is one that gives ticket parts.
func hasParts(result wirejudges.Result) bool {
	return result.Result == wirejudges.ResultReady || result.Result == wirejudges.ResultReadyQuestion
}

func checkClose(s submission, result wirejudges.Result) []string {
	if result.Result != wirejudges.ResultClose {
		return nil
	}
	if s.NoClose {
		return []string{"the person reopened this follow-up: do not close it again, submit a ready, ready_question or backlog result"}
	}
	const choices = "fixed, obsolete or duplicate"
	if result.CloseReason == "" {
		return []string{"a close needs `closeReason`: " + choices}
	}
	if _, ok := closedAs[result.CloseReason]; !ok {
		return []string{fmt.Sprintf("unknown close reason %q: use %s", result.CloseReason, choices)}
	}
	if result.CloseReason != wirejudges.CloseDuplicate {
		if result.DuplicateOf != "" {
			return []string{"`duplicateOf` is only for a duplicate"}
		}
		return nil
	}
	if _, ok := s.Listed[result.DuplicateOf]; !ok {
		return []string{"`duplicateOf` must be an address from the lists in your assignment"}
	}
	return nil
}

func checkParts(s submission, result wirejudges.Result) []string {
	if !hasParts(result) {
		return nil
	}
	if len(result.Parts) == 0 {
		return []string{fmt.Sprintf("a %s result needs at least one part", result.Result)}
	}
	var reasons, blankBodies []string
	var parts []ticketspec.Part
	for i, p := range result.Parts {
		part := ticketspec.Part{Body: p.Body}
		add := func(format string, args ...any) {
			reasons = append(reasons, fmt.Sprintf("part %d: ", i+1)+fmt.Sprintf(format, args...))
		}
		if blank(p.Title) {
			add("`title` is empty")
		}
		if blank(p.Body) {
			add("`body` is empty")
			blankBodies = append(blankBodies, fmt.Sprintf("part %d: ", i+1))
		}
		if p.Estimate <= 0 {
			add("`estimate` must be a positive number of tokens")
		}
		if limit := s.maxPart(); p.Estimate > limit {
			add("`estimate` %d is over the limit of %d tokens per part: split the work into chained parts, each blocked by the one before", p.Estimate, limit)
		}
		// i is the count of the parts before this one, so the one before is part i.
		if i > 0 && !slices.Contains(p.BlockedBy, i) {
			add("parts of one result are chained: this part must be blocked by part %d", i)
		}
		if len(p.Files) == 0 {
			add("`files` is empty")
		}
		for _, b := range p.BlockedBy {
			// i is the count of the parts before this one.
			if b < 1 || b > i {
				add("blocker %d is not an earlier part", b)
				continue
			}
			part.BlockedBy = append(part.BlockedBy, b)
		}
		parts = append(parts, part)
	}
	// Every part goes in, so the numbers stay right. What is reported above is
	// left out of the shared check's misses.
	misses := ticketspec.CheckParts(ticketspec.PartsCheck{
		Parts: parts, Root: s.Checkout, EpicPath: s.epicPath, Command: s.command,
		Removed: mockapprovals.RemovedIn(s.epicPath),
	})
	for _, miss := range misses {
		if !slices.ContainsFunc(blankBodies, func(name string) bool { return strings.HasPrefix(miss, name) }) {
			reasons = append(reasons, miss)
		}
	}
	return reasons
}

func checkQuestion(s submission, result wirejudges.Result) []string {
	if result.Result != wirejudges.ResultReadyQuestion {
		return nil
	}
	if s.asked {
		return []string{"this follow-up was already asked its one question: decide alone and submit a ready, close or backlog result"}
	}
	q := result.Question
	if q == nil {
		return []string{"a ready_question result needs `question`"}
	}
	var reasons []string
	if blank(q.Text) {
		reasons = append(reasons, "`question.text` is empty")
	}
	if len(q.Options) < wirejudges.MinQuestionOptions || len(q.Options) > wirejudges.MaxQuestionOptions {
		reasons = append(reasons, fmt.Sprintf("`question.options` needs %d to %d options",
			wirejudges.MinQuestionOptions, wirejudges.MaxQuestionOptions))
	}
	if !slices.Contains(q.Options, q.Recommended) {
		reasons = append(reasons, "`question.recommended` must be one of the options, word for word")
	}
	return reasons
}

func checkBacklog(s submission, result wirejudges.Result) []string {
	if result.Result != wirejudges.ResultBacklog {
		return nil
	}
	var reasons []string
	if result.BacklogType != wirejudges.BacklogGrilling && result.BacklogType != wirejudges.BacklogResearch {
		reasons = append(reasons, "`backlogType` must be grilling or research")
	}
	if len(result.OpenQuestions) == 0 {
		reasons = append(reasons, "a backlog result needs `openQuestions`")
	}
	switch {
	case len(s.Backlogs) == 0:
		if result.Backlog != "" {
			reasons = append(reasons, "`backlog` must be empty: the project has no Backlog")
		}
	case !slices.Contains(s.Backlogs, result.Backlog):
		reasons = append(reasons, "`backlog` must be one of: "+strings.Join(s.Backlogs, ", "))
	}
	return reasons
}

func blank(s string) bool { return strings.TrimSpace(s) == "" }
