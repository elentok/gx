package designflows

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/followuplist"
	"github.com/elentok/gx/testutil"
)

func TestProjectNamesScenario_SeedsJudgeRows(t *testing.T) {
	t.Parallel()
	r := sharedProjectNames(t)
	var list followuplist.FollowUpList
	// The judging row appears once the server claims the running judge.
	testutil.Poll(40*time.Second, 500*time.Millisecond, func() bool {
		if err := json.Unmarshal([]byte(r.Gx(t, "server", "follow-ups", "--json")), &list); err != nil {
			t.Fatal(err)
		}
		return len(list.Judging) == 1
	})
	if len(list.Asking) != 1 || !strings.HasPrefix(list.Asking[0].Title, "add a retry limit to the pol") {
		t.Errorf("asking rows = %+v, want one titled \"add a retry limit to the pol...\"", list.Asking)
	}
	if len(list.Failed) != 1 || len(list.Judging) != 1 || len(list.Waiting) != 3 {
		t.Errorf("rows: %d failed, %d judging, %d waiting, want 1, 1 and 3", len(list.Failed), len(list.Judging), len(list.Waiting))
	}
	rows := append(append(append(append([]followuplist.FollowUpRow{}, list.Asking...), list.Failed...), list.Judging...), list.Waiting...)
	for _, row := range rows {
		if row.Project != "blog" {
			t.Errorf("row %s is in project %q, want blog", row.Address, row.Project)
		}
	}
	for _, row := range list.Waiting {
		if len(row.WaitingOn) != 1 || row.WaitingOn[0] != "blog:ready-follow-ups" {
			t.Errorf("waiting row %s waits on %v, want [blog:ready-follow-ups]", row.Address, row.WaitingOn)
		}
	}
}

func TestProjectNamesScenario_SeedsAgentsAndTheHomeWorkspace(t *testing.T) {
	t.Parallel()
	r := sharedProjectNames(t)
	var (
		sessions []wire.SessionInfo
		snap     wire.Snapshot
		nested   int
		other    int
		judges   int
	)
	// The Queue agents appear once the server has launched the workers.
	testutil.Poll(40*time.Second, time.Second, func() bool {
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
		nested, other, judges = 0, 0, 0
		for _, si := range sessions {
			p, has := placed[si.ID]
			switch {
			case !si.Queue:
			case strings.HasPrefix(si.Ticket, "blog:one-offs/"):
				if has {
					judges++
				}
			case has && p.Kind == "epic" && p.Epic == "gx:web-performance-regression-alerts":
				nested++
			case has && p.Kind == wire.PlacementOther && si.Project == "gx" && strings.HasPrefix(si.Ticket, "gx:one-offs/"):
				other++
			}
		}
		return nested == 2 && other == 1
	})
	if nested != 2 || other != 1 || judges != 0 {
		t.Errorf("%d agents under web-performance-regression-alerts, %d in Other for gx, %d placed judges; want 2, 1 and 0", nested, other, judges)
	}

	// Cards of the workspace home and the Default workspace.
	workspaceOf := map[string]string{}
	for _, c := range r.cardsOf(t) {
		workspaceOf[c.Address] = c.Workspace
	}
	for _, addr := range []string{"notes:ready-follow-ups", "dotfiles:dotfiles-cleanup", "notes:notes-design"} {
		if got := workspaceOf[addr]; got != "home" {
			t.Errorf("card %s is in workspace %q, want home", addr, got)
		}
	}

	// Chats: name -> project and workspace.
	placed := map[string]wire.SessionPlacement{}
	for _, p := range snap.Placements {
		placed[p.Session] = p
	}
	type chat struct{ project, workspace string }
	chats := map[string]chat{}
	for _, si := range sessions {
		if !si.Queue {
			chats[si.Name] = chat{si.Project, placed[si.ID].Workspace}
		}
	}
	for name, want := range map[string]chat{
		"why is the jump list slow": {"gx", "Default workspace"},
		"zsh startup is slow":       {"dotfiles", "Default workspace"},
		"ideas for the notes app":   {"notes", "home"},
	} {
		if got, ok := chats[name]; !ok || got != want {
			t.Errorf("chat %q = %+v (found %v), want %+v; chats %v", name, got, ok, want, chats)
		}
	}
	var home bool
	for _, w := range snap.Workspaces {
		home = home || w.Name == "home"
	}
	if !home {
		t.Errorf("workspaces %+v lack home", snap.Workspaces)
	}
}
