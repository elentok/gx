package spendhistory_test

import (
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/migrations"
	"github.com/elentok/gx/server/sessioncost"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tokenledger"
)

const (
	stepName   = "spend-history-fill"
	doneFile   = "spend-history-done"
	importFile = "spend-import-done"
)

// importTime makes 2026-12-01 the cut-off day.
const importTime = "2026-12-31T12:00:00Z"

type fixture struct {
	t            *testing.T
	dirs         config.Dirs
	store, state string
	alpha, beta  string
}

// newFixture is two projects of the default ticket store, both with every step
// applied but the fill, and the transcript import done.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{t: t, dirs: config.DirsFrom([]string{"HOME=" + t.TempDir()}), state: t.TempDir()}
	cfg, err := f.dirs.Load()
	if err != nil {
		t.Fatal(err)
	}
	f.store = cfg.TicketStore.Path
	f.alpha, f.beta = filepath.Join(f.store, "alpha"), filepath.Join(f.store, "beta")
	for _, dir := range []string{f.alpha, f.beta} {
		testutil.WriteFile(t, dir, "project.json", `{}`)
		if err := migrations.WriteAppliedExcept(dir, stepName); err != nil {
			t.Fatal(err)
		}
	}
	testutil.WriteFile(t, f.state, importFile, importTime+"\n")
	return f
}

// ticket writes a done implement ticket; lines are further frontmatter.
func (f *fixture) ticket(project, path, id, done string, lines ...string) {
	f.t.Helper()
	content := fmt.Sprintf("---\nid: %q\nstatus: done\ntype: implement\ndone_at: %sT12:00:00Z\n%s\n---\nBody.\n",
		id, done, strings.Join(lines, "\n"))
	testutil.WriteFile(f.t, project, path, content)
}

func (f *fixture) run(project string, dryRun bool) {
	f.t.Helper()
	env := migrations.Env{
		Dirs: f.dirs, Root: project, LookupRoot: project, StateDir: f.state, DryRun: dryRun,
		AppliedPath: filepath.Join(project, migrations.AppliedFile), SkipApplied: true,
	}
	if _, _, err := migrations.Default.Run(env); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) spend() *spendstore.Store {
	f.t.Helper()
	s, err := spendstore.Open(filepath.Join(f.state, spendstore.FileName))
	if err != nil {
		f.t.Fatal(err)
	}
	f.t.Cleanup(func() { s.Close() })
	return s
}

func (f *fixture) records() int64 {
	f.t.Helper()
	sums, err := f.spend().SumDays(spendstore.HarnessClaude, "0000-01-01", "9999-12-31")
	if err != nil {
		f.t.Fatal(err)
	}
	var n int64
	for _, s := range sums {
		n += s.Records
	}
	return n
}

func (f *fixture) filled() bool {
	_, err := os.Stat(filepath.Join(f.state, doneFile))
	return err == nil
}

type want struct {
	id, root, day, project, group string
	input                         int64
	dollars                       float64
	step                          string
}

func (f *fixture) check(wants ...want) {
	f.t.Helper()
	s := f.spend()
	for _, w := range wants {
		r, ok, err := s.Get(w.id)
		if err != nil {
			f.t.Fatal(err)
		}
		if !ok {
			f.t.Errorf("%s: no record", w.id)
			continue
		}
		at, err := time.Parse(time.RFC3339, w.day+"T12:00:00Z")
		if err != nil {
			f.t.Fatal(err)
		}
		if !r.At.Equal(at) || r.Day != at.Local().Format(tokenledger.DayLayout) {
			f.t.Errorf("%s: at %v day %q, want %v", w.id, r.At, r.Day, at)
		}
		if r.Root != w.root || r.Project != w.project || r.Group != w.group {
			f.t.Errorf("%s: root %q project %q group %q, want %q %q %q", w.id, r.Root, r.Project, r.Group, w.root, w.project, w.group)
		}
		if r.Harness != spendstore.HarnessClaude || r.Model != "" || r.Step != w.step || r.Subagent != spendstore.SubagentUnknown {
			f.t.Errorf("%s: harness %q model %q step %q subagent %q", w.id, r.Harness, r.Model, r.Step, r.Subagent)
		}
		if r.Input != w.input || r.Output != 0 || r.CacheRead != 0 || r.CacheWrite != 0 || math.Abs(r.Dollars-w.dollars) > 1e-9 {
			f.t.Errorf("%s: input %d dollars %v, want %d %v", w.id, r.Input, r.Dollars, w.input, w.dollars)
		}
		state, _, err := s.Coverage(spendstore.HarnessClaude, r.Day)
		if err != nil {
			f.t.Fatal(err)
		}
		if state != spendstore.CoveragePartial {
			f.t.Errorf("%s: day %s is %q, want partial", w.id, r.Day, state)
		}
	}
}

// got is the part of a stored record the double counting tests compare.
type got struct {
	root, model, step string
	input             int64
	dollars           float64
}

// stored checks that the store holds exactly the records of wants.
func (f *fixture) stored(wants map[string]got) {
	f.t.Helper()
	s := f.spend()
	for id, w := range wants {
		r, ok, err := s.Get(id)
		if err != nil {
			f.t.Fatal(err)
		}
		if !ok {
			f.t.Errorf("%s: no record", id)
			continue
		}
		g := got{r.Root, r.Model, r.Step, r.Input, r.Dollars}
		if math.Abs(g.dollars-w.dollars) < 1e-9 {
			g.dollars = w.dollars
		}
		if g != w || r.Subagent != spendstore.SubagentUnknown {
			f.t.Errorf("%s: %+v subagent %q, want %+v", id, g, r.Subagent, w)
		}
	}
	if n := f.records(); n != int64(len(wants)) {
		f.t.Errorf("%d records, want %d", n, len(wants))
	}
}

// seed stores records as the collector had them before the fill.
func (f *fixture) seed(records ...spendstore.Record) {
	f.t.Helper()
	s := f.spend()
	for _, r := range records {
		if err := s.Upsert(r); err != nil {
			f.t.Fatal(err)
		}
	}
}

const implStep = "implementation"

func TestFill_StoredSessions(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	old := spendstore.Record{ID: "req/msg", Harness: spendstore.HarnessCodex, Day: "2026-11-09", Root: "s1", Dollars: 1}
	f.seed(old)
	f.ticket(f.alpha, "queued/issues/01-a.md", "01", "2026-11-10", "actual_cost: 6", "total_tokens: 900", "session_ids: [s1, s2, s3]")

	f.run(f.alpha, false)

	f.stored(map[string]got{
		"history/s2": {root: "s2", step: implStep, input: 300, dollars: 2},
		"history/s3": {root: "s3", step: implStep, input: 300, dollars: 2},
	})
}

func TestFill_NativeSessionID(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	data, err := f.dirs.DataDir()
	if err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, data, "sessions/g1/meta.json", `{"id": "g1", "conversation_id": "n1"}`)
	f.ticket(f.alpha, "queued/issues/01-a.md", "01", "2026-11-10", "actual_cost: 4", "session_ids: [g1, n1]")

	f.run(f.alpha, false)

	f.stored(map[string]got{"history/n1": {root: "n1", step: implStep, dollars: 4}})
}

func TestFill_SharedSession(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.ticket(f.alpha, "queued/issues/01-later.md", "01", "2026-11-12", "actual_cost: 8", "session_ids: [s1]")
	f.ticket(f.alpha, "queued/issues/02-first.md", "02", "2026-11-10", "actual_cost: 4", "session_ids: [s1]", "model_costs: {opus: 4}")

	f.run(f.alpha, false)

	f.stored(map[string]got{"history/s1/opus": {root: "s1", model: "opus", step: implStep, dollars: 4}})
}

func TestFill_UnrootedRecords(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	unrooted := func(id, day string, dollars float64) spendstore.Record {
		return spendstore.Record{
			ID: id, Harness: spendstore.HarnessClaude, Day: day, Group: tokenledger.GroupQueueImplement,
			Input: 100, Output: 100, CacheRead: 100, CacheWrite: 200, Dollars: dollars,
		}
	}
	f.seed(unrooted("old/1", "2026-11-10", 2), unrooted("old/2", "2026-11-11", 100))
	cost := []string{"actual_cost: 4", "total_tokens: 1000"}
	f.ticket(f.alpha, "queued/issues/01-a.md", "01", "2026-11-10", append(cost, "session_ids: [a]")...)
	f.ticket(f.alpha, "queued/issues/02-b.md", "02", "2026-11-10", cost...)
	// More dollars and tokens are stored for this day than the tickets hold.
	f.ticket(f.alpha, "queued/issues/03-c.md", "03", "2026-11-11", "actual_cost: 4", "total_tokens: 400", "session_ids: [c]")
	f.ticket(f.alpha, "queued/issues/04-d.md", "04", "2026-11-12", append(cost, "session_ids: [d]")...)
	f.ticket(f.alpha, ".archive/one-offs/issues/01-e.md", "01", "2026-11-10", append(cost, "session_ids: [e]")...)

	want := map[string]got{
		"old/1":                   {input: 100, dollars: 2},
		"old/2":                   {input: 100, dollars: 100},
		"history/a":               {root: "a", step: implStep, input: 750, dollars: 3},
		"history/alpha:queued/02": {step: implStep, input: 750, dollars: 3},
		"history/d":               {root: "d", step: implStep, input: 1000, dollars: 4},
		"history/e":               {root: "e", input: 1000, dollars: 4},
	}
	f.run(f.alpha, false)
	f.stored(want)

	if err := os.Remove(filepath.Join(f.state, doneFile)); err != nil {
		t.Fatal(err)
	}
	if err := migrations.WriteAppliedExcept(f.beta, stepName); err != nil {
		t.Fatal(err)
	}
	f.run(f.beta, false)
	f.stored(want)
}

func TestFill_ModelCosts(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	models := "model_costs: {opus: 4, haiku: 2}"
	f.ticket(f.alpha, "queued/issues/01-a.md", "01", "2026-11-10", "actual_cost: 6", "total_tokens: 900", "session_ids: [s1, s2]", models)
	f.ticket(f.alpha, "queued/issues/02-b.md", "02", "2026-11-10", "actual_cost: 6", "total_tokens: 900", models)

	f.run(f.alpha, false)

	f.stored(map[string]got{
		"history/s1/opus":               {root: "s1", model: "opus", step: implStep, input: 300, dollars: 2},
		"history/s1/haiku":              {root: "s1", model: "haiku", step: implStep, input: 150, dollars: 1},
		"history/s2/opus":               {root: "s2", model: "opus", step: implStep, input: 300, dollars: 2},
		"history/s2/haiku":              {root: "s2", model: "haiku", step: implStep, input: 150, dollars: 1},
		"history/alpha:queued/02/opus":  {model: "opus", step: implStep, input: 600, dollars: 4},
		"history/alpha:queued/02/haiku": {model: "haiku", step: implStep, input: 300, dollars: 2},
	})
}

func TestFill_RetroStep(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.ticket(f.alpha, "one-offs/issues/01-retro.md", "01", "2026-11-10", "actual_cost: 4", "session_ids: [r]", `unique: "evolve:alpha/queued"`)

	f.run(f.alpha, false)

	f.stored(map[string]got{"history/r": {root: "r", step: "retro", dollars: 4}})
}

func TestFill_DoneTickets(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	const cost = "actual_cost: 4"
	f.ticket(f.alpha, "queued/issues/01-two.md", "01", "2026-11-10", "actual_cost: 5", "total_tokens: 1001", "session_ids: [s1, s2, s1]")
	// Opus before November: cost / 9.5 and tokens / 1.9.
	f.ticket(f.alpha, "queued/issues/02-october.md", "02", "2026-10-20", "actual_cost: 9.5", "total_tokens: 1900000", "session_ids: [s3]")
	f.ticket(f.alpha, "queued/issues/03-loose.md", "03", "2026-11-30", cost)
	testutil.WriteFile(t, f.alpha, "queued/issues/04-open.md", "---\nid: \"04\"\nstatus: open\ntype: implement\nactual_cost: 4\nsession_ids: [open]\n---\nBody.\n")
	f.ticket(f.alpha, "queued/issues/05-free.md", "05", "2026-11-10", "session_ids: [free]")
	f.ticket(f.alpha, "queued/issues/06-codex.md", "06", "2026-11-10", cost, "agent: codex", "session_ids: [codex]")
	f.ticket(f.alpha, "queued/issues/07-had.md", "07", "2026-11-10", cost, "had_codex: true", "session_ids: [had]")
	f.ticket(f.alpha, "queued/issues/08-recent.md", "08", "2026-12-01", cost, "session_ids: [recent]")
	testutil.WriteFile(t, f.alpha, "queued/issues/09-undated.md", "---\nid: \"09\"\nstatus: done\ntype: implement\nactual_cost: 4\nsession_ids: [undated]\n---\nBody.\n")
	testutil.WriteFile(t, f.alpha, "queued/issues/10-broken.md", "no frontmatter\n")
	f.ticket(f.alpha, ".archive/old/issues/01-a.md", "01", "2026-11-11", cost, "agent: claude", "session_ids: [archived]")
	f.ticket(f.alpha, ".aged-out/2026-11/one-offs/issues/01-b.md", "01", "2026-11-12", cost, "session_ids: [aged]")
	testutil.WriteFile(t, f.beta, "mapped/ticket.md", "---\nstatus: open\nkind: map\n---\n")
	f.ticket(f.beta, "mapped/issues/01-c.md", "01", "2026-11-13", cost, "session_ids: [mapped]")

	f.run(f.alpha, false)

	const queue, oneOff, design = tokenledger.GroupQueueImplement, tokenledger.GroupOneOff, tokenledger.GroupDesign
	f.check(
		want{"history/s1", "s1", "2026-11-10", "alpha", queue, 501, 2.5, implStep},
		want{"history/s2", "s2", "2026-11-10", "alpha", queue, 500, 2.5, implStep},
		want{"history/s3", "s3", "2026-10-20", "alpha", queue, 1_000_000, 1, implStep},
		want{"history/alpha:queued/03", "", "2026-11-30", "alpha", queue, 0, 4, implStep},
		want{"history/archived", "archived", "2026-11-11", "alpha", queue, 0, 4, implStep},
		want{"history/aged", "aged", "2026-11-12", "alpha", oneOff, 0, 4, ""},
		want{"history/mapped", "mapped", "2026-11-13", "beta", design, 0, 4, ""},
	)
	if n := f.records(); n != 7 {
		t.Errorf("%d records, want 7", n)
	}
	if !f.filled() {
		t.Error("no done file")
	}

	f.ticket(f.beta, "queued/issues/01-late.md", "01", "2026-11-14", cost, "session_ids: [late]")
	f.run(f.beta, false)
	if n := f.records(); n != 7 {
		t.Errorf("after the second run: %d records, want 7", n)
	}

	if err := sessioncost.NewChecker(f.state, nil, nil, slog.New(slog.DiscardHandler)).CheckAt(time.Now()); err != nil {
		t.Fatal(err)
	}
	warnings, err := sessioncost.StoredWarnings(f.state)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 {
		t.Errorf("warnings = %v", warnings)
	}
}

// conversation writes a finished conversation record; fields are further JSON.
func (f *fixture) conversation(id, day string, cost float64, tokens int, fields ...string) {
	f.t.Helper()
	all := append([]string{
		fmt.Sprintf(`"id": %q, "recorded_at": "%sT12:00:00Z"`, id, day),
		fmt.Sprintf(`"totals": {"cost": %v, "total_tokens": %d}`, cost, tokens),
	}, fields...)
	f.conversationFile(id, "{"+strings.Join(all, ", ")+"}")
}

func (f *fixture) conversationFile(id, content string) {
	f.t.Helper()
	dir, err := conversations.DirIn(f.dirs)
	if err != nil {
		f.t.Fatal(err)
	}
	testutil.WriteFile(f.t, dir, id+".json", content)
}

// mapEpic writes a map epic at path in project.
func (f *fixture) mapEpic(project, path string) {
	f.t.Helper()
	testutil.WriteFile(f.t, project, path+"/ticket.md", "---\nstatus: open\nkind: map\n---\n")
}

const designFlag = `"design": true`

func TestFill_DesignSessions(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.mapEpic(f.beta, "live")
	f.mapEpic(f.beta, ".archive/archived")
	f.conversation("flagged", "2026-11-10", 4, 100, designFlag, `"ticket": "alpha:queued/01"`, `"harness": "claude"`)
	f.conversation("unlinked", "2026-11-10", 4, 100, designFlag)
	f.conversation("live", "2026-11-11", 4, 100, `"ticket": "beta:live/01"`)
	f.conversation("archived", "2026-11-12", 4, 100, `"ticket": "beta:archived/01"`)
	// Opus before November: cost / 9.5 and tokens / 1.9.
	f.conversation("october", "2026-10-20", 9.5, 1_900_000, designFlag)

	f.run(f.alpha, false)

	const design = tokenledger.GroupDesign
	f.check(
		want{"history/flagged", "flagged", "2026-11-10", "alpha", design, 100, 4, ""},
		want{"history/unlinked", "unlinked", "2026-11-10", "", design, 100, 4, ""},
		want{"history/live", "live", "2026-11-11", "beta", design, 100, 4, ""},
		want{"history/archived", "archived", "2026-11-12", "beta", design, 100, 4, ""},
		want{"history/october", "october", "2026-10-20", "", design, 1_000_000, 1, ""},
	)
	if n := f.records(); n != 5 {
		t.Errorf("%d records, want 5", n)
	}
}

func TestFill_DesignSkipped(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	testutil.WriteFile(t, f.alpha, "queued/issues/01-priced.md", "---\nid: \"01\"\nstatus: open\ntype: implement\nactual_cost: 4\n---\nBody.\n")
	f.conversation("kept", "2026-11-10", 4, 0, designFlag, `"closed": {"model": "opus"}`)
	f.conversation("priced", "2026-11-10", 4, 0, designFlag, `"ticket": "alpha:queued/01"`)
	// Still open, so the aged-out ticket itself gives no record.
	testutil.WriteFile(t, f.alpha, ".aged-out/2026-11/one-offs/issues/01-old.md", "---\nid: \"01\"\nstatus: open\ntype: implement\nactual_cost: 4\n---\nBody.\n")
	f.conversation("aged", "2026-11-10", 4, 0, designFlag, `"ticket": "alpha:one-offs/01"`)
	f.conversation("free", "2026-11-10", 0, 100, designFlag)
	f.conversationFile("running", `{"id": "running", "recorded_at": "2026-11-10T12:00:00Z", "design": true}`)
	f.conversationFile("undated", `{"id": "undated", "design": true, "totals": {"cost": 4}}`)
	f.conversation("codex", "2026-11-10", 4, 0, designFlag, `"harness": "codex"`)
	f.conversation("recent", "2026-12-01", 4, 0, designFlag)
	f.conversation("plain", "2026-11-10", 4, 0)
	f.conversation("queued", "2026-11-10", 4, 0, `"ticket": "alpha:queued/02"`)

	f.run(f.alpha, false)

	f.stored(map[string]got{"history/kept": {root: "kept", model: "opus", dollars: 4}})
}

func TestFill_DesignCounting(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	const design = tokenledger.GroupDesign
	f.seed(
		spendstore.Record{ID: "req/msg", Harness: spendstore.HarnessCodex, Day: "2026-11-09", Root: "stored", Dollars: 1},
		spendstore.Record{ID: "old/1", Harness: spendstore.HarnessClaude, Day: "2026-11-20", Group: design, Input: 25, Dollars: 1},
	)
	f.conversation("stored", "2026-11-10", 4, 100, designFlag)
	f.conversation("reduced", "2026-11-20", 4, 100, designFlag)
	f.ticket(f.alpha, "queued/issues/01-a.md", "01", "2026-11-10", "actual_cost: 4", "session_ids: [talk-first]")
	f.ticket(f.alpha, "queued/issues/02-b.md", "02", "2026-11-10", "actual_cost: 4", "session_ids: [ticket-first]")
	f.conversation("talk-first", "2026-11-08", 6, 0, designFlag)
	f.conversation("ticket-first", "2026-11-12", 6, 0, designFlag)
	f.conversationFile("broken", "not json")
	var log strings.Builder
	run := func() {
		t.Helper()
		env := migrations.Env{
			Dirs: f.dirs, Root: f.alpha, LookupRoot: f.alpha, StateDir: f.state, SkipApplied: true,
			AppliedPath: filepath.Join(f.alpha, migrations.AppliedFile),
			Log:         slog.New(slog.NewTextHandler(&log, nil)),
		}
		if _, _, err := migrations.Default.Run(env); err != nil {
			t.Fatal(err)
		}
	}

	run()

	if !strings.Contains(log.String(), "broken.json") {
		t.Errorf("the broken record is not logged: %q", log.String())
	}
	f.check(
		want{"history/reduced", "reduced", "2026-11-20", "", design, 75, 3, ""},
		want{"history/talk-first", "talk-first", "2026-11-08", "", design, 0, 6, ""},
		want{"history/ticket-first", "ticket-first", "2026-11-10", "alpha", tokenledger.GroupQueueImplement, 0, 4, implStep},
	)
	// The three above and the seeded Claude one.
	if n := f.records(); n != 4 {
		t.Errorf("%d records, want 4", n)
	}

	if err := os.Remove(filepath.Join(f.state, doneFile)); err != nil {
		t.Fatal(err)
	}
	run()
	if n := f.records(); n != 4 {
		t.Errorf("after the second run: %d records, want 4", n)
	}
}

func TestFill_UnreadableConversations(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.ticket(f.alpha, "queued/issues/01-a.md", "01", "2026-11-10", "actual_cost: 4", "session_ids: [s1]")
	dir, err := conversations.DirIn(f.dirs)
	if err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, filepath.Dir(dir), filepath.Base(dir), "not a folder")
	env := migrations.Env{
		Dirs: f.dirs, Root: f.alpha, LookupRoot: f.alpha, StateDir: f.state, SkipApplied: true,
		AppliedPath: filepath.Join(f.alpha, migrations.AppliedFile),
	}

	if _, _, err := migrations.Default.Run(env); err == nil {
		t.Error("an unreadable conversations folder did not fail the run")
	}
	if n := f.records(); n != 0 || f.filled() {
		t.Errorf("%d records, done file %v", n, f.filled())
	}

	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	f.run(f.alpha, false)
	if n := f.records(); n != 1 || !f.filled() {
		t.Errorf("after the folder is readable: %d records, done file %v", n, f.filled())
	}
}

func TestFill_Waits(t *testing.T) {
	t.Parallel()
	unapplied := func(step string) func(*fixture) {
		return func(f *fixture) {
			if err := os.Remove(filepath.Join(f.beta, migrations.AppliedFile)); err != nil {
				f.t.Fatal(err)
			}
			if err := migrations.WriteAppliedExcept(f.beta, step, stepName); err != nil {
				f.t.Fatal(err)
			}
		}
	}
	cases := map[string]func(*fixture){
		"no import done file": func(f *fixture) {
			if err := os.Remove(filepath.Join(f.state, importFile)); err != nil {
				f.t.Fatal(err)
			}
		},
		"no ticket store": func(f *fixture) {
			path, err := f.dirs.FilePath()
			if err != nil {
				f.t.Fatal(err)
			}
			testutil.WriteFile(f.t, filepath.Dir(path), filepath.Base(path), `{"ticket-store": {"path": ""}}`)
		},
		"totals not recomputed": unapplied("recompute-session-totals"),
		"costs not repriced":    unapplied("reprice-claude-costs"),
		"no model costs":        unapplied("ticket-model-costs"),
	}
	for name, hold := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.ticket(f.alpha, "queued/issues/01-a.md", "01", "2026-11-10", "actual_cost: 4", "session_ids: [s1]")
			hold(f)

			f.run(f.alpha, false)

			if n := f.records(); n != 0 || f.filled() {
				t.Errorf("%d records, done file %v", n, f.filled())
			}
		})
	}
}

func TestFill_DryRun(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.ticket(f.alpha, "queued/issues/01-a.md", "01", "2026-11-10", "actual_cost: 4", "session_ids: [s1]")

	f.run(f.alpha, true)

	if _, err := os.Stat(filepath.Join(f.state, spendstore.FileName)); !os.IsNotExist(err) {
		t.Errorf("spend.db after a dry run: %v", err)
	}
	if f.filled() {
		t.Error("a dry run left the done file")
	}
}
