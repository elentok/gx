package harness

import (
	"errors"
	"testing"
)

func TestPathMemo_ScansEachProgramAndPathOnce(t *testing.T) {
	t.Parallel()
	calls := 0
	look := func(p string) (string, error) {
		calls++
		if p == "gone" {
			return "", errors.New("not found")
		}
		return "/bin/" + p, nil
	}
	m := NewPathMemo()
	for range 5 {
		if m.missing("claude", "", look) || !m.missing("gone", "", look) {
			t.Fatal("wrong answer")
		}
	}
	if calls != 2 {
		t.Errorf("lookups = %d, want 2 (one per program)", calls)
	}
	m.missing("claude", "PATH=/x", look)
	if calls != 3 {
		t.Errorf("lookups = %d, want a project's own PATH to have its own entry", calls)
	}
}

func TestPathMemo_NilScansEveryTime(t *testing.T) {
	t.Parallel()
	calls := 0
	look := func(string) (string, error) { calls++; return "", nil }
	var m *PathMemo
	m.missing("a", "", look)
	m.missing("a", "", look)
	if calls != 2 {
		t.Errorf("lookups = %d, want 2", calls)
	}
}
