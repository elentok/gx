package recovery

import (
	"fmt"
	"os"
	"strings"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// VerifyEveryStory opens every verify launch note: the lists adjust the
// scope, they never narrow it to the listed stories.
const VerifyEveryStory = "verify every story in the ticket; the lists below only adjust that"

// VerifyResumeNote is what a verify agent is told on top of the skill command:
// which stories have a verdict that stands at head (skip them), which have one
// that does not (check them again) and which have none yet. A ticket with
// neither Verified entries nor Stories gets no note. When every unit of
// ## Stories has a verdict at head, the note asks only for the finish.
func VerifyResumeNote(t tickets.Ticket, head string) string {
	if !t.IsVerify() {
		return ""
	}
	raw, err := os.ReadFile(t.Path)
	if err != nil {
		return ""
	}
	body := schema.ParseBody(string(raw))
	entries := schema.ParseVerified(body)
	units := schema.ParseStories(body)
	if len(entries) == 0 && len(units) == 0 {
		return ""
	}
	// The latest entry per story wins.
	latest := map[string]schema.VerifiedEntry{}
	var order []string
	for _, e := range entries {
		if _, seen := latest[e.Story]; !seen {
			order = append(order, e.Story)
		}
		latest[e.Story] = e
	}
	var skip, recheck, unrecorded []string
	// With a ## Stories section the ticket owns the unit list, so a trimmed
	// ## Verified cannot shrink what is checked.
	if len(units) > 0 {
		order = units
	}
	for _, s := range order {
		e, ok := latest[s]
		switch {
		case !ok:
			unrecorded = append(unrecorded, "- "+s)
		case e.Counts(head):
			skip = append(skip, fmt.Sprintf("- %s (%s @ %s)", e.Story, e.Verdict, e.Commit))
		default:
			recheck = append(recheck, fmt.Sprintf("- %s (%s @ %s)", e.Story, e.Verdict, e.Commit))
		}
	}
	skipped := fmt.Sprintf("Skip these stories, checked at HEAD:\n%s\n", strings.Join(skip, "\n"))
	// Only ## Stories proves the list is whole: a trimmed ## Verified would pass as
	// fully checked.
	if len(units) > 0 && len(recheck) == 0 && len(unrecorded) == 0 {
		return strings.TrimSpace(fmt.Sprintf("Every story already has a verdict at HEAD %s. Check no story again. "+
			"Go straight to the skill's closing steps (Part close-out, or steps 5 to 7 for a lone or collect ticket), "+
			"skip any closing step the ticket already shows as done, and report `finished`. "+
			"Failed and unchecked verdicts still go through those steps.\n%s", head, skipped))
	}
	var b strings.Builder
	b.WriteString(VerifyEveryStory + "\n")
	if len(entries) > 0 {
		fmt.Fprintf(&b, "This is a relaunch. HEAD is %s. The ticket's ## Verified section records earlier verdicts.\n", head)
	} else {
		fmt.Fprintf(&b, "HEAD is %s.\n", head)
	}
	// `verified add` refuses a Mock states unit, so each gets its own command.
	var stories, mocks []string
	for _, u := range units {
		if strings.HasPrefix(u, schema.MockStatesKey("")) {
			mocks = append(mocks, u)
		} else {
			stories = append(stories, u)
		}
	}
	if len(stories) > 0 {
		fmt.Fprintf(&b, "Record each verdict with `%s`, with the unit key exactly as in ## Stories: %s\n",
			schema.VerifiedAddCommand(t.Path), strings.Join(stories, "; "))
	}
	for _, u := range mocks {
		fmt.Fprintf(&b, "Record %s part by part with `%s`\n", u, schema.UnitRecordCommand(t.Path, u))
	}
	if len(skip) > 0 {
		b.WriteString(skipped)
	}
	if len(recheck) > 0 {
		fmt.Fprintf(&b, "Re-check these stories, the earlier verdict does not count at HEAD:\n%s\n", strings.Join(recheck, "\n"))
	}
	if len(unrecorded) > 0 {
		fmt.Fprintf(&b, "Not yet checked:\n%s\n", strings.Join(unrecorded, "\n"))
	}
	return strings.TrimSpace(b.String())
}
