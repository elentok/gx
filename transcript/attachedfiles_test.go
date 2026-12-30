package transcript

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// sessionDirs are a session's images folder and its sibling files folder.
func sessionDirs(t *testing.T) (images, files string) {
	t.Helper()
	root := t.TempDir()
	return filepath.Join(root, "images"), filepath.Join(root, FilesDirName)
}

func savedAttachment(t *testing.T, files, id, name string) string {
	t.Helper()
	dir := filepath.Join(files, id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return savedFile(t, dir, name)
}

func contentLine(t *testing.T, role, content string) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{"type": role, "uuid": "u1", "message": map[string]any{"content": content}})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestReadChat_AttachedFiles(t *testing.T) {
	images, files := sessionDirs(t)
	log := savedAttachment(t, files, "aaaa0001", "a.log")
	gone := filepath.Join(files, "aaaa0002", "gone.txt")
	size := int64(1)
	both := []ChatFile{{ID: "aaaa0001", Name: "a.log", Size: &size}, {ID: "aaaa0002", Name: "gone.txt"}}
	block := AttachedFilesHeader + "\n" + log + "\n" + gone
	outside := AttachedFilesHeader + "\n" + log + "\n/etc/hosts"
	command := func(name, args string) string {
		return "<command-name>" + name + "</command-name><command-args>" + args + "</command-args>"
	}
	wrapped := func(body string) string { return "<pasted_content>\n" + body + "\n</pasted_content>" }
	long := strings.Repeat("long line\n", 200) + "end"

	var ten []ChatFile
	tenBlock := AttachedFilesHeader
	for i := range 10 {
		id := "bbbb000" + strconv.Itoa(i)
		tenBlock += "\n" + savedAttachment(t, files, id, "f.txt")
		ten = append(ten, ChatFile{ID: id, Name: "f.txt", Size: &size})
	}

	for _, c := range []struct {
		name, role, content, want string
		files                     []ChatFile
	}{
		{name: "missing file keeps its name", content: "look\n\n" + block, want: "look", files: both},
		{name: "files only", content: block, files: both},
		{name: "path outside the folder", content: "look\n\n" + outside, want: "look\n\n" + outside},
		{name: "header after other text", content: "look " + block, want: "look " + block},
		{name: "wrapped long prompt", content: wrapped(long + "\n\n" + block), want: long, files: both},
		{name: "wrapped without a block", content: wrapped(long), want: long},
		{name: "command with only the block", content: command("/go", tenBlock), want: "/go", files: ten},
		{name: "command with text and a block", content: command("/go", "now\n\n"+block), want: "/go now", files: both},
		{name: "assistant quoting the block", role: "assistant", content: "see\n\n" + block, want: "see\n\n" + block},
	} {
		t.Run(c.name, func(t *testing.T) {
			role := c.role
			if role == "" {
				role = "user"
			}
			msgs := readLines(t, images, contentLine(t, role, c.content))
			if len(msgs) != 1 {
				t.Fatalf("messages = %+v", msgs)
			}
			if msgs[0].Text != c.want {
				t.Errorf("text = %q, want %q", msgs[0].Text, c.want)
			}
			if !reflect.DeepEqual(msgs[0].Files, c.files) {
				t.Errorf("files = %+v, want %+v", msgs[0].Files, c.files)
			}
		})
	}
}
