package workspaces

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/elentok/gx/server/broker"
	"github.com/elentok/gx/server/designs/drafts"
)

func starredKeys(s *Store) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.st.Starred)
}

func TestStar_PersistsAndIsIdempotentAndPublishesOnlyRealChanges(t *testing.T) {
	dir := t.TempDir()
	b := broker.New(0)
	d := fakeDesigns{designs: map[string]bool{"p:nav": true}, drafts: map[string]bool{"d1": true}}
	s, err := Open(dir, b, func() Directory { return d })
	if err != nil {
		t.Fatal(err)
	}
	key := drafts.MemberKey("d1")
	for range 2 {
		if err := s.Star(key); err != nil {
			t.Fatal(err)
		}
	}
	if got := b.CurrentSeq(); got != 1 {
		t.Fatalf("seq after star twice = %d, want 1", got)
	}
	if err := s.Unstar("never-starred"); err != nil {
		t.Fatal(err)
	}
	if got := b.CurrentSeq(); got != 1 {
		t.Fatalf("seq after no-op unstar = %d, want 1", got)
	}
	r, err := Open(dir, broker.New(0), func() Directory { return d })
	if err != nil {
		t.Fatal(err)
	}
	if got := starredKeys(r); !slices.Equal(got, []string{key}) {
		t.Fatalf("starred after reopen = %v", got)
	}
	if err := r.Unstar(key); err != nil {
		t.Fatal(err)
	}
	if got := starredKeys(r); len(got) != 0 {
		t.Fatalf("starred after unstar = %v", got)
	}
}

func TestStar_OldFileLoadsAsNothingStarred(t *testing.T) {
	dir := t.TempDir()
	old := `{"order":["Default workspace"],"members":{},"held":["p:a"]}`
	if err := os.WriteFile(filepath.Join(dir, fileName), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	s := open(t, dir, broker.New(0))
	if got := starredKeys(s); len(got) != 0 {
		t.Fatalf("starred = %v, want none", got)
	}
}

func TestStar_RefusesWhatJoinableRefusesWithItsOwnReason(t *testing.T) {
	b := broker.New(0)
	s := open(t, t.TempDir(), b)
	for _, key := range []string{"", "  "} {
		if err := s.Star(key); !errors.Is(err, ReasonBlankKey) {
			t.Errorf("Star(%q) = %v, want %v", key, err, ReasonBlankKey)
		}
	}
	if err := s.Star(drafts.MemberKey("nope")); !errors.Is(err, ReasonUnknownKey) {
		t.Errorf("unknown draft = %v, want %v", err, ReasonUnknownKey)
	}
	if got := starredKeys(s); len(got) != 0 || b.CurrentSeq() != 0 {
		t.Errorf("refusals stored %v, seq %d", got, b.CurrentSeq())
	}
}

func TestStar_AndHoldAreIndependent(t *testing.T) {
	d := fakeDesigns{drafts: map[string]bool{"d1": true}}
	s, err := Open(t.TempDir(), broker.New(0), func() Directory { return d })
	if err != nil {
		t.Fatal(err)
	}
	key := drafts.MemberKey("d1")
	if err := s.Hold(key); err != nil {
		t.Fatal(err)
	}
	if err := s.Star(key); err != nil {
		t.Fatal(err)
	}
	if err := s.Unhold(key); err != nil {
		t.Fatal(err)
	}
	if got := starredKeys(s); !slices.Equal(got, []string{key}) {
		t.Fatalf("starred after unhold = %v", got)
	}
	if err := s.Hold(key); err != nil {
		t.Fatal(err)
	}
	if err := s.Unstar(key); err != nil {
		t.Fatal(err)
	}
	if !s.IsHeld(key) {
		t.Fatal("unstar cleared the hold")
	}
}

func TestClearStar_DropsOneKeyAndIgnoresAbsentOnes(t *testing.T) {
	d := fakeDesigns{drafts: map[string]bool{"a": true, "b": true}}
	b := broker.New(0)
	s, err := Open(t.TempDir(), b, func() Directory { return d })
	if err != nil {
		t.Fatal(err)
	}
	a, bk := drafts.MemberKey("a"), drafts.MemberKey("b")
	for _, k := range []string{a, bk} {
		if err := s.Star(k); err != nil {
			t.Fatal(err)
		}
	}
	seq := b.CurrentSeq()
	if err := s.ClearStar("gone"); err != nil || b.CurrentSeq() != seq {
		t.Fatalf("absent key: err %v, seq %d want %d", err, b.CurrentSeq(), seq)
	}
	if err := s.ClearStar(a); err != nil {
		t.Fatal(err)
	}
	if got := starredKeys(s); !slices.Equal(got, []string{bk}) || b.CurrentSeq() != seq+1 {
		t.Fatalf("starred = %v, seq %d", got, b.CurrentSeq())
	}
}

func TestStar_IsStarredReadsTheStoredMark(t *testing.T) {
	d := fakeDesigns{designs: map[string]bool{"p:nav": true}, drafts: map[string]bool{"d1": true}}
	s, err := Open(t.TempDir(), broker.New(0), func() Directory { return d })
	if err != nil {
		t.Fatal(err)
	}
	if s.IsStarred(drafts.MemberKey("d1")) {
		t.Fatal("nothing is Starred yet")
	}
	if err := s.Star(drafts.MemberKey("d1")); err != nil {
		t.Fatal(err)
	}
	if !s.IsStarred(drafts.MemberKey("d1")) || s.IsStarred("p:nav") {
		t.Fatal("IsStarred wrong after Star")
	}
}
