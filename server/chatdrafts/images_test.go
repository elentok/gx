package chatdrafts

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
)

var testPNG = append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 16)...)

func TestStore_AddAndRemoveImageKeepsTheRevision(t *testing.T) {
	t.Parallel()
	s := New(t.TempDir())
	d := newDraft(t, s, "brief")
	res, err := s.AddImage(d.ID, testPNG)
	if err != nil || res.Refused || res.ID == "" {
		t.Fatalf("add = %+v, %v", res, err)
	}
	got, _ := s.Get(d.ID)
	if len(got.Images) != 1 || got.Images[0] != res.ID || got.Revision != d.Revision {
		t.Fatalf("after add = %+v", got)
	}
	if rm, err := s.RemoveImage(d.ID, res.ID); err != nil || rm.Refused {
		t.Fatalf("remove = %+v, %v", rm, err)
	}
	got, _ = s.Get(d.ID)
	if len(got.Images) != 0 {
		t.Fatalf("after remove = %+v", got.Images)
	}
	if rm, _ := s.RemoveImage(d.ID, res.ID); rm.Reason != wire.ReasonImageNotFound {
		t.Fatalf("second remove = %+v", rm)
	}
}

func TestStore_AddImageToMissingDraftIsGone(t *testing.T) {
	t.Parallel()
	s := New(t.TempDir())
	if res, _ := s.AddImage("0123456789abcdef", testPNG); !res.Refused || res.Reason != "draft-gone" {
		t.Fatalf("add = %+v", res)
	}
}

func TestStore_AddImageStopsAtTheLimit(t *testing.T) {
	t.Parallel()
	s := New(t.TempDir())
	d := newDraft(t, s, "brief")
	for range wire.MaxPromptImages {
		if res, err := s.AddImage(d.ID, testPNG); err != nil || res.Refused {
			t.Fatalf("add = %+v, %v", res, err)
		}
	}
	if res, _ := s.AddImage(d.ID, testPNG); res.Reason != wire.ReasonImageTooMany {
		t.Fatalf("over the limit = %+v", res)
	}
}

func TestStore_DeleteRemovesTheImages(t *testing.T) {
	t.Parallel()
	s := New(t.TempDir())
	d := newDraft(t, s, "brief")
	if _, err := s.AddImage(d.ID, testPNG); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Delete(d.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.ImagesDir(d.ID)); !os.IsNotExist(err) {
		t.Fatalf("images folder survived Delete: %v", err)
	}
}

func TestStore_NamedFileIsKeptListedAndRemoved(t *testing.T) {
	t.Parallel()
	s := New(t.TempDir())
	d := newDraft(t, s, "brief")
	img, err := s.AddAttachment(d.ID, true, "shot.png", testPNG)
	if err != nil || img.Refused {
		t.Fatalf("add image = %+v, %v", img, err)
	}
	res, err := s.AddAttachment(d.ID, true, "notes.txt", []byte("hello"))
	if err != nil || res.Refused {
		t.Fatalf("add file = %+v, %v", res, err)
	}
	path := filepath.Join(s.dir(d.ID), "files", res.ID, "notes.txt")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("saved file: %v", err)
	}
	got, _ := s.Get(d.ID)
	size := int64(5)
	want := []wire.PromptFile{{ID: res.ID, Name: "notes.txt", Size: &size}}
	if !slices.Equal(got.Images, []string{img.ID, res.ID}) || !reflect.DeepEqual(got.Files, want) {
		t.Fatalf("draft = %+v", got)
	}
	if rm, err := s.RemoveImage(d.ID, res.ID); err != nil || rm.Refused || rm.Name != "notes.txt" {
		t.Fatalf("remove = %+v, %v", rm, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("removed file still on disk: %v", err)
	}
	got, _ = s.Get(d.ID)
	if !slices.Equal(got.Images, []string{img.ID}) || len(got.Files) != 0 {
		t.Fatalf("after remove = %+v", got)
	}
}

func TestStore_FilesCountTowardTheLimitAndDeleteRemovesThem(t *testing.T) {
	t.Parallel()
	s := New(t.TempDir())
	d := newDraft(t, s, "brief")
	for i := range wire.MaxPromptImages {
		data := testPNG
		if i%2 == 0 {
			data = []byte("hello")
		}
		if res, err := s.AddAttachment(d.ID, true, "a", data); err != nil || res.Refused {
			t.Fatalf("add %d = %+v, %v", i, res, err)
		}
	}
	if res, _ := s.AddAttachment(d.ID, true, "a", []byte("hello")); res.Reason != wire.ReasonImageTooMany {
		t.Fatalf("over the limit = %+v", res)
	}
	if _, err := s.Delete(d.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.dir(d.ID)); !os.IsNotExist(err) {
		t.Fatalf("draft folder survived Delete: %v", err)
	}
}

func TestStart_PassesTheDraftsImagesApartFromTheBrief(t *testing.T) {
	t.Parallel()
	r := newStartRig(t)
	d := r.draft(t, ops2Draft("the brief"))
	res, err := r.c.store.AddImage(d.ID, testPNG)
	if err != nil || res.Refused {
		t.Fatalf("add = %+v, %v", res, err)
	}
	if out, err := r.c.Start(d.ID); err != nil || out.Refused {
		t.Fatalf("start = %+v, %v", out, err)
	}
	req := r.reqs[0]
	if req.Prompt != "the brief" || len(req.ImagePaths) != 1 {
		t.Fatalf("prompt = %q, images = %v", req.Prompt, req.ImagePaths)
	}
	// The draft is gone by now, but the passed copy still exists.
	if _, err := os.Stat(req.ImagePaths[0]); err != nil {
		t.Fatalf("image %q: %v", req.ImagePaths[0], err)
	}
}

func TestStart_PassesTheDraftsFilesApartFromTheImages(t *testing.T) {
	t.Parallel()
	r := newStartRig(t)
	d := r.draft(t, ops2Draft("the brief"))
	for _, a := range []struct{ name, data string }{
		{"notes.txt", "one"}, {"shot.png", string(testPNG)}, {"notes.txt", "two"},
	} {
		if res, err := r.c.store.AddAttachment(d.ID, true, a.name, []byte(a.data)); err != nil || res.Refused {
			t.Fatalf("add = %+v, %v", res, err)
		}
	}
	if out, err := r.c.Start(d.ID); err != nil || out.Refused {
		t.Fatalf("start = %+v, %v", out, err)
	}
	req := r.reqs[0]
	if len(req.ImagePaths) != 1 || len(req.FilePaths) != 2 {
		t.Fatalf("images = %v, files = %v", req.ImagePaths, req.FilePaths)
	}
	// The draft is gone by now, but both equally named copies still exist.
	for i, want := range []string{"one", "two"} {
		got, err := os.ReadFile(req.FilePaths[i])
		if err != nil || string(got) != want || filepath.Base(req.FilePaths[i]) != "notes.txt" {
			t.Fatalf("file %q = %q, %v", req.FilePaths[i], got, err)
		}
	}
}

func ops2Draft(brief string) ops.ChatDraft { return ops.ChatDraft{Brief: brief} }
