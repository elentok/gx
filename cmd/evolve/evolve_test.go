package evolve

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/server/ticketwrite"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
)

type evolveFixture struct {
	env   evolveEnv
	epic  string // path of proj:epic
	sent  []wire.OneOffRequest
	reply wire.OneOffResult
}

func newEvolveFixture(t *testing.T, mode string, withGx bool, epicFM string) *evolveFixture {
	t.Helper()
	store := t.TempDir()
	write := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(store, "proj", "project.json"), "{}")
	if withGx {
		write(filepath.Join(store, "gx", "project.json"), "{}")
	}
	epic := filepath.Join(store, "proj", "epic")
	write(filepath.Join(epic, "ticket.md"), "---\nstatus: open\n"+epicFM+"---\n\n# epic\n")
	write(filepath.Join(epic, "issues", "01-a.md"), "---\nid: \"01\"\nstatus: done\ntype: implement\n---\nBody.\n")

	f := &evolveFixture{epic: epic, reply: wire.OneOffResult{Address: "proj:evolve-epic-x/01"}}
	f.env = evolveEnv{
		storePath: store,
		cfg:       config.Config{Evolve: mode},
		tempDir:   t.TempDir(),
		now:       func() time.Time { return time.Date(2026, 3, 4, 5, 6, 0, 0, time.UTC) },
		submit: func(_ context.Context, req wire.OneOffRequest) (wire.OneOffResult, error) {
			f.sent = append(f.sent, req)
			return f.reply, nil
		},
	}
	return f
}

func (f *evolveFixture) loadEpic(t *testing.T) tickets.Epic {
	t.Helper()
	epics, err := tickets.Load(filepath.Dir(f.epic))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range epics {
		if e.Name == "epic" {
			return e
		}
	}
	t.Fatal("epic not found")
	return tickets.Epic{}
}

func TestEvolveRun_SubmitsOnceWithDedupeKey(t *testing.T) {
	t.Parallel()
	f := newEvolveFixture(t, config.EvolveContributor, false, "")
	var out, errOut bytes.Buffer
	if err := runEvolveRun(context.Background(), f.env, &out, &errOut, "proj:epic", false); err != nil {
		t.Fatal(err)
	}
	if len(f.sent) != 1 {
		t.Fatalf("submits = %d, want 1", len(f.sent))
	}
	want := ticketwrite.RetroSubmit("proj", "epic", f.env.now())
	if !reflect.DeepEqual(f.sent[0], want) {
		t.Errorf("request = %+v, want %+v", f.sent[0], want)
	}
	if f.sent[0].Unique != "evolve:proj/epic" {
		t.Errorf("unique = %q", f.sent[0].Unique)
	}
}

func TestEvolveRun_EvolvedEpicNeedsForce(t *testing.T) {
	t.Parallel()
	f := newEvolveFixture(t, config.EvolveContributor, false, "evolved_at: 2026-01-02T03:04:05Z\n")
	var out, errOut bytes.Buffer
	err := runEvolveRun(context.Background(), f.env, &out, &errOut, "proj:epic", false)
	if err == nil || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("err = %v, want one naming --force", err)
	}
	if len(f.sent) != 0 {
		t.Fatalf("submitted %d without --force", len(f.sent))
	}
	if err := runEvolveRun(context.Background(), f.env, &out, &errOut, "proj:epic", true); err != nil {
		t.Fatal(err)
	}
	if len(f.sent) != 1 {
		t.Fatalf("submits with --force = %d, want 1", len(f.sent))
	}
}

func TestEvolveRun_NamesTheArchivedRetroTicket(t *testing.T) {
	t.Parallel()
	f := newEvolveFixture(t, config.EvolveContributor, false, "evolved_at: 2026-01-02T03:04:05Z\nevolve_ticket: proj:one-offs/09\n")
	archived := filepath.Join(f.env.storePath, "proj", tickets.ArchivedOneOffsEpic)
	if err := os.MkdirAll(filepath.Join(archived, "issues"), 0o755); err != nil {
		t.Fatal(err)
	}
	moved := "---\nid: \"01\"\nstatus: done\ntype: evolve\n---\n\n## Resolution\n\n- original: proj:one-offs/09\n"
	if err := os.WriteFile(filepath.Join(archived, "issues", "01-one-off.md"), []byte(moved), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	err := runEvolveRun(context.Background(), f.env, &out, &errOut, "proj:epic", false)
	if err == nil || !strings.Contains(err.Error(), "retro proj:one-offs-archived/01") {
		t.Fatalf("err = %v, want one naming the archived retro ticket", err)
	}
}

func TestEvolveRun_NamesAnAgedOutRetroTicket(t *testing.T) {
	t.Parallel()
	f := newEvolveFixture(t, config.EvolveContributor, false, "evolved_at: 2026-01-02T03:04:05Z\nevolve_ticket: proj:one-offs/09\n")
	path := tickets.AgedOutPath(filepath.Join(f.env.storePath, "proj"), f.env.now(), tickets.OneOffsEpic, "01-one-off.md")
	testutil.WriteFile(t, filepath.Dir(path), filepath.Base(path),
		"---\nid: \"01\"\nstatus: done\ntype: evolve\noriginal_address: proj:one-offs/09\n---\n\n# 01\n")
	var out, errOut bytes.Buffer
	err := runEvolveRun(context.Background(), f.env, &out, &errOut, "proj:epic", false)
	if err == nil || !strings.Contains(err.Error(), "retro proj:one-offs/01") {
		t.Fatalf("err = %v, want one naming the aged-out retro ticket", err)
	}
}

func TestEvolveSkip_StampsBothFieldsAndNoTicket(t *testing.T) {
	t.Parallel()
	f := newEvolveFixture(t, config.EvolveContributor, false, "")
	var out bytes.Buffer
	if err := runEvolveSkip(f.env, &out, "proj:epic", false); err != nil {
		t.Fatal(err)
	}
	e := f.loadEpic(t)
	if !e.EvolveSkipped || !e.EvolvedAt.Equal(f.env.now()) || e.EvolveTicket != "" {
		t.Errorf("epic = evolved_at %v skipped %v ticket %q", e.EvolvedAt, e.EvolveSkipped, e.EvolveTicket)
	}
	if len(f.sent) != 0 {
		t.Errorf("skip submitted %d", len(f.sent))
	}
}

func TestEvolve_OpenMapNeedsForce(t *testing.T) {
	t.Parallel()
	for _, verb := range []string{"run", "skip"} {
		do := func(f *evolveFixture, force bool) error {
			var out, errOut bytes.Buffer
			if verb == "run" {
				return runEvolveRun(context.Background(), f.env, &out, &errOut, "proj:epic", force)
			}
			return runEvolveSkip(f.env, &out, "proj:epic", force)
		}
		f := newEvolveFixture(t, config.EvolveContributor, false, "kind: map\n")
		if err := do(f, false); err == nil || !strings.Contains(err.Error(), "not done") {
			t.Errorf("%s on an open map: err = %v, want a not-done refusal", verb, err)
		}
		if len(f.sent) != 0 || !f.loadEpic(t).EvolvedAt.IsZero() {
			t.Errorf("%s on an open map still acted", verb)
		}
		if err := do(f, true); err != nil {
			t.Errorf("%s --force on an open map: %v", verb, err)
		}
	}
}

func TestEvolve_MaintainerWithoutGxProjectRefuses(t *testing.T) {
	t.Parallel()
	f := newEvolveFixture(t, config.EvolveMaintainer, false, "")
	var out, errOut bytes.Buffer
	check := func(verb string, err error) {
		t.Helper()
		var ae *tickets.AddressError
		if !errors.As(err, &ae) || ae.Code != CodeEvolveNoGxProject {
			t.Errorf("%s: err = %v, want code %s", verb, err, CodeEvolveNoGxProject)
		}
	}
	check("run", runEvolveRun(context.Background(), f.env, &out, &errOut, "proj:epic", false))
	check("skip", runEvolveSkip(f.env, &out, "proj:epic", false))
	if len(f.sent) != 0 || f.loadEpic(t).EvolveSkipped {
		t.Error("a refused verb still acted")
	}

	withGx := newEvolveFixture(t, config.EvolveMaintainer, true, "")
	if err := runEvolveRun(context.Background(), withGx.env, &out, &errOut, "proj:epic", false); err != nil {
		t.Errorf("with a gx project: %v", err)
	}
}

func TestEvolve_OutboxProjectOnlyInContributorMode(t *testing.T) {
	t.Parallel()
	var out, errOut bytes.Buffer
	gxProject := func(f *evolveFixture) string { return filepath.Join(f.env.storePath, "gx", "project.json") }

	contrib := newEvolveFixture(t, config.EvolveContributor, false, "")
	if err := runEvolveRun(context.Background(), contrib.env, &out, &errOut, "proj:epic", false); err != nil {
		t.Fatal(err)
	}
	pf, err := config.ReadProjectFile(filepath.Join(contrib.env.storePath, "gx"))
	if err != nil {
		t.Fatalf("outbox project not created: %v", err)
	}
	if pf.VCS == nil || *pf.VCS != config.VCSNone {
		t.Errorf("outbox vcs = %v, want none", pf.VCS)
	}

	for _, mode := range []string{config.EvolveMaintainer, config.EvolveOff} {
		f := newEvolveFixture(t, mode, false, "")
		_ = runEvolveSkip(f.env, &out, "proj:epic", false)
		if _, err := os.Stat(gxProject(f)); err == nil {
			t.Errorf("%s mode created a gx project", mode)
		}
	}

	existing := newEvolveFixture(t, config.EvolveContributor, true, "")
	if err := runEvolveSkip(existing.env, &out, "proj:epic", false); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(gxProject(existing))
	if err != nil || string(data) != "{}" {
		t.Errorf("existing gx project changed: %q, %v", data, err)
	}
}

// addEpic writes project/name with the given ticket.md frontmatter and ticket file.
func addEpic(t *testing.T, store, project, name, epicFM, ticketFile string) {
	t.Helper()
	epic := filepath.Join(store, project, name)
	if err := os.MkdirAll(filepath.Join(epic, "issues"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store, project, "project.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(epic, "ticket.md"), []byte("---\nstatus: done\n"+epicFM+"---\n\n# e\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tk := "---\nid: \"01\"\nstatus: done\ntype: implement\n---\nBody.\n"
	if err := os.WriteFile(filepath.Join(epic, "issues", ticketFile), []byte(tk), 0o644); err != nil {
		t.Fatal(err)
	}
}

func sentEpics(f *evolveFixture) []string {
	var got []string
	for _, r := range f.sent {
		got = append(got, r.Unique)
	}
	return got
}

// newEvolveAllFixture's clock is 2026-03-04; the store has one epic per case.
func newEvolveAllFixture(t *testing.T) *evolveFixture {
	t.Helper()
	f := newEvolveFixture(t, config.EvolveContributor, false, "")
	f.env.cwdProject = "proj"
	s := f.env.storePath
	// the fixture's own "epic" has no completed_at: never a candidate.
	addEpic(t, s, "proj", "recent", "completed_at: 2026-03-01T00:00:00Z\n", "01-a.md")
	addEpic(t, s, "proj", "old", "completed_at: 2026-01-01T00:00:00Z\n", "01-a.md")
	addEpic(t, s, "proj", "mapped", "kind: map\ncompleted_at: 2026-03-01T00:00:00Z\n", "01-a.md")
	addEpic(t, s, "proj", "openmap", "", "01-a.md")
	if err := os.WriteFile(filepath.Join(s, "proj", "openmap", "ticket.md"), []byte("---\nstatus: open\nkind: map\ncompleted_at: 2026-03-01T00:00:00Z\n---\n\n# e\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	addEpic(t, s, "proj", "oneoff", "completed_at: 2026-03-01T00:00:00Z\n", "01-one-off.md")
	addEpic(t, s, "proj", "evolved", "completed_at: 2026-03-01T00:00:00Z\nevolved_at: 2026-03-02T00:00:00Z\n", "01-a.md")
	addEpic(t, s, "other", "theirs", "completed_at: 2026-03-02T00:00:00Z\n", "01-a.md")
	return f
}

func TestEvolveAll_WindowAndExclusions(t *testing.T) {
	t.Parallel()
	f := newEvolveAllFixture(t)
	f.env.confirm = func(string) (bool, error) { return true, nil }
	var out, errOut bytes.Buffer
	if err := runEvolveAll(context.Background(), f.env, &out, &errOut, evolveAllWindow, false, false); err != nil {
		t.Fatal(err)
	}
	got := sentEpics(f)
	sort.Strings(got)
	if want := []string{"evolve:proj/mapped", "evolve:proj/recent"}; !reflect.DeepEqual(got, want) {
		t.Errorf("default window sent %v, want %v (a done map counts, an open one does not)", got, want)
	}

	f.sent = nil
	if err := runEvolveAll(context.Background(), f.env, &out, &errOut, 90*24*time.Hour, false, false); err != nil {
		t.Fatal(err)
	}
	got = sentEpics(f)
	sort.Strings(got)
	if want := []string{"evolve:proj/mapped", "evolve:proj/old", "evolve:proj/recent"}; !reflect.DeepEqual(got, want) {
		t.Errorf("wide window sent %v, want %v", got, want)
	}
}

func TestEvolveAll_AllProjectsCoversEach(t *testing.T) {
	t.Parallel()
	f := newEvolveAllFixture(t)
	f.env.confirm = func(string) (bool, error) { return true, nil }
	var out, errOut bytes.Buffer
	if err := runEvolveAll(context.Background(), f.env, &out, &errOut, evolveAllWindow, true, false); err != nil {
		t.Fatal(err)
	}
	got := sentEpics(f)
	sort.Strings(got)
	if want := []string{"evolve:other/theirs", "evolve:proj/mapped", "evolve:proj/recent"}; !reflect.DeepEqual(got, want) {
		t.Errorf("sent %v, want %v", got, want)
	}
}

func TestEvolveAll_YesSkipsPromptAndNoSubmitsNothing(t *testing.T) {
	t.Parallel()
	f := newEvolveAllFixture(t)
	asked := 0
	f.env.confirm = func(string) (bool, error) { asked++; return false, nil }
	var out, errOut bytes.Buffer
	if err := runEvolveAll(context.Background(), f.env, &out, &errOut, evolveAllWindow, false, false); err != nil {
		t.Fatal(err)
	}
	if asked != 2 || len(f.sent) != 0 {
		t.Errorf("asked %d, sent %d; want 2 prompts and nothing sent", asked, len(f.sent))
	}

	asked = 0
	if err := runEvolveAll(context.Background(), f.env, &out, &errOut, evolveAllWindow, false, true); err != nil {
		t.Fatal(err)
	}
	if asked != 0 || len(f.sent) != 2 {
		t.Errorf("--yes: asked %d, sent %d; want no prompt and 2 sent", asked, len(f.sent))
	}
}

func TestParseEvolveSince(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]time.Duration{"90d": 90 * 24 * time.Hour, "36h": 36 * time.Hour} {
		if got, err := parseEvolveSince(in); err != nil || got != want {
			t.Errorf("%q = %v, %v; want %v", in, got, err, want)
		}
	}
	if _, err := parseEvolveSince("soon"); err == nil {
		t.Error("want an error for a bad duration")
	}
}
