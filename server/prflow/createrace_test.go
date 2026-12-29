package prflow_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/server/prflow"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
)

// wonRaceHost is a CreateHost whose epic is stamped by another attempt after
// Create's own PR check and before Open's gate. The embedded nil interface
// fails the test loudly if Create comes to need more.
type wonRaceHost struct {
	prflow.CreateHost
	dir     string
	stamp   map[string]any
	q       *queue.Queue
	reasons prflow.Reasons
	t       *testing.T
}

func (h *wonRaceHost) Epic(string, string) (tickets.Epic, bool) {
	return tickets.LoadEpicAt(h.dir), true
}

func (h *wonRaceHost) DeliveryIsPR(string) bool {
	if err := epicstamp.StampEpicFields(h.dir, h.stamp); err != nil {
		h.t.Fatal(err)
	}
	return true
}

func (h *wonRaceHost) Queue() *queue.Queue        { return h.q }
func (h *wonRaceHost) EpicDir(_, _ string) string { return h.dir }
func (h *wonRaceHost) RepoDir(string) (string, bool) {
	return "", false
}
func (h *wonRaceHost) Reasons() *prflow.Reasons { return &h.reasons }

func TestCreate_SucceedsWhenTheWatcherOpenedFirst(t *testing.T) {
	cases := map[string]struct {
		stamp map[string]any
		want  prflow.Outcome
	}{
		"opened": {map[string]any{"pr_number": 7}, prflow.OutcomeOpened},
		"merged": {map[string]any{"pr_number": 7, "merged_at": "2026-12-29T10:00:00Z"}, prflow.OutcomeMerged},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "epic-a")
			testutil.WriteFile(t, dir, "ticket.md", "---\nkind: epic\n---\n")
			testutil.WriteFile(t, filepath.Join(dir, "issues"), "01-root.md",
				"---\nid: \"01\"\ntype: implement\nstatus: done\n---\n\n# root\n")
			// An epic already queued passes the front-of-queue check.
			state := t.TempDir()
			if err := os.WriteFile(filepath.Join(state, projects.QueueFileName),
				[]byte(`[{"address":"proj:epic-a","agent":""}]`), 0o600); err != nil {
				t.Fatal(err)
			}
			q, err := queue.OpenQueue(state)
			if err != nil {
				t.Fatal(err)
			}
			h := &wonRaceHost{dir: dir, stamp: c.stamp, q: q, t: t}

			res, err := prflow.Create(h, wire.QueueRequest{Address: "proj:epic-a"})

			if err != nil || res.Refused || res.State != string(c.want) {
				t.Errorf("result = %+v, %v, want state %q", res, err, c.want)
			}
		})
	}
}
