package designs

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/runs"
)

// A session that ended while the server was down is recorded before the first
// rescan, when an old Design cannot be told from a new one.
func TestDesignStats_SkipsAMapNoRescanHasSeen(t *testing.T) {
	t.Parallel()
	var logs bytes.Buffer
	guards := &runs.Guards{}
	log := slog.New(slog.NewTextHandler(&logs, nil))
	store := t.TempDir()
	registry := projects.NewRegistry(func() projects.Env { return projects.Env{TicketStore: store} }, log, nil, nil, nil, nil, nil)
	s := newStatsStamper(Deps{StampStats: true, Log: log, Projects: registry, Guards: guards})

	s.Stamp("proj", "map")

	if !guards.WaitSettled(time.Second) {
		t.Fatal("the stamp did not end")
	}
	if !strings.Contains(logs.String(), "design stats skipped") {
		t.Errorf("log = %q, want the map skipped", logs.String())
	}
}
