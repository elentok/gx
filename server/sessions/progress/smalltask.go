package progress

import (
	"cmp"
	"time"

	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
	wireprogress "github.com/elentok/gx/server/wire/progress"
	"github.com/elentok/gx/spendstore"
)

// runReport is what a report adds to its Small task run. It is collected under
// the session meta lock and written after it.
type runReport struct {
	id           string
	conversation string
	// write is what this report changes besides the conversation; nil for none.
	write func(*spendstore.SmallTasks, time.Time) error
}

// reportOf is the report of a chat whose saved record is m, about its list.
func reportOf(m sessions.Meta) runReport {
	if m.Progress == nil {
		return runReport{}
	}
	return runReport{id: m.Progress.RunID, conversation: cmp.Or(m.ConversationID, m.Progress.ConversationID)}
}

// endOfRun ends the run of a list that left its chat; replacedBy is the run of
// the list that took its place, "" for none. It names no conversation: the one
// the chat is in now is not the run's.
func endOfRun(runID, replacedBy string) runReport {
	return runReport{id: runID, write: func(s *spendstore.SmallTasks, at time.Time) error {
		return s.DropSmallTaskRun(runID, replacedBy, at)
	}}
}

// runID is the list's Small task run; "" for no list or no run.
func runID(list *wireprogress.ProgressList) string {
	if list == nil {
		return ""
	}
	return list.RunID
}

// record writes a report that was not refused. A failure is only logged: the
// agent's report has already succeeded.
func (rp *Reporter) record(res wire.SessionResult, r runReport) {
	if res.Refused || r.id == "" {
		return
	}
	at := time.Now()
	err := spendstore.WithSmallTasks(rp.StateDir, func(s *spendstore.SmallTasks) error {
		if r.write != nil {
			if err := r.write(s, at); err != nil {
				return err
			}
		}
		return s.AddSmallTaskConversation(r.id, r.conversation)
	})
	if err != nil {
		rp.Log.Warn("small task run not saved", "run", r.id, "err", err)
	}
}
