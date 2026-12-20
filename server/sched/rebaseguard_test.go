package sched

import (
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/ralphloop"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/server/broker"
	"github.com/elentok/gx/server/index"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/sched/rebaseguard"
	"github.com/elentok/gx/server/settings"
	"github.com/elentok/gx/tickets"
)

// rebaseRig is a launcher over a store whose epic "e" has epicFrontmatter.
func rebaseRig(t *testing.T, epicFrontmatter string) (*Launcher, string) {
	t.Helper()
	store := t.TempDir()
	proj := filepath.Join(store, "proj")
	epic := filepath.Join(proj, "e")
	if err := os.MkdirAll(epic, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(path, content string) {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(proj, "project.json"), `{"name":"proj"}`)
	write(filepath.Join(epic, "ticket.md"), "---\n"+epicFrontmatter+"\n---\n")
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	idx := index.New(store, broker.New(8), log)
	l := NewLauncher(LauncherDeps{Projects: projects.NewRegistry(
		func() projects.Env { return projects.Env{TicketStore: store} },
		log, idx, &settings.Holder{}, nil, nil, nil)})
	return l, epic
}

var rebaseTicket = tickets.Address{Project: "proj", Epic: "e", ID: "01"}

func TestLaunch_RefusedWhileTheEpicIsRebasing(t *testing.T) {
	t.Parallel()
	l, _ := rebaseRig(t, "rebase_state: rebasing")
	if _, err := l.launch(deps.Deps{}, rebaseTicket, ralphloop.OneIteration{}, t.TempDir()); !errors.Is(err, rebaseguard.ErrRefused) {
		t.Fatalf("launch err = %v, want ErrRefused", err)
	}
	if err := rebaseguard.Check(l.Projects.Epics, rebaseTicket); !errors.Is(err, rebaseguard.ErrRefused) {
		t.Errorf("guard err = %v, want ErrRefused", err)
	}
}

func TestRebaseGuard_PassesWhenTheEpicIsClear(t *testing.T) {
	t.Parallel()
	l, _ := rebaseRig(t, "status: open")
	if err := rebaseguard.Check(l.Projects.Epics, rebaseTicket); err != nil {
		t.Errorf("guard err = %v, want nil", err)
	}
}

// A refused claim writes nothing, so a paused ticket keeps its answer.
func TestClaim_RefusedWhileRebasingTouchesNoTicket(t *testing.T) {
	t.Parallel()
	l, epic := rebaseRig(t, "rebase_state: rebasing")
	path := filepath.Join(epic, "01.md")
	const body = "---\nid: \"01\"\nstatus: paused\n---\n# t\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := l.claim(queue.RootRef{Project: "proj", Epic: "e"}, rebaseTicket, tickets.Ticket{Identifier: "01", Path: path}, "", "claude", nil)
	if c != nil || err != nil {
		t.Fatalf("claim = %v, %v, want nil, nil", c, err)
	}
	if got, _ := os.ReadFile(path); string(got) != body {
		t.Errorf("ticket changed:\n%s", got)
	}
}
