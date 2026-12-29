package cleanup_test

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
)

func TestCleanupScan_AGitChangeShowsOnlyAfterStartAScanAndAChatChangeAtOnce(t *testing.T) {
	repo := listRepo(t)
	wt := mergedWorktree(t, repo, "done")
	if err := testutil.AgeRepo(repo); err != nil {
		t.Fatal(err)
	}
	store := t.TempDir()
	if err := servertest.WriteEpic(store, "proj", ""); err != nil {
		t.Fatal(err)
	}
	servertest.SetProjectRepo(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store, servertest.WithTestHolder(), func(c *server.Config) { c.WebAddr = "127.0.0.1:0" })
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	hs, err := h.Client.Handshake(ctx)
	if err != nil || hs.WebURL == "" {
		t.Fatalf("handshake web_url = %q (err %v)", hs.WebURL, err)
	}
	cookie := servertest.Login(t, h.StateDir, hs.WebURL)
	want := map[string]string{"proj:worktree:done": "safe: Merged into main"}
	if got := cleanupRows(t, h); !maps.Equal(got, want) {
		t.Fatalf("rows = %v, want %v", got, want)
	}

	oldBranch(t, repo, "later")
	if err := testutil.AgeRepo(repo); err != nil {
		t.Fatal(err)
	}
	startChat(t, h, wt)
	list, err := h.Client.Reads.CleanupAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := rowReasons(list.Rows); len(got) != 0 {
		t.Errorf("rows = %v, want the chat's worktree hidden and no new scan", got)
	}

	evs, err := h.Client.Events(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	base := servertest.WebBase(hs.WebURL)
	code, body := servertest.WebPostJSON(t, base+"/v1/cleanup/scan", "{}", cookie, "", map[string]string{"Origin": base, "Content-Type": "application/json"})
	var started ops.CleanupScanStarted
	if err := json.Unmarshal([]byte(body), &started); code != http.StatusOK || err != nil || !slices.Equal(started.Projects, []string{"proj"}) {
		t.Fatalf("start a scan = %d %s, want proj", code, body)
	}
	// Events replay from 0: the first is the warm-up's scan.
	for scans := 0; scans < 2; {
		select {
		case ev := <-evs:
			if ev.Type == ops.EventCleanupListChanged && ev.Address == "proj" {
				scans++
			}
		case <-ctx.Done():
			t.Fatal("no cleanup-list-changed event")
		}
	}
	want = map[string]string{"proj:branch:later": "unclear: 1 commit only on this Mac"}
	if list, err = h.Client.Reads.CleanupAll(ctx); err != nil {
		t.Fatal(err)
	}
	if got := rowReasons(list.Rows); !maps.Equal(got, want) {
		t.Errorf("rows after the scan = %v, want %v", got, want)
	}
}
