package designs_test

import (
	"testing"
	"time"

	"github.com/elentok/gx/server/designs/drafts"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
)

func (f designsFixture) openFrom(t *testing.T, slug, from string) {
	t.Helper()
	res, err := f.h.Client.Sessions.OpenDesign(f.ctx, wire.DesignOpenRequest{Epic: slug, NewDesign: true, Idea: "an idea", Project: "proj", FromSession: from})
	if err != nil || res.Refused {
		t.Fatalf("open = %+v, %v", res, err)
	}
}

func TestDesignsOpenNew_DraftStarMovesToTheDesign(t *testing.T) {
	t.Parallel()
	f := startDesigns(t)
	d := f.seedDraft(t, "proj", "starred-idea", "an idea")
	f.shared().Star(t, drafts.MemberKey(d.ID))
	f.openFromDraft(t, "starred-idea", "an idea", d.ID)
	ws := f.h.Server.Workspaces()
	if !ws.IsStarred("proj:starred-idea") {
		t.Error("the new Design is not starred")
	}
	// The draft's own star is dropped by the next rescan's prune, which the file
	// watcher runs after the open returns (Refresh runs no rescan step), so wait.
	var got []string
	if !servertest.Poll(10*time.Second, func() bool {
		got = f.shared().StarredKeys(t)
		return len(got) == 1
	}) {
		t.Errorf("starred = %v, want only the Design", got)
	}
}

func TestDesignsOpenNew_ChatStarIsCopiedAndDesignSessionIsNot(t *testing.T) {
	t.Parallel()
	f := startDesigns(t)
	res, err := f.h.Client.Sessions.Create(f.ctx, wire.CreateSessionRequest{Project: "proj", Dir: t.TempDir()})
	if err != nil || res.Session == nil {
		t.Fatalf("create chat = %+v, %v", res, err)
	}
	chat := res.Session.ID
	f.shared().Star(t, chat)
	f.openFrom(t, "from-chat", chat)
	ws := f.h.Server.Workspaces()
	if !ws.IsStarred("proj:from-chat") || !ws.IsStarred(chat) {
		t.Errorf("starred = %v, want the chat and the Design", f.shared().StarredKeys(t))
	}

	// A Design session id is no star key, so nothing is copied from it.
	design := f.open(t, "proj:from-chat", false)
	if design.Session == nil {
		t.Fatalf("open design = %+v", design)
	}
	f.openFrom(t, "from-design", design.Session.ID)
	if ws.IsStarred("proj:from-design") {
		t.Error("a Design started from a Design session is starred")
	}
}
