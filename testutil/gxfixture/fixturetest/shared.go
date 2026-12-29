package fixturetest

import (
	"fmt"
	"maps"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/statspage"
)

// View is a shared fixture seen read-only. It has named read methods only and
// no exported or embedded field, so a test cannot change tickets, sessions or
// the queue through it. A test that needs more takes its own server with Start.
type View struct {
	r *Running
}

// Shared returns the one fixture for scenario and shape, starting it on the
// first call. shape names an env and flags variant (env and flags are used by
// the first call only), so one scenario can have several shapes.
//
// Safe for concurrent use: callers of one key wait for the first start. A
// failed start is remembered and returned to every caller.
//
// Started lazily, the start counts against the first caller's time limit. For
// a slow seed, call Shared from Run's setup, guarded by RunMatches, so the
// start is outside every test's limit. Run stops every shared fixture after
// the tests; never stop one from t.Cleanup, since its tests end at different times.
func Shared(scenario, shape string, env []string, flags ...string) (*View, error) {
	return shared.get(scenario+"/"+shape, func() (*Running, error) {
		return LaunchProc(func(func()) {}, scenario, env, flags...)
	})
}

// PrestartShared starts the scenario's shared view (shape "") when the -run
// filter lets any of tests run. Call it from Run's setup; the tests then take
// the view with SharedView.
func PrestartShared(scenario string, tests ...string) error {
	if !RunMatches(tests...) {
		return nil
	}
	_, err := Shared(scenario, "", nil)
	return err
}

// SharedView is the view PrestartShared started. It fails the test when none
// was started, so a missing prestart reads as a message, not a nil dereference.
func SharedView(t *testing.T, scenario string) *View {
	t.Helper()
	v := shared.started(scenario + "/")
	if v == nil {
		t.Fatalf("the shared %s fixture did not start: PrestartShared did not run for this test", scenario)
	}
	return v
}

func (g *sharedRegistry) started(key string) *View {
	g.mu.Lock()
	e := g.entries[key]
	g.mu.Unlock()
	if e == nil {
		return nil
	}
	e.once.Do(func() {}) // a start still running finishes first; none cannot start now
	return e.v
}

type sharedEntry struct {
	once sync.Once
	r    *Running
	v    *View
	err  error
}

type sharedRegistry struct {
	mu      sync.Mutex
	entries map[string]*sharedEntry
}

var shared sharedRegistry

func (g *sharedRegistry) get(key string, start func() (*Running, error)) (*View, error) {
	g.mu.Lock()
	if g.entries == nil {
		g.entries = map[string]*sharedEntry{}
	}
	e := g.entries[key]
	if e == nil {
		e = &sharedEntry{}
		g.entries[key] = e
	}
	g.mu.Unlock()
	e.once.Do(func() {
		r, err := start()
		if err != nil {
			e.err = fmt.Errorf("shared fixture %s: %w", key, err)
			return
		}
		e.r, e.v = r, &View{r: r}
	})
	return e.v, e.err
}

// stopAll stops each fixture it started, once, and forgets them.
func (g *sharedRegistry) stopAll(stop func(*Running)) {
	g.mu.Lock()
	entries := g.entries
	g.entries = nil
	g.mu.Unlock()
	for _, e := range entries {
		e.once.Do(func() {}) // a start that never ran must not run later
		if e.r != nil {
			stop(e.r)
		}
	}
}

// Root and Repo are the fixture's temp directory and demo repository, only for
// reading files and running read-only git. A test that writes, or needs a
// server it changes, takes its own fixture with Start.
func (v *View) Root() string { return v.r.Root() }

// Repo is under the same read-only limit as Root.
func (v *View) Repo() string { return v.r.Repo() }

func (v *View) TicketStatus(t *testing.T, address string) string {
	t.Helper()
	return v.r.TicketStatus(t, address)
}

func (v *View) WaitStatus(t *testing.T, addr, want string) {
	t.Helper()
	v.r.WaitStatus(t, addr, want)
}

func (v *View) Detail(t *testing.T, address string) wire.TicketDetail {
	t.Helper()
	return v.r.Detail(t, address)
}

func (v *View) History(t *testing.T, address string) wire.History {
	t.Helper()
	return v.r.History(t, address)
}

func (v *View) Explain(t *testing.T, address string) wire.Explanation {
	t.Helper()
	return v.r.Explain(t, address)
}

func (v *View) Snapshot(t *testing.T) wire.Snapshot {
	t.Helper()
	return v.r.Snapshot(t)
}

func (v *View) WaitPermission(t *testing.T, address string) wire.TicketDetail {
	t.Helper()
	return v.r.WaitPermission(t, address)
}

func (v *View) WaitPermissionBlock(t *testing.T, address string) wire.TicketDetail {
	t.Helper()
	return v.r.WaitPermissionBlock(t, address)
}

// SeededAt is the clock reading the fixture's seeded times are relative to.
func (v *View) SeededAt() time.Time { return v.r.SeededAt }

// Pages are the page URLs the fixture printed.
func (v *View) Pages() map[string]string { return maps.Clone(v.r.Pages) }

func (v *View) Sessions(t *testing.T) []wire.SessionInfo {
	t.Helper()
	return v.r.Sessions(t)
}

func (v *View) Chat(t *testing.T, id string) wire.SessionChatResponse {
	t.Helper()
	return v.r.Chat(t, id)
}

// ImageFiles are the paths of the images one session saved.
func (v *View) ImageFiles(t *testing.T, sessionID string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(v.r.Root(), "data", "gx", "sessions", sessionID, chat.ImagesDir, "*"))
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// Stats reads the served stats page data.
func (v *View) Stats(t *testing.T, days int, project string) statspage.Stats {
	t.Helper()
	return v.r.Stats(t, days, project)
}

// WaitMigrated waits for the start-up migration to end.
func (v *View) WaitMigrated(t *testing.T) {
	t.Helper()
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if !v.r.Migrating(t) {
			return
		}
	}
	t.Fatal("timed out waiting for the migration to end")
}
