package mergeflows_test

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/ghfake"
	"github.com/elentok/gx/tickets/schema"
)

// Large: the epic row is served from the index, which could stay stale after a
// Trunk sync writes the store; only a server with no watch and no poll shows it.
func TestMerged_DirtyTrunkShowsOnTheEpicRowAtOnce(t *testing.T) {
	const prURL = "https://github.com/o/r/pull/5"
	f := rigs.StartPRFlow(t, rigs.PRFlowOpts{Server: []func(*server.Config){func(c *server.Config) {
		c.DisableWatch = true
		c.PollInterval = time.Hour
		c.WebAddr = "127.0.0.1:0"
	}}})
	servertest.WriteTicketWith(t, f.Store, "proj", "epic-a", "01", "root", servertest.TicketOpts{Status: "done"})
	servertest.CommitOnBranch(t, f.Origin.Local, "epic-a")
	f.GH.Update(func(s *ghfake.State) {
		s.PRs = append(s.PRs, ghfake.PR{Number: 5, URL: prURL, Head: "epic-a", Base: "main", State: "OPEN", Draft: true, HeadSHA: "sha1", Mergeable: "MERGEABLE"})
	})
	f.StampPR(t, 5, prURL)
	f.Origin.SimulateSquashMerge("epic-a")
	clash := filepath.Join(f.Origin.Local, "epic-a.txt")
	if err := os.WriteFile(clash, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}

	f.Tick(t)
	row := epicARow(t, f)
	if row.State != wire.EpicListMergeBlocked || row.MergeBlockKind != string(schema.PausePRDirtyTrunk) || !row.MergedAt.IsZero() {
		t.Errorf("after the tick: state %q, block %q, merged_at %v", row.State, row.MergeBlockKind, row.MergedAt)
	}

	if err := os.Remove(clash); err != nil {
		t.Fatal(err)
	}
	if res, err := f.H.Client.Tickets.EpicMerge(t.Context(), "proj:epic-a"); err != nil || res.Refused {
		t.Fatalf("merge = %+v, %v", res, err)
	}
	row = epicARow(t, f)
	if row.State != wire.EpicListFinished || row.MergeBlockKind != "" || row.MergedAt.IsZero() {
		t.Errorf("after the merge: state %q, block %q, merged_at %v", row.State, row.MergeBlockKind, row.MergedAt)
	}
}

func epicARow(t *testing.T, f *rigs.PRFlow) wire.EpicListRow {
	t.Helper()
	hs, err := f.H.Client.Handshake(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	code, body := servertest.WebDo(t, f.H, http.MethodGet, hs.WebURL+"/v1/epics")
	rows := rigs.GetEpicList(t, code, body).Epics
	i := slices.IndexFunc(rows, func(r wire.EpicListRow) bool { return r.Address == "proj:epic-a" })
	if i < 0 {
		t.Fatalf("no epic-a row in %s", body)
	}
	return rows[i]
}
