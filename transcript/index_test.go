package transcript

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func indexHome(t *testing.T, files ...string) string {
	t.Helper()
	home := t.TempDir()
	for _, f := range files {
		path := filepath.Join(home, ".claude", "projects", f)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

func TestIndex_MatchesFindByIDAndListsOnce(t *testing.T) {
	home := indexHome(t, "b/one.jsonl", "b/two.jsonl", "a/two.jsonl", "a/notes.txt", "stray.jsonl")
	projects := filepath.Join(home, ".claude", "projects")
	if err := os.Symlink(filepath.Join(projects, "b"), filepath.Join(projects, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(projects, "stray.jsonl"), filepath.Join(projects, "filelink")); err != nil {
		t.Fatal(err)
	}

	x := NewIndex(home)
	lists := 0
	x.list = func(dir string) ([]os.DirEntry, error) {
		lists++
		return os.ReadDir(dir)
	}
	listsAfterFirst := 0
	for i, id := range []string{"none", "one", "two", "stray", "one"} {
		want, err := FindByID(home, id)
		if err != nil {
			t.Fatal(err)
		}
		got, err := x.Find(id)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("Find(%q) = %v, %v; FindByID = %v", id, got, err, want)
		}
		if i == 0 {
			listsAfterFirst = lists
		}
	}
	if listsAfterFirst == 0 || lists != listsAfterFirst {
		t.Errorf("listings = %d after one id, %d after five; want one pass", listsAfterFirst, lists)
	}
}

func TestIndex_MissingProjectsDirMatchesNothing(t *testing.T) {
	got, err := NewIndex(t.TempDir()).Find("one")
	if err != nil || got != nil {
		t.Errorf("Find = %v, %v; want no matches", got, err)
	}
}

func TestIndex_ReturnsListingError(t *testing.T) {
	home := indexHome(t, "a/one.jsonl")
	for name, failing := range map[string]string{
		"projects dir":   filepath.Join(home, ".claude", "projects"),
		"project folder": filepath.Join(home, ".claude", "projects", "a"),
	} {
		t.Run(name, func(t *testing.T) {
			x := NewIndex(home)
			x.list = func(dir string) ([]os.DirEntry, error) {
				if dir == failing {
					return nil, fs.ErrPermission
				}
				return os.ReadDir(dir)
			}
			// The second call proves a failed listing never turns into "not found".
			for range 2 {
				if _, err := x.Find("one"); !errors.Is(err, fs.ErrPermission) {
					t.Errorf("Find error = %v, want %v", err, fs.ErrPermission)
				}
			}
		})
	}
}
