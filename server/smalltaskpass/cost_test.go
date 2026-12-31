package smalltaskpass_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire/statspage"
	"github.com/elentok/gx/spendstore"
)

// The windows come from the pass, so this is where a record can fall in two runs
// of one conversation, or between them.
func TestPass_AListDeclaredOverAnOpenRunCountsEachCostRecordOnce(t *testing.T) {
	t.Parallel()
	c := newChat(t, func(cfg *server.Config) { cfg.WebAddr = "127.0.0.1:0" })
	c.write(t, person(time.Now().Add(-time.Minute)))
	c.start(t)
	worked := time.Now()
	c.write(t, reply(worked))
	c.write(t, person(time.Now()))
	c.start(t)
	// Declared in the same turn, so the run it replaces has no time of its own.
	c.start(t)
	answered := time.Now()
	c.write(t, reply(answered))
	c.finish(t)
	ended := time.Now().Add(time.Second)
	c.write(t, turnEnd(ended))
	c.pass()

	// Dollars are powers of two, so a sum names the records in it.
	c.spend(t, worked.Add(-time.Second), 1)
	c.spend(t, worked, 2) // the first run's end
	c.spend(t, answered, 4)
	c.spend(t, ended, 8) // the last run's end

	got := c.smallTaskCost(t)
	steps := got.CostByStep
	sum := steps.Grilling + steps.Worktree + steps.Plan + steps.Build + steps.Check + steps.Deliver + steps.NoStep
	if got.TotalCost != 15 || sum != 15 {
		t.Errorf("total = %v, sum of steps = %v, want 15 for both (runs %+v)", got.TotalCost, sum, c.runs(t))
	}
}

func TestPass_AListDeclaredAfterAFinishInTheSameTurnCountsEachCostRecordOnce(t *testing.T) {
	t.Parallel()
	c := newChat(t, func(cfg *server.Config) { cfg.WebAddr = "127.0.0.1:0" })
	c.write(t, person(time.Now().Add(-time.Minute)))
	c.start(t)
	worked := time.Now()
	c.write(t, reply(worked))
	c.finish(t)
	c.start(t)
	answered := time.Now()
	c.write(t, reply(answered))
	c.finish(t)
	ended := time.Now().Add(time.Second)
	c.write(t, turnEnd(ended))
	c.pass()

	c.spend(t, worked, 1)
	c.spend(t, answered, 2)
	c.spend(t, ended, 4)

	runs := c.runs(t)
	if got := c.smallTaskCost(t); got.TotalCost != 7 {
		t.Errorf("total = %v, want 7 (runs %+v)", got.TotalCost, runs)
	}
	if !runs[0].End.Before(runs[1].Start) {
		t.Errorf("first run ends %s, second starts %s, want the windows apart", stamp(runs[0].End), stamp(runs[1].Start))
	}
}

// spend stores one cost record of the chat's conversation.
func (c *chat) spend(t *testing.T, at time.Time, dollars float64) {
	t.Helper()
	store, err := spendstore.Open(filepath.Join(c.h.StateDir, spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Upsert(spendstore.Record{ID: fmt.Sprint(at.UnixNano()), Harness: spendstore.HarnessClaude,
		At: at, Day: at.Format(time.DateOnly), Root: c.conv, Dollars: dollars}); err != nil {
		t.Fatal(err)
	}
}

func (c *chat) smallTaskCost(t *testing.T) statspage.StatsSmallTaskCost {
	t.Helper()
	hs, err := c.h.Client.Handshake(c.ctx)
	if err != nil {
		t.Fatal(err)
	}
	code, body := servertest.WebDo(t, c.h, http.MethodGet, hs.WebURL+"/v1/stats")
	if code != http.StatusOK {
		t.Fatalf("GET /v1/stats = %d: %s", code, body)
	}
	var s statspage.Stats
	if err := json.Unmarshal([]byte(body), &s); err != nil {
		t.Fatalf("body %q: %v", body, err)
	}
	return s.Throughput.SmallTasks.Range.StatsSmallTaskCost
}
