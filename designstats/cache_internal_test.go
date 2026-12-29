package designstats

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCache_DropsATranscriptUnusedForAnHour(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	old, used := filepath.Join(dir, "old.jsonl"), filepath.Join(dir, "used.jsonl")
	for _, path := range []string{old, used} {
		if err := os.WriteFile(path, []byte("{}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	at := time.Now()
	c := &Cache{now: func() time.Time { return at }}
	read := func(path string) {
		t.Helper()
		if _, err := c.agent(path); err != nil {
			t.Fatal(err)
		}
	}
	read(old)
	at = at.Add(unusedFor / 2)
	read(used)
	at = at.Add(unusedFor / 2)
	read(used)

	if _, kept := c.agents[old]; kept {
		t.Error("the transcript unused for an hour is still kept")
	}
	if _, kept := c.agents[used]; !kept {
		t.Error("the transcript in use was dropped")
	}
}
