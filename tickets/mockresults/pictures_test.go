package mockresults

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestPictures(t *testing.T) {
	root := t.TempDir()
	unit := func(epic string) PictureUnit {
		dir := filepath.Join(root, epic)
		return PictureUnit{
			TicketPath: filepath.Join(dir, "issues", "02-t.md"),
			File:       filepath.Join(dir, "mocks", "01.html"), State: "down", Width: "390",
		}
	}
	read := func(u PictureUnit, mock, build string) {
		t.Helper()
		got, err := ReadPictures(u)
		if err != nil || string(got.Mock) != mock || string(got.Build) != build {
			t.Fatalf("pictures = %q, %q, %v; want %q, %q", got.Mock, got.Build, err, mock, build)
		}
	}
	u := unit("demo")
	for _, p := range []Pictures{{[]byte("m1"), []byte("b1")}, {[]byte("m2"), []byte("b2")}} {
		if err := SavePictures(u, p); err != nil {
			t.Fatal(err)
		}
		read(u, string(p.Mock), string(p.Build))
	}
	if files, _ := filepath.Glob(filepath.Join(root, "demo", pictureDir, "*.png")); len(files) != 2 {
		t.Fatalf("files under the epic folder = %v, want the pair", files)
	}

	// Archiving renames the whole epic folder.
	if err := os.MkdirAll(filepath.Join(root, ".archive"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, "demo"), filepath.Join(root, ".archive", "demo-old")); err != nil {
		t.Fatal(err)
	}
	u = unit(filepath.Join(".archive", "demo-old"))
	read(u, "m2", "b2")

	for range 2 {
		if err := RemovePictures(u); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := ReadPictures(u); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("read after remove: %v", err)
	}
}
