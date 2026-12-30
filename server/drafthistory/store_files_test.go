package drafthistory

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/server/imagestore"
)

// attached saves a file as an upload does and returns its path.
func attached(t *testing.T, name, content string) string {
	t.Helper()
	folder := filepath.Join(t.TempDir(), imagestore.FilesDir)
	res, err := imagestore.SaveFile(folder, name, []byte(content))
	if err != nil || res.Refused {
		t.Fatalf("save file: %+v %v", res, err)
	}
	p, ok := imagestore.FindFile(folder, res.ID)
	if !ok {
		t.Fatal("saved file not found")
	}
	return p
}

func newest(t *testing.T, s *Store) (Item, Picked) {
	t.Helper()
	items, err := s.List(Sent)
	if err != nil || len(items) == 0 {
		t.Fatalf("list = %v %v", items, err)
	}
	p, err := s.Load(Sent, items[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	return items[0], p
}

func restoreInto(t *testing.T, s *Store, p Picked, dir string) Restored {
	t.Helper()
	res, err := s.Restore(Sent, p, Entry{}, dir, nil, func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestRestore_AFileComesBackWithItsNameAndBytes(t *testing.T) {
	t.Parallel()
	s := newStore(t, 0)
	src := attached(t, "notes.txt", "some notes")
	mustSave(t, s, Sent, Entry{Text: "t"}, pngFile(t, 3), src)
	if err := os.RemoveAll(filepath.Dir(src)); err != nil {
		t.Fatal(err)
	}
	item, p := newest(t, s)
	if item.ImageCount != 2 || !item.HasFile {
		t.Errorf("row = %+v, want 2 attachments and a file", item)
	}

	dir := t.TempDir()
	res := restoreInto(t, s, p, dir)

	if len(res.Images) != 2 || res.Missing != 0 {
		t.Fatalf("restore = %+v, want 2 attachments", res)
	}
	if _, ok := imagestore.Find(filepath.Join(dir, imagestore.ImagesDir), res.Images[0]); !ok {
		t.Errorf("first id %s is not an image of the page", res.Images[0])
	}
	got, ok := imagestore.FindFile(filepath.Join(dir, imagestore.FilesDir), res.Images[1])
	if !ok {
		t.Fatalf("second id %s is not a file of the page", res.Images[1])
	}
	b, err := os.ReadFile(got)
	if err != nil || filepath.Base(got) != "notes.txt" || string(b) != "some notes" {
		t.Errorf("file = %s %q %v", got, b, err)
	}
}

func TestSave_AFileRepeatsOnlyWithTheSameNameAndBytes(t *testing.T) {
	t.Parallel()
	for name, capBytes := range map[string]int64{"kept": 0, "over the cap": 4} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newStore(t, capBytes)
			mustSave(t, s, Sent, Entry{Text: "t"}, attached(t, "a.txt", "same bytes"))
			if item, p := newest(t, s); item.ImagesDropped != (capBytes > 0) || !item.HasFile || len(p.Paths) != item.ImageCount {
				t.Errorf("row = %+v paths = %v", item, p.Paths)
			}
			if r := mustSave(t, s, Sent, Entry{Text: "t"}, attached(t, "a.txt", "same bytes")); r != SkippedRepeat {
				t.Errorf("same file: got %v", r)
			}
			if r := mustSave(t, s, Sent, Entry{Text: "t"}, attached(t, "b.txt", "same bytes")); r != Saved {
				t.Errorf("other name: got %v", r)
			}
		})
	}
}

func TestMissingNotice_SaysFilesWhenTheEntryHeldAFile(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		withFile bool
		lose     int
		want     string
	}{
		"deleted file":                {withFile: true, lose: 1, want: "1 files missing"},
		"deleted image beside a file": {withFile: true, lose: 0, want: "1 files missing"},
		"deleted image, no file":      {withFile: false, lose: 0, want: "1 images missing"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newStore(t, 0)
			second := pngFile(t, 4)
			if c.withFile {
				second = attached(t, "a.txt", "x")
			}
			mustSave(t, s, Sent, Entry{Text: "t"}, pngFile(t, 3), second)
			_, p := newest(t, s)
			if err := os.Remove(p.Paths[c.lose]); err != nil {
				t.Fatal(err)
			}

			res := restoreInto(t, s, p, t.TempDir())

			if got := MissingNotice(p.Entry, res.Missing); got != c.want {
				t.Errorf("notice = %q, want %q", got, c.want)
			}
		})
	}
}
