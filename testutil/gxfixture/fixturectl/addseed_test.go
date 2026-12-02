package fixturectl

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/testutil/gxfixture/output"
)

func fixtureIn(t *testing.T) (output.Output, string) {
	t.Helper()
	data := t.TempDir()
	return output.Output{Socket: "/s.sock", Env: []string{"XDG_DATA_HOME=" + data}}, filepath.Join(data, "gx", "tickets")
}

func TestAddResults_WritesNClosedResultsAndPingsEach(t *testing.T) {
	info, store := fixtureIn(t)
	var pinged []string
	err := addResults(info, 51, time.Now(), func(_, address string) error {
		pinged = append(pinged, address)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(store, "gx", "follow-ups-archived", "issues", "*.md"))
	if len(files) != 51 || len(pinged) != 51 {
		t.Fatalf("%d files and %d pings, want 51 each", len(files), len(pinged))
	}
	raw, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"status: done", "judge_state: result", "judge_result: closed-fixed", "reason: fixed"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("a result lacks %q:\n%s", want, raw)
		}
	}
}

func TestAddResults_RefusesZero(t *testing.T) {
	info, _ := fixtureIn(t)
	if err := addResults(info, 0, time.Now(), func(string, string) error { return nil }); err == nil {
		t.Fatal("want an error")
	}
}

func TestAddReadyEpic_WritesTheEpicIntoTheProject(t *testing.T) {
	info, store := fixtureIn(t)
	if err := addReadyEpic(info, "dotfiles", time.Now(), func(string, string) error { return nil }); err != nil {
		t.Fatal(err)
	}
	meta, err := os.ReadFile(filepath.Join(store, "dotfiles", "ready-follow-ups", "ticket.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(meta), "ready_follow_ups: true") || strings.Contains(string(meta), "queued_at") {
		t.Errorf("ticket.md = %q, want an open Ready epic", meta)
	}
	files, _ := filepath.Glob(filepath.Join(store, "dotfiles", "ready-follow-ups", "issues", "*.md"))
	if len(files) != 4 {
		t.Errorf("%d tickets, want 4", len(files))
	}
	raw, _ := os.ReadFile(files[0])
	if !strings.Contains(string(raw), "dotfiles:follow-ups/") {
		t.Errorf("the batch names no dotfiles follow-up:\n%s", raw)
	}
}
