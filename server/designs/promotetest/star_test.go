package promotetest

import (
	"testing"

	"github.com/elentok/gx/server/chatdrafts"
)

func TestPromoteKeepsTheStar(t *testing.T) {
	f := startPromote(t)
	ws := f.H.Server.Workspaces()
	if err := ws.Star("proj:idea"); err != nil {
		t.Fatal(err)
	}
	if res, err := f.promote(t, "proj:idea", "what we found"); err != nil || res.Refused {
		t.Fatalf("promote = %+v, %v", res, err)
	}
	if !ws.IsStarred("proj:idea") {
		t.Error("the re-created Design lost its star")
	}
}

func TestRescanWhilePromoteCopyIsPendingKeepsTheStar(t *testing.T) {
	f := startHooked(t, chatdrafts.HookPromoteHalt)
	ws := f.H.Server.Workspaces()
	if err := ws.Star("proj:idea"); err != nil {
		t.Fatal(err)
	}
	f.halt(t)

	f.H.Server.Rescan()
	if !ws.IsStarred("proj:idea") {
		t.Error("a rescan with a pending promote copy dropped the star")
	}

	f.restart(t)
	f.awaitCopyGone(t)
	f.H.Server.Rescan()
	if !f.H.Server.Workspaces().IsStarred("proj:idea") {
		t.Error("the finished promote lost the star")
	}
}
