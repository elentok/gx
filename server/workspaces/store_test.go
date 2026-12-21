package workspaces

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"os"
	"path/filepath"

	"github.com/elentok/gx/server/broker"
	"github.com/elentok/gx/server/designs/drafts"
	"github.com/elentok/gx/server/wire"
)

// fakeDesigns answers only DesignExists; the embedded nil Directory panics on
// anything else, which these tests never reach.
type fakeDesigns struct {
	Directory
	designs map[string]bool
	drafts  map[string]bool
	chats   map[string]bool
}

func (f fakeDesigns) ChatDraftExists(id string) bool { return f.chats[id] }
func (f fakeDesigns) DesignExists(key string) bool   { return f.designs[key] }
func (f fakeDesigns) DraftExists(id string) bool     { return f.drafts[id] }
func (f fakeDesigns) DesignSlices(design string) []string {
	return []string{design + "-impl"}
}
func (f fakeDesigns) SliceDesign(key string) (string, bool) {
	design, ok := strings.CutSuffix(key, "-impl")
	return design, ok && f.designs[design]
}

func open(t *testing.T, dir string, b *broker.Broker) *Store {
	t.Helper()
	d := fakeDesigns{designs: map[string]bool{"p:nav": true}}
	s, err := Open(dir, b, func() Directory { return d })
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func names(s *Store) []string {
	var out []string
	for _, w := range s.Listed() {
		out = append(out, w.Name)
	}
	return out
}

func TestRefusals(t *testing.T) {
	s := open(t, t.TempDir(), broker.New(0))
	if err := s.Create("Bugs"); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		do   func() error
		want Reason
	}{
		{"duplicate ignoring case", func() error { return s.Create("BUGS") }, ReasonNameTaken},
		{"blank", func() error { return s.Create("   ") }, ReasonBlankName},
		{"default name taken", func() error { return s.Create("default WORKSPACE") }, ReasonNameTaken},
		{"delete default", func() error { return s.Delete(DefaultName) }, ReasonDefaultFixed},
		{"rename default", func() error { return s.Rename(DefaultName, "Home") }, ReasonDefaultFixed},
		{"rename onto another", func() error { return s.Rename("Bugs", "default workspace") }, ReasonNameTaken},
		{"rename to blank", func() error { return s.Rename("Bugs", " ") }, ReasonBlankName},
		{"delete unknown", func() error { return s.Delete("Nope") }, ReasonUnknown},
		{"member of unknown", func() error { return s.SetMember("p:a", "Nope") }, ReasonUnknown},
		{"view unknown group", func() error { return s.SetView("Bugs", wire.WorkspaceView{Group: "random", Sort: wire.SortName}) }, ReasonBadView},
		{"view unknown workspace", func() error { return s.SetView("Nope", wire.DefaultWorkspaceView) }, ReasonUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.do(); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %q", err, tt.want)
			}
		})
	}
	if got := names(s); !slices.Equal(got, []string{DefaultName, "Bugs"}) {
		t.Fatalf("list = %v", got)
	}
}

func TestSetView_TakesEveryListedValueAndNamesThemInTheRefusal(t *testing.T) {
	s := open(t, t.TempDir(), broker.New(0))
	refusal := s.SetView(DefaultName, wire.WorkspaceView{Group: "random", Sort: "random"})
	if !errors.Is(refusal, ReasonBadView) {
		t.Fatalf("err = %v, want %q", refusal, ReasonBadView)
	}
	for _, v := range append(slices.Clone(wire.WorkspaceGroups), wire.Sorts...) {
		if !strings.Contains(refusal.Error(), v) {
			t.Errorf("refusal %q does not name %q", refusal, v)
		}
	}
	for _, g := range wire.WorkspaceGroups {
		for _, so := range wire.Sorts {
			want := wire.WorkspaceView{StarredOnTop: true, Group: g, Sort: so}
			if err := s.SetView(DefaultName, want); err != nil || s.View(DefaultName) != want {
				t.Errorf("SetView(%+v) = %v, view = %+v", want, err, s.View(DefaultName))
			}
		}
	}
}

func TestOrder(t *testing.T) {
	s := open(t, t.TempDir(), broker.New(0))
	for _, n := range []string{"A", "B"} {
		if err := s.Create(n); err != nil {
			t.Fatal(err)
		}
	}
	if got := names(s); !slices.Equal(got, []string{DefaultName, "A", "B"}) {
		t.Fatalf("new last: %v", got)
	}
	if err := s.Move(DefaultName, 2); err != nil {
		t.Fatal(err)
	}
	if got := names(s); !slices.Equal(got, []string{"A", "B", DefaultName}) {
		t.Fatalf("default moved: %v", got)
	}
	if err := s.Move("b", 0); err != nil {
		t.Fatal(err)
	}
	if got := names(s); !slices.Equal(got, []string{"B", "A", DefaultName}) {
		t.Fatalf("b first: %v", got)
	}
}

func TestMembership(t *testing.T) {
	s := open(t, t.TempDir(), broker.New(0))
	if got := s.Workspace("p:unknown"); got != DefaultName {
		t.Fatalf("unknown key = %q", got)
	}
	if err := s.Create("Bugs"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetMember("p:a", "bugs"); err != nil {
		t.Fatal(err)
	}
	if got := s.Workspace("p:a"); got != "Bugs" {
		t.Fatalf("member = %q", got)
	}
	if err := s.Rename("Bugs", "Fixes"); err != nil {
		t.Fatal(err)
	}
	if got := s.Workspace("p:a"); got != "Fixes" {
		t.Fatalf("after rename = %q", got)
	}
	if err := s.Delete("Fixes"); err != nil {
		t.Fatal(err)
	}
	if got := s.Workspace("p:a"); got != DefaultName {
		t.Fatalf("after delete = %q", got)
	}
}

func openWithDraft(t *testing.T, id string) *Store {
	t.Helper()
	d := fakeDesigns{designs: map[string]bool{"p:nav": true}, drafts: map[string]bool{id: true}}
	s, err := Open(t.TempDir(), broker.New(0), func() Directory { return d })
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Create("Bugs"); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestStoreJoin_Draft(t *testing.T) {
	const id = "0123456789abcdef"
	s := openWithDraft(t, id)
	key := drafts.MemberKey(id)
	if err := s.Join(key, "Bugs"); err != nil {
		t.Fatalf("join existing draft = %v", err)
	}
	if got := s.Workspace(key); got != "Bugs" {
		t.Errorf("draft workspace = %q, want Bugs", got)
	}
	if err := s.Join(drafts.MemberKey("ffffffffffffffff"), "Bugs"); err != ReasonUnknownKey {
		t.Errorf("join unknown draft = %v, want ReasonUnknownKey", err)
	}
}

func TestDraftDefault(t *testing.T) {
	const id = "0123456789abcdef"
	s := openWithDraft(t, id)
	if got := s.Workspace(drafts.MemberKey(id)); got != DefaultName {
		t.Errorf("draft with no membership = %q, want Default", got)
	}
}

func TestDelete_DraftMemberFallsToDefault(t *testing.T) {
	const id = "0123456789abcdef"
	s := openWithDraft(t, id)
	key := drafts.MemberKey(id)
	if err := s.Join(key, "Bugs"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete("Bugs"); err != nil {
		t.Fatal(err)
	}
	if got := s.Workspace(key); got != DefaultName {
		t.Errorf("draft after workspace delete = %q, want Default", got)
	}
}

func TestDefaultMemberStoresNothing(t *testing.T) {
	s := open(t, t.TempDir(), broker.New(0))
	if err := s.Create("Bugs"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetMember("p:a", "Bugs"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetMember("p:a", DefaultName); err != nil {
		t.Fatal(err)
	}
	if len(s.st.Members) != 0 {
		t.Fatalf("members = %v, want none", s.st.Members)
	}
	if err := s.Remove("p:a"); err != nil {
		t.Fatalf("remove of a default member = %v, want nil", err)
	}
}

func TestImplFollowsDesign(t *testing.T) {
	s := open(t, t.TempDir(), broker.New(0))
	if err := s.Create("Nav"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetMember("p:nav-impl", "Nav"); err != nil {
		t.Fatal(err)
	}
	if got := s.Workspace("p:nav"); got != "Nav" {
		t.Fatalf("design = %q", got)
	}
	if err := s.Hold("p:nav"); err != nil {
		t.Fatal(err)
	}
	if !s.IsHeld("p:nav-impl") {
		t.Fatal("impl should read its design's hold")
	}
	// Without a Design the -impl key stands alone.
	if err := s.SetMember("p:other-impl", "Nav"); err != nil {
		t.Fatal(err)
	}
	if got := s.Workspace("p:other"); got != DefaultName {
		t.Fatalf("no design: %q", got)
	}
}

func TestHold(t *testing.T) {
	s := open(t, t.TempDir(), broker.New(0))
	if err := s.Create("Bugs"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetMember("p:a", "Bugs"); err != nil {
		t.Fatal(err)
	}
	if err := s.Hold("p:a"); err != nil {
		t.Fatal(err)
	}
	if !s.IsHeld("p:a") || s.Workspace("p:a") != "Bugs" {
		t.Fatal("held key should be held and keep its workspace")
	}
	if err := s.Unhold("p:a"); err != nil {
		t.Fatal(err)
	}
	if s.IsHeld("p:a") {
		t.Fatal("still held")
	}
}

func TestPrune(t *testing.T) {
	s := open(t, t.TempDir(), broker.New(0))
	if err := s.Create("Bugs"); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"p:gone", "p:kept"} {
		if err := s.SetMember(k, "Bugs"); err != nil {
			t.Fatal(err)
		}
		if err := s.Hold(k); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Prune(func(k string) bool { return k == "p:kept" }); err != nil {
		t.Fatal(err)
	}
	if s.Workspace("p:gone") != DefaultName || s.IsHeld("p:gone") {
		t.Fatal("gone key survived")
	}
	if s.Workspace("p:kept") != "Bugs" || !s.IsHeld("p:kept") {
		t.Fatal("kept key lost")
	}
}

func TestPrune_DropsDeadStarsAndKeepsLiveOnes(t *testing.T) {
	d := fakeDesigns{drafts: map[string]bool{"gone": true, "kept": true}}
	b := broker.New(0)
	s, err := Open(t.TempDir(), b, func() Directory { return d })
	if err != nil {
		t.Fatal(err)
	}
	gone, kept := drafts.MemberKey("gone"), drafts.MemberKey("kept")
	for _, k := range []string{gone, kept} {
		if err := s.Star(k); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Prune(func(k string) bool { return k == kept }); err != nil {
		t.Fatal(err)
	}
	if s.IsStarred(gone) || !s.IsStarred(kept) {
		t.Fatalf("gone starred = %v, kept starred = %v", s.IsStarred(gone), s.IsStarred(kept))
	}
	seq := b.CurrentSeq()
	if err := s.Prune(func(string) bool { return true }); err != nil {
		t.Fatal(err)
	}
	if got := b.CurrentSeq(); got != seq {
		t.Fatalf("no-op prune published: seq %d -> %d", seq, got)
	}
}

func TestPersistence(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir, broker.New(0))
	for _, n := range []string{"A", "B"} {
		if err := s.Create(n); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Move(DefaultName, 1); err != nil {
		t.Fatal(err)
	}
	if err := s.SetMember("p:x", "B"); err != nil {
		t.Fatal(err)
	}
	if err := s.Hold("p:x"); err != nil {
		t.Fatal(err)
	}

	r := open(t, dir, broker.New(0))
	if got := names(r); !slices.Equal(got, []string{"A", DefaultName, "B"}) {
		t.Fatalf("list = %v", got)
	}
	if r.Workspace("p:x") != "B" || !r.IsHeld("p:x") {
		t.Fatal("membership or hold lost on reopen")
	}
}

func listedView(s *Store, name string) wire.WorkspaceView {
	for _, w := range s.Listed() {
		if w.Name == name {
			return w.View
		}
	}
	return wire.WorkspaceView{}
}

func TestView(t *testing.T) {
	dir := t.TempDir()
	b := broker.New(0)
	s := open(t, dir, b)
	for _, n := range []string{"A", "B"} {
		if err := s.Create(n); err != nil {
			t.Fatal(err)
		}
	}
	def := wire.DefaultWorkspaceView
	if s.View("A") != def || listedView(s, "A") != def {
		t.Fatal("a new workspace should read the default")
	}

	seq := b.CurrentSeq()
	v := wire.WorkspaceView{StarredOnTop: true, Group: wire.WorkspaceGroupProject, Sort: wire.SortActivity}
	if err := s.SetView("a", v); err != nil {
		t.Fatal(err)
	}
	if b.CurrentSeq() != seq+1 {
		t.Fatalf("seq after set = %d, want %d", b.CurrentSeq(), seq+1)
	}
	if s.View("A") != v || listedView(s, "A") != v {
		t.Fatal("set value not read")
	}
	if s.View("B") != def {
		t.Fatal("another workspace changed")
	}
	if err := s.SetView("A", v); err != nil || b.CurrentSeq() != seq+1 {
		t.Fatalf("no-op set err=%v seq=%d", err, b.CurrentSeq())
	}
	if err := s.SetView("B", wire.WorkspaceView{Group: "bogus", Sort: wire.SortName}); !errors.Is(err, ReasonBadView) || s.View("B") != def || b.CurrentSeq() != seq+1 {
		t.Fatalf("refusal stored or published: %v", err)
	}

	if r := open(t, dir, broker.New(0)); r.View("A") != v {
		t.Fatal("view lost on reopen")
	}

	if err := s.Rename("A", "C"); err != nil {
		t.Fatal(err)
	}
	if s.View("C") != v || s.View("A") != def {
		t.Fatal("rename did not move the view")
	}
	if err := s.Delete("C"); err != nil {
		t.Fatal(err)
	}
	if err := s.Create("C"); err != nil {
		t.Fatal(err)
	}
	if s.View("C") != def {
		t.Fatal("delete kept the view")
	}
}

func TestViewFromFile_MigratesLegacySorts(t *testing.T) {
	dir := t.TempDir()
	write := func(body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, fileName), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"order":["Default workspace","A"],"members":{},"held":null}`)
	if s := open(t, dir, broker.New(0)); s.View("A") != wire.DefaultWorkspaceView {
		t.Fatal("file without sorts should read the default")
	}
	view := func(needsYou bool, group, sort string) wire.WorkspaceView {
		return wire.WorkspaceView{NeedsYouOnTop: needsYou, Group: group, Sort: sort}
	}
	for legacy, want := range map[string]wire.WorkspaceView{
		"needs-you": view(true, wire.WorkspaceGroupNone, wire.SortName),
		"name":      view(false, wire.WorkspaceGroupNone, wire.SortName),
		"activity":  view(false, wire.WorkspaceGroupNone, wire.SortActivity),
		"project":   view(false, wire.WorkspaceGroupProject, wire.SortName),
		"status":    view(false, wire.WorkspaceGroupStatus, wire.SortName),
		"weird":     wire.DefaultWorkspaceView,
	} {
		write(`{"order":["Default workspace","A"],"members":{},"sorts":{"A":"` + legacy + `"}}`)
		if got := open(t, dir, broker.New(0)).View("A"); got != want {
			t.Errorf("legacy %q reads %+v, want %+v", legacy, got, want)
		}
	}
	// A saved view wins over, and replaces, the legacy value.
	write(`{"order":["Default workspace","A"],"members":{},"sorts":{"A":"status"}}`)
	s := open(t, dir, broker.New(0))
	if err := s.SetView("A", view(true, wire.WorkspaceGroupNone, wire.SortActivity)); err != nil {
		t.Fatal(err)
	}
	if got := open(t, dir, broker.New(0)).View("A"); got != view(true, wire.WorkspaceGroupNone, wire.SortActivity) {
		t.Errorf("after save view = %+v", got)
	}
}

func TestWritesPublish(t *testing.T) {
	b := broker.New(0)
	s := open(t, t.TempDir(), b)
	if err := s.Create("Bugs"); err != nil {
		t.Fatal(err)
	}
	if got := b.CurrentSeq(); got != 1 {
		t.Fatalf("seq after create = %d, want 1", got)
	}
	if err := s.Create("bugs"); err == nil {
		t.Fatal("duplicate accepted")
	}
	if got := b.CurrentSeq(); got != 1 {
		t.Fatalf("seq after refusal = %d, want 1", got)
	}
	if err := s.Hold("p:a"); err != nil {
		t.Fatal(err)
	}
	if got := b.CurrentSeq(); got != 2 {
		t.Fatalf("seq after hold = %d, want 2", got)
	}
}
