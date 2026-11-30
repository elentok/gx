package schedules

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets"
)

// LastRunsLimit is how many rows Last runs shows.
const LastRunsLimit = 10

// lateAfter is how long after its set time a run may be created and still count as on time.
const lateAfter = time.Minute

// The status word already says Skipped, so the texts do not repeat it.
var reasonText = map[string]string{
	ReasonProjectNotFound:           "The project is gone.",
	ReasonPreviousRunStarted:        "The previous run was still running.",
	ReasonPreviousRunNeedsAttention: "The previous run needs attention.",
	ReasonCouldNotStart:             "gx could not start the run.",
}

func skipText(reason string, lateLimitHours float64) string {
	if reason == ReasonLate {
		return "Past the " + strconv.FormatFloat(lateLimitHours, 'f', -1, 64) + " h Late limit."
	}
	return reasonText[reason]
}

type lastRow struct {
	run ops.ScheduleRun
	at  time.Time
}

// LastRuns is the Schedule's newest ten runs: its One-offs from every machine
// sharing the store (live, archived and aged out) plus the skips this machine
// logged.
func LastRuns(ticketStore string, st *State, k Key, lateLimitHours float64) ([]ops.ScheduleRun, error) {
	dir := filepath.Join(ticketStore, k.Project)
	live, archived, err := tickets.LoadOneOffs(dir)
	if err != nil {
		return nil, err
	}
	aged, err := tickets.AgedOutEpics(dir)
	if err != nil {
		return nil, err
	}
	prefix := DedupeKey(k, "")
	var rows []lastRow
	add := func(epic string, tks []tickets.Ticket) {
		for _, t := range tks {
			if strings.HasPrefix(t.Unique, prefix) {
				rows = append(rows, oneOffRow(k.Project, epic, t))
			}
		}
	}
	add(tickets.OneOffsEpic, live.Tickets)
	add(tickets.ArchivedOneOffsEpic, archived.Tickets)
	for _, e := range aged {
		add(e.Name, e.Tickets)
	}
	for _, sk := range st.Skips(k) {
		rows = append(rows, lastRow{
			at: sk.SetTime,
			run: ops.ScheduleRun{
				ScheduledFor:     sk.SetTime.Format(time.RFC3339),
				CreatedAt:        sk.LoggedAt.Format(time.RFC3339),
				Status:           ops.ScheduleRunStatusSkipped,
				Reason:           sk.Reason,
				ReasonText:       skipText(sk.Reason, lateLimitHours),
				AttentionAddress: sk.Blocking,
			},
		})
	}
	slices.SortStableFunc(rows, func(a, b lastRow) int { return b.at.Compare(a.at) })
	if len(rows) > LastRunsLimit {
		rows = rows[:LastRunsLimit]
	}
	out := make([]ops.ScheduleRun, len(rows))
	for i, r := range rows {
		out[i] = r.run
	}
	return out, nil
}

func oneOffRow(project, epic string, t tickets.Ticket) lastRow {
	run := ops.ScheduleRun{
		Address: tickets.Address{Project: project, Epic: epic, ID: t.DisplayNumber()}.String(),
		Status:  oneOffStatus(t),
		Result:  t.ResultLine(),
	}
	if !t.ScheduledFor.IsZero() {
		run.ScheduledFor = t.ScheduledFor.Format(time.RFC3339)
	}
	if !t.CreatedAt.IsZero() {
		run.CreatedAt = t.CreatedAt.Format(time.RFC3339)
	}
	at := t.ScheduledFor
	if at.IsZero() {
		at = t.CreatedAt
	}
	return lastRow{run: run, at: at}
}

func oneOffStatus(t tickets.Ticket) ops.ScheduleRunStatus {
	switch t.RawStatus() {
	case tickets.StatusClaimed:
		return ops.ScheduleRunStatusRunning
	case tickets.StatusDone:
		if !t.ScheduledFor.IsZero() && t.CreatedAt.Sub(t.ScheduledFor) > lateAfter {
			return ops.ScheduleRunStatusRanLate
		}
		return ops.ScheduleRunStatusFinished
	case tickets.StatusPausedAnswer, tickets.StatusPausedRepair:
		return ops.ScheduleRunStatusPaused
	case tickets.StatusCancelled:
		return ops.ScheduleRunStatusCancelled
	default:
		return ops.ScheduleRunStatusQueued
	}
}
