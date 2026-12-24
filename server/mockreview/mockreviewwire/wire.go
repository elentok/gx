// Package mockreviewwire gives a launcher its mock review runner. It is apart
// from mockreviewrun, which server/sched imports.
package mockreviewwire

import (
	"github.com/elentok/gx/ralphloop/agent"
	harnesschoice "github.com/elentok/gx/server/harness"
	"github.com/elentok/gx/server/mockreview/mockreviewrun"
	"github.com/elentok/gx/server/sched"
	"github.com/elentok/gx/tickets"
)

// NewLauncher returns a launcher over d that runs mock reviews with check, and
// holds their agents on the claim holds of x.
func NewLauncher(d sched.LauncherDeps, x *sched.Explainer, check mockreviewrun.CheckFunc) *sched.Launcher {
	r := &mockreviewrun.Runner{
		Log: d.Log, Projects: d.Projects, Writer: d.Writer, Events: d.Events, Index: d.Index,
		Landing: d.Landing, Merger: d.Merger, Sessions: d.Sessions, Check: check,
		CommitlessRef: d.Host.CommitlessRef,
		Hold: func(project string, t tickets.Ticket, kind agent.AgentKind) (string, bool) {
			hold, held := x.ClaimHold(project, t, harnesschoice.ResolvedHarness{Harness: kind})
			return hold.Verdict, held
		},
	}
	d.Mocks = r
	l := sched.NewLauncher(d)
	r.Done = l.NotifyDone
	return l
}
