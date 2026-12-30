package imagestore

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/agentrunner/deliver"
	"github.com/elentok/gx/server/wire"
)

var (
	pngBytes  = append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 16)...)
	jpegBytes = append([]byte("\xff\xd8\xff\xe0"), make([]byte, 16)...)
	gifBytes  = append([]byte("GIF89a"), make([]byte, 16)...)
	webpBytes = append([]byte("RIFF\x10\x00\x00\x00WEBPVP8 "), make([]byte, 16)...)
)

func TestFindAttachment(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	image, err := SaveAttachment(dir, false, "", pngBytes)
	if err != nil || image.Refused {
		t.Fatalf("save image: %+v %v", image, err)
	}
	file, err := SaveAttachment(dir, true, "notes.txt", []byte("notes"))
	if err != nil || file.Refused {
		t.Fatalf("save file: %+v %v", file, err)
	}
	tests := []struct {
		name, id, path string
		isFile, ok     bool
	}{
		{"image", image.ID, filepath.Join(dir, ImagesDir, image.Name), false, true},
		{"file", file.ID, filepath.Join(dir, FilesDir, file.ID, "notes.txt"), true, true},
		{"unknown", "no-such-id", "", false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path, isFile, ok := FindAttachment(dir, tt.id)
			if path != tt.path || isFile != tt.isFile || ok != tt.ok {
				t.Fatalf("FindAttachment = %q, %v, %v; want %q, %v, %v", path, isFile, ok, tt.path, tt.isFile, tt.ok)
			}
		})
	}
}

func TestCheck(t *testing.T) {
	tests := []struct {
		name   string
		data   []byte
		ext    string
		reason string
	}{
		{"png", pngBytes, ".png", ""},
		{"jpeg", jpegBytes, ".jpg", ""},
		{"gif", gifBytes, ".gif", ""},
		{"webp", webpBytes, ".webp", ""},
		{"text", []byte("hello, not an image"), "", wire.ReasonImageTypeNotAllowed},
		{"too large", append(bytes.Clone(pngBytes), make([]byte, MaxBytes)...), "", wire.ReasonImageTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ext, res := Check(tt.data)
			if ext != tt.ext || res.Reason != tt.reason || res.Refused != (tt.reason != "") {
				t.Fatalf("Check = %q, %+v; want ext %q reason %q", ext, res, tt.ext, tt.reason)
			}
		})
	}
}

func TestCleanName_SavedPathLosesNothingWhenTyped(t *testing.T) {
	long := strings.Repeat("a", 250)
	hebrew := strings.Repeat("ש", 150) // 2 bytes each
	tests := []struct {
		name, in, want string
	}{
		{"slash keeps the base name", "../../etc/passwd", "passwd"},
		{"only a slash", "/", "_"},
		{"backslash", `a\b.txt`, "a_b.txt"},
		{"control characters", "a\tb\nc\x00d.txt", "a_b_c_d.txt"},
		{"invisible character", "a\u200bb.txt", "ab.txt"},
		{"joiner next to a space", "a \u200db.txt", "a b.txt"},
		{"joiner at the start", "\u200dab.txt", "ab.txt"},
		{"joiner at the end", "ab\u200d", "ab"},
		{"joiner inside a word", "می\u200cشود.txt", "می\u200cشود.txt"},
		{"invalid UTF-8", "a\xffb.txt", "ab.txt"},
		{"leading dots", "..env", "env"},
		{"dot exposed by a removed character", "\u200b.env", "env"},
		{"surrounding spaces", "  a.txt  ", "a.txt"},
		{"long name keeps the extension", long + ".pdf", long[:196] + ".pdf"},
		{"long name cut on a rune boundary", hebrew + ".pdf", strings.Repeat("ש", 98) + ".pdf"},
		{"long extension", "a." + long, "a." + long[:198]},
		{"empty", "", "file"},
		{"only dots", "..", "file"},
		{"non-English letters", "דוח שנתי é 日本.pdf", "דוח שנתי é 日本.pdf"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CleanName(tt.in)
			if got != tt.want {
				t.Fatalf("CleanName(%q) = %q, want %q", tt.in, got, tt.want)
			}
			path := filepath.Join(t.TempDir(), got)
			if _, dropped := deliver.Strip(path); dropped != 0 {
				t.Fatalf("deliver.Strip(%q) removed %d characters", path, dropped)
			}
		})
	}
}

func TestSaveFindRemoveFile(t *testing.T) {
	folder := filepath.Join(t.TempDir(), FilesDir)
	first, err := SaveFile(folder, "report.pdf", []byte("one"))
	if err != nil || first.Refused {
		t.Fatalf("first save = %+v, %v", first, err)
	}
	second, err := SaveFile(folder, "report.pdf", nil)
	if err != nil || second.Refused || second.ID == first.ID {
		t.Fatalf("second save = %+v, %v", second, err)
	}
	for _, saved := range []wire.SessionImageResult{first, second} {
		path, ok := FindFile(folder, saved.ID)
		if want := filepath.Join(folder, saved.ID, "report.pdf"); !ok || path != want || saved.Name != "report.pdf" {
			t.Fatalf("FindFile(%q) = %q, %v; saved %+v", saved.ID, path, ok, saved)
		}
	}
	if res, _ := SaveFile(folder, "big", make([]byte, MaxBytes+1)); res.Reason != wire.ReasonImageTooLarge {
		t.Fatalf("too large save = %+v", res)
	}
	for _, id := range []string{"..", "../files", "a/b", "", "deadbeef"} {
		if p, ok := FindFile(folder, id); ok {
			t.Fatalf("FindFile(%q) = %q, want nothing", id, p)
		}
	}
	if err := os.Symlink(filepath.Join(folder, first.ID), filepath.Join(folder, "0000000a")); err != nil {
		t.Fatal(err)
	}
	if p, ok := FindFile(folder, "0000000a"); ok {
		t.Fatalf("FindFile of a linked folder = %q, want nothing", p)
	}

	name, found, err := RemoveFile(folder, first.ID)
	if err != nil || !found || name != "report.pdf" {
		t.Fatalf("RemoveFile = %q, %v, %v", name, found, err)
	}
	if _, err := os.Stat(filepath.Join(folder, first.ID)); !os.IsNotExist(err) {
		t.Fatalf("folder still there: %v", err)
	}
	if _, found, _ := RemoveFile(folder, first.ID); found {
		t.Fatal("second RemoveFile found the file")
	}
}

func TestSaveFindRemove(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "images")
	first, err := Save(folder, pngBytes)
	if err != nil || first.Refused {
		t.Fatalf("first save = %+v, %v", first, err)
	}
	second, err := Save(folder, jpegBytes)
	if err != nil || second.Refused {
		t.Fatalf("second save = %+v, %v", second, err)
	}
	if want := "img-1-" + first.ID + ".png"; first.Name != want {
		t.Fatalf("first name = %q, want %q", first.Name, want)
	}
	if want := "img-2-" + second.ID + ".jpg"; second.Name != want {
		t.Fatalf("second name = %q, want %q", second.Name, want)
	}

	if _, res := Check(nil); !res.Refused {
		t.Fatal("empty body must be refused")
	}
	if res, _ := Save(folder, []byte("text")); !res.Refused || res.Reason != wire.ReasonImageTypeNotAllowed {
		t.Fatalf("text save = %+v", res)
	}

	path, ok := Find(folder, first.ID)
	if !ok || filepath.Base(path) != first.Name {
		t.Fatalf("Find = %q, %v", path, ok)
	}
	for _, id := range []string{"..", "../images", "a/b", "", "deadbeef"} {
		if p, ok := Find(folder, id); ok {
			t.Fatalf("Find(%q) = %q, want nothing", id, p)
		}
	}

	name, found, err := Remove(folder, first.ID)
	if err != nil || !found || name != first.Name {
		t.Fatalf("Remove = %q, %v, %v", name, found, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("file still there: %v", err)
	}
	if _, found, _ := Remove(folder, first.ID); found {
		t.Fatal("second Remove found the image")
	}
}
