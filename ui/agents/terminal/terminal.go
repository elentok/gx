package terminal

import (
	"fmt"
	"strings"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/transcript/slidecontext"

	"github.com/elentok/gx/ui/agents/agentstyle"
)

// LastScreen is an Exited session's saved last screen; changedAt tells a
// later exit of the same session (after a resume) from the one loaded.
type LastScreen struct {
	ID        string
	ChangedAt time.Time
	Rows      []string
}

type LastScreenMsg LastScreen

// infoLines is the info row then a blank row, or none without an info row.
func infoLines(s wire.SessionInfo, now time.Time) []string {
	if info := InfoRow(s, now); info != "" {
		return []string{info, ""}
	}
	return nil
}

// InfoRow is the Actionable reason with the prompts `<leader> a` would run,
// else the status detail. A running auto-advance countdown ends it, with the
// way to cancel.
func InfoRow(s wire.SessionInfo, now time.Time) string {
	if s.Actionable.Reason != "" {
		var row string
		if s.Actionable.Kind == wire.DeliveryMaybeSent {
			text := strings.Join(strings.Fields(s.Actionable.CopyText), " ")
			row = agentstyle.Detail.Render("May not have been sent: "+text) +
				agentstyle.Action.Render("  see the screen · <leader> y: copy · no resend")
		} else {
			row = agentstyle.Reason.Render(s.Actionable.Reason)
			if len(s.Actionable.Action) > 0 {
				prompts, _ := slidecontext.Strip(strings.Join(s.Actionable.Action, " → "))
				row += agentstyle.Action.Render("  <leader> a: " + prompts)
			}
		}
		if s.AutoAdvanceAt != nil {
			left := max(s.AutoAdvanceAt.Sub(now), 0)
			row += agentstyle.Detail.Render(fmt.Sprintf("  Continuing in %ds", int((left+time.Second-1)/time.Second)))
			row += agentstyle.Action.Render("  Cancel: session menu (m)")
		}
		return row
	}
	if d := agentstyle.StatusDetail(s); d != "" {
		return agentstyle.Detail.Render(d)
	}
	return ""
}
