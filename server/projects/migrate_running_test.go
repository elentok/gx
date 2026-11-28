package projects_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/migrations"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/tickets"
)

func newMigrator(t *testing.T, store string, reg *migrations.Registry, log *slog.Logger) *projects.Migrator {
	t.Helper()
	env := projects.Env{TicketStore: store, StateDir: t.TempDir(), Migrations: reg}
	return projects.NewMigrator(func() projects.Env { return env }, log, nil)
}

func TestMigrate_RetryAnswersTheListingError(t *testing.T) {
	t.Parallel()
	store := filepath.Join(t.TempDir(), "store")
	if err := os.WriteFile(store, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	m := newMigrator(t, store, &migrations.Registry{}, slog.New(slog.DiscardHandler))
	routes := projects.Routes(nil, func() *projects.Migrator { return m }, nil)
	mux := http.NewServeMux()
	for _, r := range routes {
		mux.HandleFunc(r.Pattern, r.Handler)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/projects/retry-migration", strings.NewReader(`{"project":"proj"}`)))

	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "read ticket store") {
		t.Errorf("answer = %d %q", rec.Code, rec.Body.String())
	}
}

// signalWriter closes seen once a log line holds want.
type signalWriter struct {
	want string
	once sync.Once
	seen chan struct{}
}

func (w *signalWriter) Write(p []byte) (int, error) {
	if strings.Contains(string(p), w.want) {
		w.once.Do(func() { close(w.seen) })
	}
	return len(p), nil
}

// The start-up run skips a project a retry holds, and stays "migrating" until
// that retry ends.
func TestMigrate_StartupSkipsAProjectARetryHolds(t *testing.T) {
	t.Parallel()
	store := migrateStore(t, "proj")
	entered := make(chan struct{})
	release := make(chan struct{})
	releaseOnce := sync.OnceFunc(func() { close(release) })
	t.Cleanup(releaseOnce)
	var once sync.Once
	reg := &migrations.Registry{}
	reg.Register(migrations.Step{Name: "hold", Run: func(migrations.Env) ([]tickets.MigrationChange, error) {
		once.Do(func() { close(entered) })
		<-release
		return nil, nil
	}})
	skipped := &signalWriter{want: "skip", seen: make(chan struct{})}
	m := newMigrator(t, store, reg, slog.New(slog.NewTextHandler(skipped, nil)))

	if res, err := m.Retry("proj"); err != nil || !res.Started {
		t.Fatalf("retry = %+v, %v", res, err)
	}
	<-entered
	go m.MigrateAll(context.Background())
	select {
	case <-skipped.seen:
	case <-time.After(10 * time.Second):
		t.Fatal("the start-up run never logged the skip")
	}
	select {
	case <-m.Done():
		t.Fatal("the start-up run ended while a retry was still migrating")
	case <-time.After(50 * time.Millisecond):
	}
	releaseOnce()
	select {
	case <-m.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("the start-up run never ended")
	}
}
