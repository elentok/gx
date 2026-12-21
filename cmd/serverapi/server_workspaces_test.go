package serverapi

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
)

// runWorkspaces runs `gx server workspaces args...` against a live test server.
func runWorkspaces(t *testing.T, h *servertest.Harness, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	d := Deps{Env: cmdbase.Env{
		Stdout:    &out,
		NewClient: func() (*apiclient.Client, error) { return h.Client, nil },
	}}
	err := execute(t, append([]string{"server", "workspaces"}, args...), d)
	return out.String(), err
}

func TestServerWorkspaces_CreateThenClashAndDefaultDeleteRefuse(t *testing.T) {
	h := servertest.Start(t)

	if _, err := runWorkspaces(t, h, "create", "Bugs"); err != nil {
		t.Fatalf("create Bugs: %v", err)
	}
	_, err := runWorkspaces(t, h, "create", "BUGS")
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("create BUGS err = %v, want the name clash", err)
	}
	if _, err := runWorkspaces(t, h, "delete", "Default workspace"); err == nil {
		t.Error("delete of the Default workspace exited zero")
	}

	out, err := runWorkspaces(t, h, "list")
	if err != nil {
		t.Fatal(err)
	}
	if want := "Default workspace\t0\t0 needs you\tdefault\nBugs\t0\t0 needs you\n"; out != want {
		t.Errorf("list =%q, want %q", out, want)
	}
}

func TestServerWorkspaces_RenameAndDelete(t *testing.T) {
	h := servertest.Start(t)
	for _, args := range [][]string{{"create", "Bugs"}, {"rename", "Bugs", "Fixes"}} {
		if _, err := runWorkspaces(t, h, args...); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
	out, err := runWorkspaces(t, h, "list")
	if err != nil || !strings.Contains(out, "Fixes\t0\t0 needs you\n") {
		t.Fatalf("list after rename = %q, %v", out, err)
	}
	if _, err := runWorkspaces(t, h, "delete", "Fixes"); err != nil {
		t.Fatal(err)
	}
	if out, _ = runWorkspaces(t, h, "list"); strings.Contains(out, "Fixes") {
		t.Errorf("list after delete = %q, want no Fixes", out)
	}
}

func TestServerWorkspaces_JSONMatchesTheRoute(t *testing.T) {
	h := servertest.Start(t)
	if _, err := runWorkspaces(t, h, "create", "Bugs"); err != nil {
		t.Fatal(err)
	}
	out, err := runWorkspaces(t, h, "list", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var got wire.WorkspaceList
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("decode %q: %v", out, err)
	}
	want, err := h.Client.Reads.Workspaces(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Workspaces) != len(want.Workspaces) || got.Workspaces[1] != want.Workspaces[1] {
		t.Errorf("--json = %+v, route = %+v", got, want)
	}

	out, err = runWorkspaces(t, h, "create", "bugs", "--json")
	cmdtest.RequireRefusalExit(t, err)
	var res wire.WorkspaceResult
	if err := json.Unmarshal([]byte(out), &res); err != nil || !res.Refused || res.Reason != wire.ReasonWorkspaceNameTaken {
		t.Errorf("--json refusal = %q (%v)", out, err)
	}
}

func TestServerWorkspaces_ViewReadSetAndRefuse(t *testing.T) {
	h := servertest.Start(t)
	if _, err := runWorkspaces(t, h, "create", "Bugs"); err != nil {
		t.Fatal(err)
	}
	out, err := runWorkspaces(t, h, "view", "Bugs")
	if err != nil || out != "needs-you=on starred=off group=none sort=name\n" {
		t.Errorf("read = %q (%v), want the default", out, err)
	}
	out, err = runWorkspaces(t, h, "view", "Bugs", "--needs-you=false", "--starred", "--group", "project", "--sort", "activity")
	want := "needs-you=off starred=on group=project sort=activity\n"
	if err != nil || out != want {
		t.Errorf("set = %q (%v), want %q", out, err, want)
	}
	// A flag changes only its own part.
	if out, err = runWorkspaces(t, h, "view", "bugs", "--group", "status"); err != nil || out != "needs-you=off starred=on group=status sort=activity\n" {
		t.Errorf("partial set = %q (%v)", out, err)
	}

	out, err = runWorkspaces(t, h, "list", "--json")
	var l wire.WorkspaceList
	if err != nil || json.Unmarshal([]byte(out), &l) != nil || l.Workspaces[1].View.Group != wire.WorkspaceGroupStatus {
		t.Errorf("list --json = %q (%v), want Bugs group status", out, err)
	}

	_, err = runWorkspaces(t, h, "view", "Bugs", "--group", "random")
	if err == nil {
		t.Fatal("an unknown value exited zero")
	}
	help, helpErr := runWorkspaces(t, h, "view", "--help")
	if helpErr != nil {
		t.Fatal(helpErr)
	}
	for _, v := range append(slices.Clone(wire.WorkspaceGroups), wire.Sorts...) {
		if !strings.Contains(err.Error(), v) {
			t.Errorf("unknown value err = %v, want it to name %q", err, v)
		}
		if !strings.Contains(help, v) {
			t.Errorf("help = %q, want it to name %q", help, v)
		}
	}
	if _, err = runWorkspaces(t, h, "view", "Nope", "--sort", "name"); err == nil {
		t.Error("an unknown workspace on set exited zero")
	}
	if _, err = runWorkspaces(t, h, "view", "Nope"); err == nil {
		t.Error("an unknown workspace on read exited zero")
	}
	if out, _ = runWorkspaces(t, h, "view", "Bugs"); out != "needs-you=off starred=on group=status sort=activity\n" {
		t.Errorf("after refusals view = %q, want it unchanged", out)
	}
}

func TestServerWorkspaces_ListShowsNeedsYouCount(t *testing.T) {
	store := t.TempDir()
	servertest.WriteTicketWith(t, store, "proj", "stuck", "01", "broken", servertest.TicketOpts{PauseReason: "iteration-error"})
	h := servertest.StartWithStore(t, store)

	out, err := runWorkspaces(t, h, "list")
	if want := "Default workspace\t0\t1 needs you\tdefault\n"; err != nil || out != want {
		t.Errorf("list = %q (%v), want %q", out, err, want)
	}
	out, err = runWorkspaces(t, h, "list", "--json")
	var got wire.WorkspaceList
	if err != nil || json.Unmarshal([]byte(out), &got) != nil || len(got.Workspaces) != 1 || got.Workspaces[0].NeedsYou != 1 {
		t.Errorf("--json = %q (%v), want needs_you 1", out, err)
	}
}

func TestServerWorkspaces_ReorderMoveRemove(t *testing.T) {
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "plain", "01", "first", "")
	servertest.WriteTicket(t, store, "proj", "follow-ups", "01", "first", "")
	h := servertest.StartWithStore(t, store)
	for _, n := range []string{"Bugs", "Ideas"} {
		if _, err := runWorkspaces(t, h, "create", n); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := runWorkspaces(t, h, "reorder", "Ideas", "Default workspace", "Bugs"); err != nil {
		t.Fatalf("reorder: %v", err)
	}
	out, _ := runWorkspaces(t, h, "list")
	if want := "Ideas\t0\t0 needs you\nDefault workspace\t0\t0 needs you\tdefault\nBugs\t0\t0 needs you\n"; out != want {
		t.Errorf("list after reorder = %q, want %q", out, want)
	}
	if _, err := runWorkspaces(t, h, "reorder", "Ideas", "Bugs"); err == nil {
		t.Error("a partial reorder exited zero")
	}

	if _, err := runWorkspaces(t, h, "move", "proj:plain", "Bugs"); err != nil {
		t.Fatalf("move: %v", err)
	}
	out, _ = runWorkspaces(t, h, "list")
	if !strings.Contains(out, "Bugs\t1\t0 needs you\n") {
		t.Errorf("list after move = %q, want Bugs with one member", out)
	}
	for _, key := range []string{"proj:follow-ups", "proj:nope"} {
		if _, err := runWorkspaces(t, h, "move", key, "Bugs"); err == nil {
			t.Errorf("move %s exited zero", key)
		}
	}

	out, err := runWorkspaces(t, h, "move", "proj:follow-ups", "Bugs", "--json")
	var res wire.TargetsResult
	if err == nil || json.Unmarshal([]byte(out), &res) != nil || len(res.Results) != 1 || !res.Results[0].Refused() || res.Results[0].Reason != wire.ReasonWorkspaceNotJoinable {
		t.Errorf("--json refusal = %q (%v), want the envelope and a non-zero exit", out, err)
	}

	out, err = runWorkspaces(t, h, "move", "proj:plain", "proj:nope", "Bugs")
	if err == nil || !strings.HasPrefix(out, "done proj:plain\nrefused proj:nope: ") || !strings.HasSuffix(out, "1 done, 1 refused\n") {
		t.Errorf("two-target move = %q (%v), want a line per target and the summary", out, err)
	}
	if _, err := runWorkspaces(t, h, "move", "proj:plain"); err == nil {
		t.Error("move without a workspace exited zero")
	}

	if _, err := runWorkspaces(t, h, "remove", "proj:plain"); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if _, err := runWorkspaces(t, h, "remove", "proj:plain"); err != nil {
		t.Errorf("remove of a Default member = %v, want a no-op success", err)
	}
	if out, _ = runWorkspaces(t, h, "list"); !strings.Contains(out, "Bugs\t0\t0 needs you\n") {
		t.Errorf("list after remove = %q, want Bugs empty", out)
	}
}
