package lifecycle_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
)

const (
	storeCommitReloadedDebounce = time.Second
	storeCommitWait             = 10 * time.Second
)

// A lost watch event is noticed one poll later and committed one debounce
// after that. The test server polls at servertest.PollInterval (not the 15s
// production backstop), so this sum must stay well under the wait.
func TestConfigReload_StoreCommitDebounceHasWaitMargin(t *testing.T) {
	t.Parallel()
	if sum := servertest.PollInterval + storeCommitReloadedDebounce; sum >= storeCommitWait/2 {
		t.Fatalf("poll interval + debounce = %v, want under half of the %v wait", sum, storeCommitWait)
	}
}

// A changed commit-debounce is reported and applied to the running store
// commit loop: an edit is committed after the new, short debounce.
// Large: a reload could report a new commit debounce while the commit loop keeps the old one; only a live loop committing shows it.
func TestConfigReload_StoreCommitDebounceApplies(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	if err := os.WriteFile(filepath.Join(store, "seed.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "config.json")
	h := servertest.StartWithStore(t, store, servertest.WithConfigFile(path), func(c *server.Config) {
		c.StoreCommitDebounce = time.Hour
	})
	// The loop starts after the server serves; its start-up flush commits the
	// seed, so the loop is running once that commit merges.
	servertest.WaitFor(t, 5*time.Second, "the store commit loop to flush the seed", func() bool { return storeLog(t, store) != "" })
	before := storeLog(t, store)

	servertest.WriteConfig(t, path, store, map[string]any{
		"ticket-store": map[string]any{"path": store, "commit-debounce": int(storeCommitReloadedDebounce / time.Second)},
	})
	if res := reload(t, h); res.Refused || !slices.Contains(res.Changed, "ticket-store.commit-debounce") {
		t.Fatalf("reload = %+v, want commit-debounce changed", res)
	}
	if err := os.WriteFile(filepath.Join(store, "edit.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	servertest.WaitFor(t, storeCommitWait, "a commit after the reloaded debounce", func() bool { return storeLog(t, store) != before })
}
