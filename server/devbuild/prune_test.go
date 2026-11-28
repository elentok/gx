package devbuild_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/devvite/vitetest"
	"github.com/elentok/gx/server/servertest"
)

// threeBuilds runs three builds and ages their logs past retention, in the
// order they ran, so the third is the latest and old too.
func threeBuilds(t *testing.T, h *servertest.Harness, retention time.Duration) []string {
	t.Helper()
	var logs []string
	for i := range 3 {
		startBuild(t, h)
		logs = append(logs, awaitEnd(t, h).LogPath)
		old := time.Now().Add(-retention - time.Duration(3-i)*time.Hour)
		if err := os.Chtimes(logs[i], old, old); err != nil {
			t.Fatal(err)
		}
	}
	return logs
}

func awaitGone(t *testing.T, paths ...string) {
	t.Helper()
	servertest.WaitFor(t, waitLimit, "the old build logs to be removed", func() bool {
		for _, path := range paths {
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				return false
			}
		}
		return true
	})
}

func TestPrune_AtServerStart(t *testing.T) {
	t.Parallel()
	const retention = 36 * time.Hour
	h := startServer(t, newFakeMake(t, "exit 0"), vitetest.WriteDevCheckout(t, true),
		func(c *server.Config) { c.LogRetention = retention })
	<-h.Server.StartupDone()
	logs := threeBuilds(t, h, retention)
	// The second is inside the retention and is not the latest.
	for i, age := range map[int]time.Duration{1: time.Hour, 2: 0} {
		at := time.Now().Add(-age)
		if err := os.Chtimes(logs[i], at, at); err != nil {
			t.Fatal(err)
		}
	}

	h.Restart(t)
	<-h.Server.StartupDone()

	awaitGone(t, logs[0])
	for _, path := range logs[1:] {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("a log inside the retention was removed: %v", err)
		}
	}
}

func TestPrune_AfterARetentionChange(t *testing.T) {
	t.Parallel()
	const retention = 36 * time.Hour
	store, config := t.TempDir(), filepath.Join(t.TempDir(), "config.json")
	servertest.WriteConfig(t, config, store, nil)
	fake := newFakeMake(t, "exit 0")
	checkout := vitetest.WriteDevCheckout(t, true)
	h := servertest.StartWithStore(t, store, servertest.WithConfigFile(config),
		servertest.WithEnv("PATH="+fake.bin+":"+os.Getenv("PATH")),
		func(c *server.Config) { c.Settings.WebDevDir = checkout })
	<-h.Server.StartupDone()
	// Inside the default retention, outside the new one.
	logs := threeBuilds(t, h, retention)

	servertest.WriteConfig(t, config, store, map[string]any{"server": map[string]any{"log-retention": retention.String()}})
	servertest.Reload(t, h)

	awaitGone(t, logs[:2]...)
	if _, err := os.Stat(logs[2]); err != nil {
		t.Errorf("the latest log was removed: %v", err)
	}
}
