package judgeplay

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/skills"
)

// TextScripts plays every Judge that has no script of its own from the text of
// its assignment. The follow-up's text holds one directive line (see Decide).
type TextScripts struct {
	// RecordDir gets one record file per judge, named after the judge's address.
	RecordDir string `json:"record_dir"`
	// HookFile is read when a Judge starts: one `<address> <mode>` line per hooked
	// Judge, where address is the judge's or its follow-up's and mode is one of the
	// Hook constants. A missing file hooks nothing.
	HookFile string `json:"hook_file"`
}

// The modes of a hooked Judge.
const (
	// HookFail ends the agent before it is ready, on every attempt.
	HookFail = "fail"
	// HookHold makes the play wait on the hold file before it submits.
	HookHold = "hold"
	// HookRefuse makes the first submit one gx refuses; the next is the result.
	HookRefuse = "refuse"
)

var addressChars = regexp.MustCompile(`[^A-Za-z0-9_-]+`)

// textScript is the script of the Judge args name, hooks applied.
func (t TextScripts) textScript(args []string) (Script, error) {
	var addrs []string
	for _, flag := range []string{"--judge", "--follow-up"} {
		for i, a := range args {
			if a == flag && i+1 < len(args) {
				addrs = append(addrs, args[i+1])
			}
		}
	}
	if len(addrs) == 0 {
		return Script{}, fmt.Errorf("judgeplay: no judge in %q", args)
	}
	s := Script{Text: true, Record: filepath.Join(t.RecordDir, addressChars.ReplaceAllString(addrs[0], "_")+".jsonl")}
	if err := os.MkdirAll(t.RecordDir, 0o755); err != nil {
		return Script{}, err
	}
	raw, err := os.ReadFile(t.HookFile)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return s, err
	}
	for line := range strings.SplitSeq(string(raw), "\n") {
		address, mode, _ := strings.Cut(strings.TrimSpace(line), " ")
		if address == "" || !slices.Contains(addrs, address) {
			continue
		}
		switch mode {
		case HookFail:
			s.Behaviour = BehaviourExit
		case HookHold:
			s.Hold = true
		case HookRefuse:
			s.RefuseFirst = true
		default:
			return s, fmt.Errorf("judgeplay: hook %q: unknown mode %q", address, mode)
		}
	}
	return s, nil
}

// Decide is the results a text-driven Judge submits, in order, for assignment
// (every part joined). The first line of the follow-up that starts with
// `judge:` is the directive; no directive means `ready`:
//
//	judge: close fixed | obsolete
//	judge: close duplicate follow-up | unbuilt | backlog   (first listed ticket of that list)
//	judge: ready [cause=<word>] [files=<a,b>] [estimate=<plain tokens>] [parts=<n>] [same=<ticket>]
//	judge: ready-question [the ready keys]
//	judge: backlog grilling | research
//
// A person's note in the assignment turns any directive into a ready result
// with no question. With refuseFirst the real result comes after one gx refuses.
func Decide(assignment string, refuseFirst bool) ([]json.RawMessage, error) {
	d := directive(assignment)
	noteMarker, _, _ := strings.Cut(skills.PersonNoteStartFormat, "%s")
	hasNote := strings.Contains(assignment, noteMarker)
	var res wirejudges.Result
	fields := strings.Fields(d)
	kind, rest := "ready", []string(nil)
	if len(fields) > 0 {
		kind, rest = fields[0], fields[1:]
	}
	if hasNote && kind != "ready" {
		kind = "ready"
	}
	switch kind {
	case "close":
		var err error
		if res, err = closeResult(assignment, rest); err != nil {
			return nil, err
		}
	case "ready", "ready-question":
		res = readyResult(assignment, rest)
		if kind == "ready-question" {
			res.Result = wirejudges.ResultReadyQuestion
			res.Question = &wirejudges.Question{
				Text:        "Which of these should it do?",
				Options:     []string{"Do the small fix", "Do the full change", "Leave it"},
				Recommended: "Do the small fix",
			}
			res.Decisions = nil
		}
	case "backlog":
		if len(rest) != 1 || (rest[0] != "grilling" && rest[0] != "research") {
			return nil, fmt.Errorf("judgeplay: directive %q: backlog takes grilling or research", d)
		}
		res = wirejudges.Result{
			Result: wirejudges.ResultBacklog, Evidence: "The fake judge found open questions.",
			BacklogType: wirejudges.BacklogType(rest[0]), Backlog: firstRow(assignment, "Backlogs"),
			OpenQuestions: []string{"Which behaviour is wanted?"},
		}
	default:
		return nil, fmt.Errorf("judgeplay: unknown directive %q", d)
	}
	var out []json.RawMessage
	if refuseFirst {
		// A close with no reason is refused by every kind's checks.
		bad, _ := json.Marshal(wirejudges.Result{Result: wirejudges.ResultClose, Evidence: "The fake judge's first try."})
		out = append(out, bad)
	}
	raw, err := json.Marshal(res)
	return append(out, raw), err
}

// directive is the text after `judge:` on the first line that starts with it.
func directive(assignment string) string {
	for line := range strings.SplitSeq(assignment, "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "judge:"); ok {
			return strings.TrimSpace(rest)
		}
	}
	return ""
}

// section is the text under the "## name" heading of the assignment.
func section(assignment, name string) string {
	_, after, ok := strings.Cut(assignment, "\n## "+name+"\n")
	if !ok {
		return ""
	}
	body, _, _ := strings.Cut(after, "\n## ")
	return body
}

// firstRow is the first "- row" under heading, cut at ": ", "" when the list is empty.
func firstRow(assignment, heading string) string {
	for line := range strings.SplitSeq(section(assignment, heading), "\n") {
		if row, ok := strings.CutPrefix(line, "- "); ok {
			name, _, _ := strings.Cut(row, ": ")
			return name
		}
	}
	return ""
}

func closeResult(assignment string, args []string) (wirejudges.Result, error) {
	res := wirejudges.Result{Result: wirejudges.ResultClose, Evidence: "The fake judge checked the code."}
	if len(args) == 0 {
		return res, fmt.Errorf("judgeplay: close needs a reason")
	}
	res.CloseReason = wirejudges.CloseReason(args[0])
	if res.CloseReason != wirejudges.CloseDuplicate {
		return res, nil
	}
	heading := map[string]string{"follow-up": "Open follow-ups", "unbuilt": "Unbuilt tickets", "backlog": "Open Backlog tickets"}[strings.Join(args[1:], "")]
	if heading == "" {
		return res, fmt.Errorf("judgeplay: close duplicate takes follow-up, unbuilt or backlog")
	}
	if res.DuplicateOf = firstRow(assignment, heading); res.DuplicateOf == "" {
		return res, fmt.Errorf("judgeplay: no ticket listed under %q", heading)
	}
	return res, nil
}

// partTokens is the plain size of a part when the directive gives no estimate.
const partTokens = 3000

func readyResult(assignment string, args []string) wirejudges.Result {
	cause, files, estimate, n := "the cause", []string{"main.go"}, partTokens, 1
	same := ""
	for _, a := range args {
		key, val, _ := strings.Cut(a, "=")
		switch key {
		case "cause":
			cause = val
		case "files":
			files = strings.Split(val, ",")
		case "estimate":
			estimate, _ = strconv.Atoi(val)
		case "parts":
			n, _ = strconv.Atoi(val)
		case "same":
			same = val
		}
	}
	n = max(n, 1)
	title := "Fix the follow-up"
	for line := range strings.SplitSeq(assignment, "\n") {
		if t, ok := strings.CutPrefix(line, "# "); ok && !strings.HasPrefix(t, "Assignment") {
			title = t
			break
		}
	}
	res := wirejudges.Result{
		Result: wirejudges.ResultReady, Evidence: "Cause: " + cause + ".",
		Decisions: []string{"The fake judge decided alone."},
		SameCause: same,
	}
	for i := range n {
		p := wirejudges.Part{
			Title: title, Estimate: estimate / n, Files: files,
			Body: "## What to build\n\nFix " + cause + ".\n\n## Test seams\n\n- none — text only\n\n## Where to look\n\n- the code\n\n## Acceptance criteria\n\n- [ ] it works\n",
		}
		if n > 1 {
			p.Title += fmt.Sprintf(" (part %d)", i+1)
		}
		if i > 0 {
			p.BlockedBy = []int{i}
		}
		res.Parts = append(res.Parts, p)
	}
	return res
}
