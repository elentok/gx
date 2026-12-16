package lifecycle

import (
	"context"
	"log/slog"
	"time"
)

// StartupHost is what the root gives the start-up steps.
type StartupHost interface {
	// MigrationsDone is closed once the start-up migrations have ended, pass or fail.
	MigrationsDone() <-chan struct{}
	// EndStartup marks the start-up steps as ended.
	EndStartup()
	// FinishPromotes finishes the promotes that the last stop cut off.
	FinishPromotes()
	Rescan()
	RecoverMerges()
	ReclaimRuns()
	// ReplayRemoved replays the failures recovery skipped on an epic that has a queue
	// entry again, which a stop between the queue write and the replay left undone.
	ReplayRemoved()
	LogFlushingRunners()
	PruneLogs(now time.Time)
}

// Startup runs the steps that read tickets once the migrations have ended.
type Startup struct {
	host StartupHost
	log  *slog.Logger
}

// NewStartup returns the start-up steps over host.
func NewStartup(host StartupHost, log *slog.Logger) *Startup {
	return &Startup{host: host, log: log}
}

// Rescan rescans the store now, as a ping or the watch would, once the
// migrations have ended: a rescan reads nothing until then.
func (st *Startup) Rescan() {
	<-st.host.MigrationsDone()
	st.host.Rescan()
}

// Run waits for the store watch to be armed and the migrations to end, then runs
// the steps that read tickets. It ends the start-up in every case, also when ctx
// ends first. A project whose migration failed is scanned and recovered like the
// rest.
func (st *Startup) Run(ctx context.Context, watchArmed <-chan struct{}) {
	defer st.host.EndStartup()
	// An edit between the first scan and an unarmed watch would raise no event.
	for _, ready := range []<-chan struct{}{watchArmed, st.host.MigrationsDone()} {
		select {
		case <-ready:
		case <-ctx.Done():
		}
		if ctx.Err() != nil {
			return
		}
	}
	// Before any scan of this run: a scan drops the workspace members of epics
	// that are gone.
	st.step("finish-promotes", st.host.FinishPromotes)
	// The first scan comes before the rest: it fills the index the steps below
	// read, and it also raises the parent defects.
	st.step("first-rescan", st.host.Rescan)
	st.step("recover-merges", st.host.RecoverMerges)
	// Running agents stay invisible to a restart, only a little later.
	st.step("reclaim-runs", st.host.ReclaimRuns)
	st.step("replay-removed", st.host.ReplayRemoved)
	st.host.LogFlushingRunners()
	st.host.PruneLogs(time.Now())
}

func (st *Startup) step(name string, run func()) {
	st.log.Info("startup step", "step", name)
	run()
}
