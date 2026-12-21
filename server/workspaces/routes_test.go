package workspaces_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/chatdrafts"
	"github.com/elentok/gx/server/designs/drafts"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/workspaces"
)

func TestWorkspacesRoutes_MoveDraftPublishes(t *testing.T) {
	f, ctx := startMembership(t)
	d, err := drafts.New(f.H.StateDir).Create("proj", "a-draft", "an idea")
	if err != nil {
		t.Fatal(err)
	}
	// Skip the Bugs workspace's event and a sentinel's: the stream replays from the start.
	if _, err := f.H.Client.Admin.CreateWorkspace(ctx, "s0"); err != nil {
		t.Fatal(err)
	}
	servertest.WaitForEvent(ctx, t, f.Evs, wire.EventWorkspacesChanged, "")
	servertest.WaitForEvent(ctx, t, f.Evs, wire.EventWorkspacesChanged, "")
	// moved returns the event types one move published; the sentinel
	// workspace's event comes after them on the ordered stream.
	chatEvents := 0
	moved := func(sentinel string, keys ...string) (workspacesEvents, draftEvents int) {
		chatEvents = 0
		t.Helper()
		if res, err := f.H.Client.Admin.MoveToWorkspace(ctx, "Bugs", keys...); err != nil || res.Results[0].Status != wire.TargetDone {
			t.Fatalf("move = %+v, %v", res, err)
		}
		if _, err := f.H.Client.Admin.CreateWorkspace(ctx, sentinel); err != nil {
			t.Fatal(err)
		}
		for {
			select {
			case ev := <-f.Evs:
				switch ev.Type {
				case wire.EventDesignDraftsChanged:
					draftEvents++
				case wire.EventChatDraftsChanged:
					chatEvents++
				case wire.EventWorkspacesChanged:
					workspacesEvents++
					// the sentinel's own event is the last one
					if workspacesEvents == 2 {
						return workspacesEvents, draftEvents
					}
				}
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
		}
	}
	if w, dr := moved("s1", drafts.MemberKey(d.ID)); w != 2 || dr != 1 {
		t.Errorf("draft move published %d workspaces-changed and %d design-drafts-changed, want 2 and 1", w, dr)
	}
	if chatEvents != 0 {
		t.Errorf("design draft move published %d chat-drafts-changed, want 0", chatEvents)
	}
	if w, dr := moved("s2", "proj:plain"); w != 2 || dr != 0 {
		t.Errorf("design move published %d workspaces-changed and %d design-drafts-changed, want 2 and 0", w, dr)
	}
	chat := chatdrafts.MemberKey(seedChatDraft(t, f.H.StateDir))
	if w, dr := moved("s3", chat); w != 2 || dr != 0 || chatEvents != 1 {
		t.Errorf("chat draft move published %d workspaces-changed, %d design-drafts-changed and %d chat-drafts-changed, want 2, 0 and 1", w, dr, chatEvents)
	}
}

func names(l []wire.Workspace) []string {
	out := make([]string, len(l))
	for i, w := range l {
		out[i] = w.Name
	}
	return out
}

func TestWorkspacesRoutes_CreateRenameDeleteEachPublishOneEvent(t *testing.T) {
	h := servertest.Start(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	evs, err := h.Client.Events(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}

	l, err := h.Client.Reads.Workspaces(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{workspaces.DefaultName}; !slices.Equal(names(l.Workspaces), want) || !l.Workspaces[0].Default {
		t.Fatalf("initial list = %+v, want only the Default workspace", l.Workspaces)
	}

	res, err := h.Client.Admin.CreateWorkspace(ctx, "Bugs")
	if err != nil || res.Refused {
		t.Fatalf("create = %+v, %v", res, err)
	}
	servertest.WaitForEvent(ctx, t, evs, wire.EventWorkspacesChanged, "")
	if want := []string{workspaces.DefaultName, "Bugs"}; !slices.Equal(names(res.Workspaces), want) {
		t.Errorf("after create = %v, want %v", names(res.Workspaces), want)
	}

	res, err = h.Client.Admin.RenameWorkspace(ctx, "Bugs", "Fixes")
	if err != nil || res.Refused {
		t.Fatalf("rename = %+v, %v", res, err)
	}
	servertest.WaitForEvent(ctx, t, evs, wire.EventWorkspacesChanged, "")
	if want := []string{workspaces.DefaultName, "Fixes"}; !slices.Equal(names(res.Workspaces), want) {
		t.Errorf("after rename = %v, want %v", names(res.Workspaces), want)
	}

	snap, err := h.Client.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{workspaces.DefaultName, "Fixes"}; !slices.Equal(names(snap.Workspaces), want) {
		t.Errorf("snapshot workspaces = %v, want %v", names(snap.Workspaces), want)
	}

	res, err = h.Client.Admin.DeleteWorkspace(ctx, "Fixes")
	if err != nil || res.Refused {
		t.Fatalf("delete = %+v, %v", res, err)
	}
	servertest.WaitForEvent(ctx, t, evs, wire.EventWorkspacesChanged, "")
	if want := []string{workspaces.DefaultName}; !slices.Equal(names(res.Workspaces), want) {
		t.Errorf("after delete = %v, want %v", names(res.Workspaces), want)
	}
}

func viewsOf(l []wire.Workspace) map[string]wire.WorkspaceView {
	out := map[string]wire.WorkspaceView{}
	for _, w := range l {
		out[w.Name] = w.View
	}
	return out
}

func TestWorkspacesRoutes_ViewSetsOneEventSurvivesRestartAndRefusalStoresNothing(t *testing.T) {
	h := servertest.Start(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	evs, err := h.Client.Events(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.Client.Admin.CreateWorkspace(ctx, "Bugs"); err != nil {
		t.Fatal(err)
	}
	servertest.WaitForEvent(ctx, t, evs, wire.EventWorkspacesChanged, "")

	bugs := wire.WorkspaceView{StarredOnTop: true, Group: wire.WorkspaceGroupStatus, Sort: wire.SortName}
	res, err := h.Client.Admin.SetWorkspaceView(ctx, "Bugs", bugs)
	if err != nil || res.Refused {
		t.Fatalf("view = %+v, %v", res, err)
	}
	servertest.WaitForEvent(ctx, t, evs, wire.EventWorkspacesChanged, "")
	if got := viewsOf(res.Workspaces)["Bugs"]; got != bugs {
		t.Errorf("result view = %+v, want %+v", got, bugs)
	}

	res, err = h.Client.Admin.SetWorkspaceView(ctx, "Bugs", wire.WorkspaceView{Group: "random", Sort: wire.SortName})
	if err != nil || !res.Refused || res.Reason != wire.ReasonWorkspaceBadView {
		t.Fatalf("bad view = %+v, %v", res, err)
	}
	for _, v := range append(slices.Clone(wire.WorkspaceGroups), wire.Sorts...) {
		if !strings.Contains(res.Message, v) {
			t.Errorf("message %q does not list %q", res.Message, v)
		}
	}
	snap, err := h.Client.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := viewsOf(snap.Workspaces)["Bugs"]; got != bugs {
		t.Errorf("snapshot view after a refusal = %+v, want %+v", got, bugs)
	}

	def := wire.WorkspaceView{NeedsYouOnTop: true, Group: wire.WorkspaceGroupNone, Sort: wire.SortActivity}
	if _, err := h.Client.Admin.SetWorkspaceView(ctx, workspaces.DefaultName, def); err != nil {
		t.Fatal(err)
	}
	h.Restart(t)
	l, err := h.Client.Reads.Workspaces(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := viewsOf(l.Workspaces)
	if got["Bugs"] != bugs || got[workspaces.DefaultName] != def {
		t.Errorf("after restart views = %v, want Bugs=%+v and Default=%+v", got, bugs, def)
	}
}

func TestWorkspacesRoutes_Refusals(t *testing.T) {
	h := servertest.Start(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := h.Client.Admin.CreateWorkspace(ctx, "Bugs"); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		do     func() (wire.WorkspaceResult, error)
		reason string
	}{
		{"clash ignores case", func() (wire.WorkspaceResult, error) { return h.Client.Admin.CreateWorkspace(ctx, "BUGS") }, wire.ReasonWorkspaceNameTaken},
		{"blank name", func() (wire.WorkspaceResult, error) { return h.Client.Admin.CreateWorkspace(ctx, "  ") }, wire.ReasonWorkspaceBlankName},
		{"delete Default", func() (wire.WorkspaceResult, error) {
			return h.Client.Admin.DeleteWorkspace(ctx, workspaces.DefaultName)
		}, wire.ReasonWorkspaceDefaultFixed},
		{"rename unknown", func() (wire.WorkspaceResult, error) { return h.Client.Admin.RenameWorkspace(ctx, "Nope", "X") }, wire.ReasonWorkspaceUnknown},
		{"view unknown value", func() (wire.WorkspaceResult, error) {
			return h.Client.Admin.SetWorkspaceView(ctx, "Bugs", wire.WorkspaceView{Group: "random", Sort: wire.SortName})
		}, wire.ReasonWorkspaceBadView},
		{"view unknown workspace", func() (wire.WorkspaceResult, error) {
			return h.Client.Admin.SetWorkspaceView(ctx, "Nope", wire.DefaultWorkspaceView)
		}, wire.ReasonWorkspaceUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := tt.do()
			if err != nil {
				t.Fatal(err)
			}
			if !res.Refused || res.Reason != tt.reason || res.Message == "" {
				t.Errorf("result = %+v, want refused with %q and a message", res, tt.reason)
			}
		})
	}
}
