package main

import (
	"bufio"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
)

func TestCleanupListScenario_VerdictOfEverySeededBranchAndWorktree(t *testing.T) {
	r := start(t, "cleanup-list")
	var list ops.CleanupList
	r.Web(t).Get(t, "/v1/cleanup", &list)
	// The report waits for its project's scan; the list does not.
	for _, p := range list.Projects {
		r.Web(t).Get(t, "/v1/cleanup?project="+p.Project, &ops.CleanupReport{})
	}
	r.Web(t).Get(t, "/v1/cleanup", &list)

	for _, p := range list.Projects {
		if p.Error != "" {
			t.Errorf("%s: %s", p.Project, p.Error)
		}
	}
	// A worktree's row is named by its branch, so its ID tells the two apart. A
	// chat's ID holds a random session id, so its name stands in. A seeded branch
	// or chat with no row here, such as recent-work or recent-chat, is not listed.
	got := map[string]string{}
	quietChat := ""
	for _, row := range list.Rows {
		id := row.ID
		if row.Kind == ops.CleanupKindChat {
			id = row.Project + ":chat:" + row.Name
		}
		if row.Name == "quiet-chat" {
			quietChat = row.Parts[0].Name
		}
		got[id] = row.Verdict + ": " + row.Reason
	}
	want := map[string]string{
		"demo:chat:quiet-chat":  "safe: Exited",
		"notes:chat:notes-chat": "safe: Exited",

		"demo:branch:local-only":       "unclear: 1 commit only on this Mac",
		"demo:branch:prototype/sketch": "your-call: Prototype, only on this Mac",
		"demo:worktree:idle-wt":        "safe: Clean",
		"demo:worktree:dirty-wt":       "unclear: Uncommitted changes in 1 file",
		"second:branch:merged-fix":     "safe: Merged into main",
		"second:branch:local-only":     "unclear: 1 commit only on this Mac",
		"second:epic:shipped-epic":     "unclear: Finished, not merged, no pull request",
	}
	for i := 1; i <= 9; i++ {
		want[fmt.Sprintf("demo:branch:merged-%02d", i)] = "safe: Merged into main"
	}
	if !maps.Equal(got, want) {
		t.Fatalf("rows = %v, want %v", got, want)
	}

	r.Web(t).Post(t, "/v1/workspaces/star", wire.WorkspaceRequest{Targets: []string{quietChat}})
	r.Web(t).Get(t, "/v1/cleanup", &list)
	for _, row := range list.Rows {
		if row.Name == "quiet-chat" && (row.Verdict != ops.CleanupVerdictYourCall || row.Reason != "Starred") {
			t.Errorf("starred chat = %s: %s", row.Verdict, row.Reason)
		}
	}
}

func TestCleanScriptHoldRunsUntilReleased(t *testing.T) {
	t.Parallel()
	release := map[string]func(dir string) error{
		"value changes": func(dir string) error { return os.WriteFile(filepath.Join(dir, "clean"), []byte("15G\n"), 0o644) },
		"file removed":  func(dir string) error { return os.Remove(filepath.Join(dir, "clean")) },
		"dir removed":   os.RemoveAll,
	}
	for name, let := range release {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := filepath.Join(t.TempDir(), "disk")
			if err := os.Mkdir(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			for file, body := range map[string]string{"clean.sh": cleanScriptBody, "clean": "hold\n", "free": "5G\n"} {
				if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			// The script prints nothing while it holds, so the shell trace is what shows it looping.
			cmd := exec.Command("sh", "-x", cleanScript(dir))
			trace, err := cmd.StderrPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = cmd.Process.Kill() })
			looped := make(chan struct{})
			done := make(chan error, 1)
			go func() {
				sleeps := 0
				for lines := bufio.NewScanner(trace); lines.Scan(); {
					if strings.Contains(lines.Text(), "sleep") {
						if sleeps++; sleeps == 2 {
							close(looped)
						}
					}
				}
				done <- cmd.Wait()
			}()

			select {
			case <-looped:
			case err := <-done:
				t.Fatalf("script ended while clean held %q: %v", "hold", err)
			case <-time.After(10 * time.Second):
				t.Fatal("script never looped")
			}
			if free, err := os.ReadFile(filepath.Join(dir, "free")); err != nil || string(free) != "5G\n" {
				t.Fatalf("free = %q, %v, want it untouched", free, err)
			}
			if err := let(dir); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-done:
				if err != nil {
					t.Fatalf("released script: %v", err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("script still running after release")
			}
			if free, err := os.ReadFile(filepath.Join(dir, "free")); err == nil && string(free) != "5G\n" {
				t.Fatalf("free = %q after release, want it untouched", free)
			}
		})
	}
}
