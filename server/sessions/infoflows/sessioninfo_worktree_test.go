package infoflows_test

import (
	"encoding/json"
	"testing"

	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/tickets"
)

func TestSessionInfoWorktree_OwnOnlyForAMadePlainChat(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		meta    sessions.Meta
		wantOwn string
	}{
		"plain chat made in a new worktree": {sessions.Meta{Dir: "/wt/a", MadeWorktree: true}, "/wt/a"},
		"plain chat in an existing folder":  {sessions.Meta{Dir: "/wt/a"}, ""},
		"design run with a made worktree":   {sessions.Meta{Dir: "/wt/a", MadeWorktree: true, Flow: tickets.FlowDesign, Ticket: "p:e/1"}, ""},
		"triage agent with a made worktree": {sessions.Meta{Dir: "/wt/a", MadeWorktree: true, Flow: tickets.FlowTriage}, ""},
		"fix agent with a made worktree":    {sessions.Meta{Dir: "/wt/a", MadeWorktree: true, FixOf: "p:e/1"}, ""},
		"ticket chat with a made worktree":  {sessions.Meta{Dir: "/wt/a", MadeWorktree: true, Ticket: "p:e/1"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := tc.meta.Info().OwnWorktree; got != tc.wantOwn {
				t.Errorf("own_worktree = %q, want %q", got, tc.wantOwn)
			}
		})
	}
}

func TestSessionInfoWorktree_LinkedIsListedOrOmitted(t *testing.T) {
	t.Parallel()
	linked, err := json.Marshal(sessions.Meta{LinkedWorktree: "/wt/b"}.Info())
	if err != nil {
		t.Fatal(err)
	}
	bare, err := json.Marshal(sessions.Meta{}.Info())
	if err != nil {
		t.Fatal(err)
	}
	var gotLinked, gotBare map[string]any
	if err := json.Unmarshal(linked, &gotLinked); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(bare, &gotBare); err != nil {
		t.Fatal(err)
	}
	if gotLinked["linked_worktree"] != "/wt/b" {
		t.Errorf("linked_worktree = %v, want /wt/b", gotLinked["linked_worktree"])
	}
	for _, key := range []string{"linked_worktree", "own_worktree"} {
		if _, ok := gotBare[key]; ok {
			t.Errorf("unlinked row has key %q, want it omitted", key)
		}
	}
}
