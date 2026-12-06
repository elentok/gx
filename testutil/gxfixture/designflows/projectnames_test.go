package designflows

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
)

// The read-only TestProjectNamesScenario_* tests share one fixture, which TestMain starts.
var projectNames *running

func sharedProjectNames(t *testing.T) *running {
	t.Helper()
	if projectNames == nil {
		t.Skip("the project-names fixture is not running: -run skipped the ProjectNames tests")
	}
	projectNames.AttachStderr(t)
	return projectNames
}

func TestProjectNamesScenario_SeedsTheDefaultWorkspaceCards(t *testing.T) {
	t.Parallel()
	r := sharedProjectNames(t)
	const long = "redesign-the-whole-sidebar-so-that-very-long-design-names-get-cut"
	const longEpic = "implement-the-new-sidebar-rows-with-a-really-long-epic-name-that-wraps"
	// project:name|section|status words|unread. The running epic appears once the server launched the workers.
	want := []string{
		"gx:sidebar-project-name|needs-you|Designing|false",
		"gx:web-performance-regression-alerts|implementing|Implementing...|false",
		"gx:ready-follow-ups|ready-to-queue|Not started|false",
		"blog:ready-follow-ups|ready-to-queue|Not started|false",
		"dotfiles:ready-follow-ups|ready-to-queue|Not started|false",
		"gx:ready-follow-ups-2|ready-to-queue|Not started|false",
		"dotfiles:rebase-mid-implement|ready-to-design|Not started|false",
		"gx:" + long + "|ready-to-design|Not started|false",
		"gx:" + longEpic + "|ready-to-queue|Not started|false",
		"a-project-with-a-very-long-name-for-the-sidebar:epic-in-a-long-project|ready-to-queue|Not started|false",
		"gx:on-hold-epic|on-hold|Not started|false",
		"blog:unread-epic|needs-you|Implementing...|true",
	}
	var got, missing []string
	testutil.Poll(60*time.Second, 500*time.Millisecond, func() bool {
		got = got[:0]
		for _, c := range r.cardsOf(t) {
			got = append(got, c.Project+":"+c.Name+"|"+string(c.Section)+"|"+c.StatusWords+"|"+boolWord(c.Unread))
		}
		missing = slices.DeleteFunc(slices.Clone(want), func(w string) bool { return slices.Contains(got, w) })
		return len(missing) == 0
	})
	if len(missing) > 0 {
		t.Fatalf("missing cards %v\ngot:\n%s", missing, strings.Join(got, "\n"))
	}
	for _, c := range r.cardsOf(t) {
		if c.Unread && c.Name != "unread-epic" {
			t.Errorf("card %s is unread, want only unread-epic", c.Address)
		}
		if c.Workspace != "" && c.Workspace != "Default workspace" && c.Workspace != "home" {
			t.Errorf("card %s is in workspace %q, want the Default workspace", c.Address, c.Workspace)
		}
	}
}

func boolWord(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func TestProjectNamesScenario_SeedsChatsAndDrafts(t *testing.T) {
	t.Parallel()
	r := sharedProjectNames(t)
	var sessions []wire.SessionInfo
	if err := json.Unmarshal([]byte(r.Gx(t, "agents", "list", "--json")), &sessions); err != nil {
		t.Fatal(err)
	}
	projectOf := map[string]string{}
	for _, si := range sessions {
		if !si.Queue {
			projectOf[si.Name] = si.Project
		}
	}
	if p, ok := projectOf["why does the rebase stall"]; !ok || p != "dotfiles" {
		t.Errorf("rebase chat project = %q (found %v), want dotfiles; chats %v", p, ok, projectOf)
	}
	if p, ok := projectOf["quick question about tmux"]; !ok || p != "" {
		t.Errorf("tmux chat project = %q (found %v), want an empty project; chats %v", p, ok, projectOf)
	}

	var snap wire.Snapshot
	if err := json.Unmarshal([]byte(r.Gx(t, "server", "snapshot", "--json")), &snap); err != nil {
		t.Fatal(err)
	}
	if len(snap.DesignDrafts) != 1 || snap.DesignDrafts[0].Label != "Untitled design" ||
		snap.DesignDrafts[0].Project != "gx" || snap.DesignDrafts[0].Workspace != "Default workspace" {
		t.Errorf("design drafts = %+v, want one \"Untitled design\" in gx in the Default workspace", snap.DesignDrafts)
	}
	if len(snap.ChatDrafts) != 1 || snap.ChatDrafts[0].Label != "Untitled chat" ||
		snap.ChatDrafts[0].Project != "blog" || snap.ChatDrafts[0].Workspace != "Default workspace" {
		t.Errorf("chat drafts = %+v, want one \"Untitled chat\" in blog in the Default workspace", snap.ChatDrafts)
	}

	// The Queue agents appear once the server has launched the workers.
	var nested int
	testutil.Poll(60*time.Second, time.Second, func() bool {
		if err := json.Unmarshal([]byte(r.Gx(t, "agents", "list", "--json")), &sessions); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(r.Gx(t, "server", "snapshot", "--json")), &snap); err != nil {
			t.Fatal(err)
		}
		placed := map[string]wire.SessionPlacement{}
		for _, p := range snap.Placements {
			placed[p.Session] = p
		}
		nested = 0
		for _, si := range sessions {
			if p := placed[si.ID]; si.Queue && p.Kind == "epic" && p.Epic == "gx:web-performance-regression-alerts" {
				nested++
			}
		}
		return nested == 2
	})
	if nested != 2 {
		t.Errorf("%d Queue agents under web-performance-regression-alerts, want 2", nested)
	}
}
