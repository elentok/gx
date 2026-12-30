package promotecopy_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicwrite"
	"github.com/elentok/gx/tickets/promotecopy"
)

func inputs(name string) promotecopy.Copy {
	return promotecopy.Copy{
		Name: name, Body: "# idea\n\n## Notes\n\nmore", Findings: "found it",
		Workspace: "work", Unfinished: true,
	}
}

func listedNames(t *testing.T, project string) []string {
	t.Helper()
	names, err := promotecopy.List(project)
	if err != nil {
		t.Fatal(err)
	}
	return names
}

func TestSaveThenReadKeepsEveryInputAndItsOwnImages(t *testing.T) {
	project, src := t.TempDir(), t.TempDir()
	var images []string
	for _, name := range []string{"b.png", "a.png"} {
		p := filepath.Join(src, name)
		if err := os.WriteFile(p, []byte("bytes of "+name), 0o644); err != nil {
			t.Fatal(err)
		}
		images = append(images, p)
	}
	if err := promotecopy.Save(project, inputs("x"), images); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(src); err != nil {
		t.Fatal(err)
	}

	got, err := promotecopy.Read(project, "x")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Images) != 2 {
		t.Fatalf("images = %v, want 2", got.Images)
	}
	for i, name := range []string{"b.png", "a.png"} {
		raw, err := os.ReadFile(got.Images[i])
		if err != nil || string(raw) != "bytes of "+name {
			t.Errorf("image %d = %q, %v", i, raw, err)
		}
		if !strings.HasPrefix(got.Images[i], promotecopy.Dir(project, "x")) {
			t.Errorf("image %s is outside the copy", got.Images[i])
		}
	}
	got.Images = nil
	if want := inputs("x"); !reflect.DeepEqual(got, want) {
		t.Errorf("copy = %+v, want %+v", got, want)
	}
	if names := listedNames(t, project); !reflect.DeepEqual(names, []string{"x"}) {
		t.Errorf("listed = %v", names)
	}
	epics, err := tickets.Load(project)
	if err != nil || len(epics) != 0 {
		t.Errorf("epics = %v, %v, want none", epics, err)
	}
}

func TestSaveThenReadKeepsItsOwnFiles(t *testing.T) {
	store := t.TempDir()
	project, src := filepath.Join(store, "proj"), t.TempDir()
	// Two files with one name: their ids keep both.
	var files []epicwrite.AttachedFile
	for _, id := range []string{"aaaa", "bbbb"} {
		p := filepath.Join(src, id, "notes.txt")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("bytes of "+id), 0o644); err != nil {
			t.Fatal(err)
		}
		files = append(files, epicwrite.AttachedFile{ID: id, Src: p})
	}
	c := inputs("x")
	c.Files = files
	if err := promotecopy.Save(project, c, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(src); err != nil {
		t.Fatal(err)
	}

	got, err := promotecopy.Read(project, "x")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Files) != 2 {
		t.Fatalf("files = %v, want 2", got.Files)
	}
	for i, id := range []string{"aaaa", "bbbb"} {
		want := filepath.Join(promotecopy.Dir(project, "x"), ".attached-files", id, "notes.txt")
		if got.Files[i] != (epicwrite.AttachedFile{ID: id, Src: want}) {
			t.Errorf("file %d = %+v, want %s at %s", i, got.Files[i], id, want)
		}
		if raw, err := os.ReadFile(want); err != nil || string(raw) != "bytes of "+id {
			t.Errorf("file %d = %q, %v", i, raw, err)
		}
	}
}

func TestHalfWrittenCopyIsNotListedReadOrCounted(t *testing.T) {
	project := t.TempDir()
	if err := promotecopy.Save(project, inputs("ok"), nil); err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(promotecopy.Dir(project, "ok"))
	raw, err := os.ReadFile(filepath.Join(promotecopy.Dir(project, "ok"), "copy.json"))
	if err != nil {
		t.Fatal(err)
	}
	// A cut save leaves a temporary folder, whole or not.
	for path, content := range map[string][]byte{
		filepath.Join(root, ".tmp-cut", "copy.json"): raw,
		filepath.Join(root, "nofile", "images", "a"): []byte("a"),
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, content, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// A stray file is no copy, and must not stop the listing.
	if err := os.WriteFile(filepath.Join(root, "stray"), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	if names := listedNames(t, project); !reflect.DeepEqual(names, []string{"ok"}) {
		t.Errorf("listed = %v, want ok only", names)
	}
	for _, name := range []string{".tmp-cut", "nofile"} {
		if _, err := promotecopy.Read(project, name); err == nil {
			t.Errorf("Read(%s) succeeded", name)
		}
		if ok, err := promotecopy.Exists(project, name); ok || err != nil {
			t.Errorf("Exists(%s) = %v, %v", name, ok, err)
		}
		if why, err := promotecopy.Held(project, name, ""); why != "" || err != nil {
			t.Errorf("Held(%s) = %q, %v", name, why, err)
		}
	}
	if err := promotecopy.Save(project, inputs("nofile"), nil); err != nil {
		t.Errorf("save over the left folder: %v", err)
	}
}

func TestFailedSaveHoldsNothing(t *testing.T) {
	project := t.TempDir()
	err := promotecopy.Save(project, inputs("x"), []string{filepath.Join(project, "missing.png")})
	if err == nil {
		t.Fatal("want an error")
	}
	if ok, err := promotecopy.Exists(project, "x"); ok || err != nil {
		t.Errorf("Exists = %v, %v", ok, err)
	}
}

func TestSaveRefusesASecondCopyAndABadName(t *testing.T) {
	project := t.TempDir()
	if err := promotecopy.Save(project, inputs("x"), nil); err != nil {
		t.Fatal(err)
	}
	// "" as a copy name would make Remove and Save act on the whole root.
	for _, name := range []string{"x", "", ".hidden", "a/b"} {
		if err := promotecopy.Save(project, inputs(name), nil); err == nil {
			t.Errorf("Save(%q) succeeded", name)
		}
	}
}

func TestHeldCoversBothNamesUntilRemoved(t *testing.T) {
	project := t.TempDir()
	if err := promotecopy.Save(project, inputs("x"), nil); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"x", "x-design"} {
		why, err := promotecopy.Held(project, name, "")
		if err != nil || !strings.Contains(why, `promote of "x" is unfinished`) || !strings.Contains(why, promotecopy.Dir(project, "x")) {
			t.Errorf("Held(%s) = %q, %v", name, why, err)
		}
		if why, err := promotecopy.Held(project, name, "x"); why != "" || err != nil {
			t.Errorf("Held(%s) leaving x out = %q, %v", name, why, err)
		}
	}
	if ok, _ := promotecopy.Exists(project, "x-design"); ok {
		t.Error("Exists(x-design) = true, want an exact match only")
	}

	if err := promotecopy.Remove(project, "x"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"x", "x-design"} {
		if why, err := promotecopy.Held(project, name, ""); why != "" || err != nil {
			t.Errorf("Held(%s) after remove = %q, %v", name, why, err)
		}
	}
	if err := promotecopy.Remove(project, "x"); err != nil {
		t.Errorf("second remove: %v", err)
	}
}
