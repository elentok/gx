package codexsession

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/elentok/gx/transcript"
)

func imageUserLine(t *testing.T, items ...map[string]string) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{
		"type":    "response_item",
		"payload": map[string]any{"type": "message", "role": "user", "content": items},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func imageWrapped(path, data string, n int) []map[string]string {
	chip := "[Image #" + string(rune('0'+n)) + "]"
	return []map[string]string{
		{"type": "input_text", "text": `<image name=` + chip + ` path="` + path + `">`},
		{"type": "input_image", "image_url": data},
		{"type": "input_text", "text": "</image>"},
	}
}

func text(s string) map[string]string { return map[string]string{"type": "input_text", "text": s} }

func savedPNG(t *testing.T, dir, name string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func readImages(t *testing.T, dir string, lines ...string) []transcript.ChatMessage {
	t.Helper()
	chat, err := ReadChat(strings.NewReader(strings.Join(lines, "\n")+"\n"), dir)
	if err != nil {
		t.Fatal(err)
	}
	return chat.Messages
}

func TestReadChat_ImageWrappersBecomeImages(t *testing.T) {
	dir := t.TempDir()
	a := savedPNG(t, dir, "img-1-aa110000.png")
	b := savedPNG(t, dir, "img-2-bb220000.png")
	items := append(imageWrapped(a, "data:image/png;base64,AAAA", 1), imageWrapped(b, "data:image/png;base64,BBBB", 2)...)
	items = append(items, text("[Image #1] [Image #2] what are these"))

	msgs := readImages(t, dir, imageUserLine(t, items...))

	if len(msgs) != 1 {
		t.Fatalf("messages = %d, want 1", len(msgs))
	}
	if msgs[0].Text != "what are these" {
		t.Errorf("text = %q", msgs[0].Text)
	}
	want := []transcript.ChatImage{{ID: "aa110000"}, {ID: "bb220000"}}
	if !reflect.DeepEqual(msgs[0].Images, want) {
		t.Errorf("images = %+v, want %+v", msgs[0].Images, want)
	}
}

func TestReadChat_InlineImagesMatchSavedBytes(t *testing.T) {
	dir := t.TempDir()
	savedPNG(t, dir, "img-1-aa110000.png")
	if err := os.WriteFile(filepath.Join(dir, "img-2-bb220000.png"), []byte("gif"), 0o644); err != nil {
		t.Fatal(err)
	}
	inline := func(data string) map[string]string {
		return map[string]string{"type": "input_image", "image_url": "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte(data))}
	}

	msgs := readImages(t, dir, imageUserLine(t, inline("gif"), inline("png"), inline("out"), inline("gif"), text("what are these")))

	want := []transcript.ChatImage{{ID: "bb220000"}, {ID: "aa110000"}, {Placeholder: true}, {ID: "bb220000"}}
	if len(msgs) != 1 || msgs[0].Text != "what are these" || !reflect.DeepEqual(msgs[0].Images, want) {
		t.Fatalf("messages = %+v, want one prompt with images %+v", msgs, want)
	}
}

func TestReadChat_ImagesOnlyMessageIsKept(t *testing.T) {
	dir := t.TempDir()
	a := savedPNG(t, dir, "img-1-aa110000.png")

	msgs := readImages(t, dir, imageUserLine(t, imageWrapped(a, "data:x", 1)...))

	if len(msgs) != 1 || msgs[0].Text != "" || len(msgs[0].Images) != 1 || msgs[0].Role != transcript.ChatRolePerson {
		t.Fatalf("msgs = %+v", msgs)
	}
}

func TestReadChat_OutsideFolderAndMissingFileArePlaceholders(t *testing.T) {
	dir := t.TempDir()
	outside := savedPNG(t, t.TempDir(), "img-1-aa110000.png")
	items := append(imageWrapped(outside, "data:x", 1), imageWrapped(filepath.Join(dir, "img-2-bb220000.png"), "data:x", 2)...)

	msgs := readImages(t, dir, imageUserLine(t, items...))

	want := []transcript.ChatImage{{Placeholder: true}, {Placeholder: true}}
	if len(msgs) != 1 || !reflect.DeepEqual(msgs[0].Images, want) {
		t.Fatalf("msgs = %+v", msgs)
	}
}

func TestReadChat_LineOverTenMBDoesNotBreakTheRead(t *testing.T) {
	dir := t.TempDir()
	a := savedPNG(t, dir, "img-1-aa110000.png")
	big := imageUserLine(t, append(imageWrapped(a, strings.Repeat("A", 11<<20), 1), text("[Image #1] look"))...)

	msgs := readImages(t, dir, big, imageUserLine(t, text("and then")))

	if len(msgs) != 2 || msgs[0].Text != "look" || msgs[1].Text != "and then" {
		t.Fatalf("msgs = %+v", msgs)
	}
}

func TestReadChat_TypedChipWithoutImagesIsKept(t *testing.T) {
	msgs := readImages(t, t.TempDir(), imageUserLine(t, text("fix [Image #1] please")))

	if len(msgs) != 1 || msgs[0].Text != "fix [Image #1] please" {
		t.Fatalf("msgs = %+v", msgs)
	}
}

func TestReadChat_ChipInMiddleLeavesSingleSpace(t *testing.T) {
	dir := t.TempDir()
	a := savedPNG(t, dir, "img-1-aa110000.png")

	msgs := readImages(t, dir, imageUserLine(t, append(imageWrapped(a, "data:x", 1), text("look [Image #1] here"))...))

	if len(msgs) != 1 || msgs[0].Text != "look here" {
		t.Fatalf("msgs = %+v", msgs)
	}
}

func TestReadChat_CompactionThenImageMessageAndInjectedStaysHidden(t *testing.T) {
	dir := t.TempDir()
	a := savedPNG(t, dir, "img-1-aa110000.png")
	lines := []string{
		imageUserLine(t, text("# AGENTS.md instructions for /x")),
		`{"type":"compacted","payload":{}}`,
		imageUserLine(t, append(imageWrapped(a, "data:x", 1), text("[Image #1] hi"))...),
	}

	msgs := readImages(t, dir, lines...)

	if len(msgs) != 2 || msgs[0].Kind != transcript.ChatKindCompacted || msgs[1].Text != "hi" || len(msgs[1].Images) != 1 {
		t.Fatalf("msgs = %+v", msgs)
	}
}

func TestReadChat_FallbackServesTheImageFromTheRollout(t *testing.T) {
	const data = "data:image/png;base64,cG5n"
	items := append(imageWrapped("/gone/img-1-aa110000.png", data, 1), map[string]string{"type": "input_image", "image_url": data})
	line := imageUserLine(t, items...) + "\n"
	// A removed chat has no images folder.
	chat, err := ReadChatImages(strings.NewReader(line), transcript.Images{Conversation: "c1"})
	if err != nil {
		t.Fatal(err)
	}
	images := chat.Messages[0].Images
	if len(images) != 2 {
		t.Fatalf("images = %+v, want 2", images)
	}
	for i, image := range images {
		conversation, message, pos, ok := transcript.ParseConversationImageID(image.ID)
		if !ok || conversation != "c1" || pos != i || image.Placeholder {
			t.Fatalf("image %d = %+v, want a conversation image", i, image)
		}
		got, ok, err := ConversationImage(strings.NewReader(line), message, pos)
		if err != nil || !ok || string(got) != "png" {
			t.Errorf("ConversationImage(%d) = %q, %v, %v, want the line's bytes", i, got, ok, err)
		}
	}
}

func TestReadChat_AttachedFiles(t *testing.T) {
	root := t.TempDir()
	images := filepath.Join(root, "images")
	files := filepath.Join(root, transcript.FilesDirName)
	folder := filepath.Join(files, "aaaa0001")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	log := savedPNG(t, folder, "a.log")
	gone := filepath.Join(files, "aaaa0002", "gone.txt")
	size := int64(len("png"))
	both := []transcript.ChatFile{{ID: "aaaa0001", Name: "a.log", Size: &size}, {ID: "aaaa0002", Name: "gone.txt"}}
	block := transcript.AttachedFilesHeader + "\n" + log + "\n" + gone
	outside := transcript.AttachedFilesHeader + "\n/etc/hosts"
	long := strings.Repeat("long line\n", 200) + "end"

	for _, c := range []struct {
		name, content, want string
		files               []transcript.ChatFile
	}{
		{name: "missing file keeps its name", content: "look\n\n" + block, want: "look", files: both},
		{name: "path outside the folder", content: "look\n\n" + outside, want: "look\n\n" + outside},
		{name: "long prompt", content: long + "\n\n" + block, want: long, files: both},
		{name: "skill with a block", content: "$gx-go " + block, want: "$gx-go", files: both},
	} {
		t.Run(c.name, func(t *testing.T) {
			msgs := readImages(t, images, imageUserLine(t, text(c.content)))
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
