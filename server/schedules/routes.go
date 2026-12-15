package schedules

import (
	"errors"
	"net/http"
	"time"

	schedrec "github.com/elentok/gx/schedules"
	"github.com/elentok/gx/schedules/dailyrun"
	"github.com/elentok/gx/server/broker"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
)

// Schedules serves the read routes over the stored Schedules and this
// machine's state.
type Schedules struct {
	Store       *schedrec.Store
	State       *State
	TicketStore string
	// Projects lists the registered project names.
	Projects func() ([]string, error)
	// DefaultHarness is the name the Default resolves to for a project.
	DefaultHarness func(project string) string
	Now            func() time.Time // nil means time.Now
	// Events publishes schedules-changed after a write.
	Events *broker.Broker
	// Check runs one scheduler check; a delete uses it to tidy at once.
	Check func()
	// RunNow starts one run of a Schedule now.
	RunNow func(sc schedrec.Schedule, registered bool) (ops.ScheduleRunNowResult, error)
}

// Routes lists the read routes. The getter is called per request.
func Routes(get func() *Schedules) []wire.Route {
	return append([]wire.Route{
		{Pattern: "GET /v1/schedules", Web: wire.WebRead, Handler: func(w http.ResponseWriter, r *http.Request) { get().listRead(w, r) }},
		{Pattern: "GET /v1/schedules/show", Web: wire.WebRead, Handler: func(w http.ResponseWriter, r *http.Request) { get().showRead(w, r) }},
		{Pattern: outputRoute, Web: wire.WebReadPrefix, WebHandler: func(w http.ResponseWriter, r *http.Request) { get().outputRead(w, r) }},
	}, WriteRoutes(get)...)
}

func (s *Schedules) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Schedules) listRead(w http.ResponseWriter, _ *http.Request) {
	items, err := s.Store.List()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	names, err := s.Projects()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	res := ops.SchedulesResult{Schedules: []ops.ScheduleInfo{}, Projects: append([]string{}, names...)}
	now := s.now()
	for _, it := range items {
		res.Schedules = append(res.Schedules, s.info(it.Schedule, it.Registered, now))
	}
	wire.WriteJSON(w, res)
}

func (s *Schedules) showRead(w http.ResponseWriter, r *http.Request) {
	project, slug := r.URL.Query().Get("project"), r.URL.Query().Get("slug")
	it, err := s.Store.Get(project, slug)
	switch {
	case errors.Is(err, schedrec.ErrNotFound):
		wire.WriteJSON(w, refusedShow(ops.ScheduleReasonUnknown, "no schedule "+project+":"+slug))
		return
	case schedrec.ReasonOf(err) == schedrec.ReasonInvalidProject:
		wire.WriteJSON(w, refusedShow(ops.ScheduleReasonInvalidProject, "no project "+project))
		return
	case err != nil:
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	sc := it.Schedule
	runs, err := LastRuns(s.TicketStore, s.State, Key{Project: sc.Project, Slug: sc.Slug}, sc.LateLimitHours)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if runs == nil {
		runs = []ops.ScheduleRun{}
	}
	wire.WriteJSON(w, ops.ScheduleShowResult{Schedule: s.info(sc, it.Registered, s.now()), Prompt: sc.Prompt, LastRuns: runs})
}

func refusedShow(reason, msg string) ops.ScheduleShowResult {
	return ops.ScheduleShowResult{Refused: true, Reason: reason, Message: msg, LastRuns: []ops.ScheduleRun{}}
}

func (s *Schedules) info(sc schedrec.Schedule, registered bool, now time.Time) ops.ScheduleInfo {
	on := s.State.Enabled(Key{Project: sc.Project, Slug: sc.Slug})
	info := ops.ScheduleInfo{
		Name: sc.Name, Slug: sc.Slug, Project: sc.Project, Action: string(sc.Action.Normalized()), Times: sc.Times, Harness: sc.Harness, Tier: sc.Tier,
		DefaultHarness: s.DefaultHarness(sc.Project), LateLimitHours: sc.LateLimitHours,
		Switch: on, ProjectFound: registered, UpdatedAt: sc.UpdatedAt.Format(time.RFC3339),
	}
	info.Days = schedrec.FormatDays(sc.Days)
	if info.Times == nil {
		info.Times = []string{}
	}
	if on && registered {
		if next := schedrec.Next(sc, now.In(time.Local)); !next.IsZero() {
			info.NextRun = next.Format(time.RFC3339)
		}
	}
	if isDaily(sc) {
		info.LastGreen = s.lastGreen(sc)
	}
	return info
}

// lastGreen reads the Schedule's own record; an unreadable one reads as no green run.
func (s *Schedules) lastGreen(sc schedrec.Schedule) *ops.ScheduleLastGreen {
	lg := &ops.ScheduleLastGreen{}
	rec, err := dailyrun.ReadRecord(s.State.Dir(), sc.Project, sc.Slug)
	if err != nil || rec.LastGreenCommit == "" {
		return lg
	}
	lg.Commit = rec.LastGreenCommit
	if len(lg.Commit) > 7 {
		lg.Commit = lg.Commit[:7]
	}
	if !rec.LastGreenAt.IsZero() {
		lg.At = rec.LastGreenAt.Format(time.RFC3339)
	}
	lg.OutputLink = outputLink(rec.OutputLink)
	return lg
}
