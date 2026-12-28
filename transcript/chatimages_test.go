package transcript

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func imageUserLine(promptID, text string, nImages int) string {
	blocks := `{"type":"text","text":"` + text + `"}`
	for range nImages {
		blocks += `,{"type":"image","source":{"type":"base64","media_type":"image/png","data":"AAAA"}}`
	}
	return `{"type":"user","uuid":"u-` + promptID + `","promptId":"` + promptID + `","message":{"content":[` + blocks + `]}}`
}

func imageMetaLine(promptID string, paths ...string) string {
	var blocks []string
	for _, p := range paths {
		blocks = append(blocks, `{"type":"text","text":"[Image: source: `+p+`]"}`)
	}
	return `{"type":"user","isMeta":true,"promptId":"` + promptID + `","message":{"content":[` + strings.Join(blocks, ",") + `]}}`
}

func readLines(t *testing.T, dir string, lines ...string) []ChatMessage {
	t.Helper()
	msgs, err := ReadChatFrom(strings.NewReader(strings.Join(lines, "\n")+"\n"), dir)
	if err != nil {
		t.Fatal(err)
	}
	return msgs
}

func savedFile(t *testing.T, dir, name string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestReadChat_ImagesPairChipsWithSourcesInOrder(t *testing.T) {
	dir := t.TempDir()
	a := savedFile(t, dir, "img-1-aa11aa11.png")
	b := savedFile(t, dir, "img-2-bb22bb22.png")
	msgs := readLines(t, dir,
		imageUserLine("p1", "[Image #1] [Image #2] name the color", 2),
		imageMetaLine("p1", a, b),
	)
	if len(msgs) != 1 || msgs[0].Text != "name the color" || msgs[0].Role != ChatRolePerson {
		t.Fatalf("msgs = %+v", msgs)
	}
	if want := []ChatImage{{ID: "aa11aa11"}, {ID: "bb22bb22"}}; !reflect.DeepEqual(msgs[0].Images, want) {
		t.Fatalf("images = %+v, want %+v", msgs[0].Images, want)
	}
}

func TestSavedImageName_RoundTripsAndRejectsWhatTheFinderWould(t *testing.T) {
	n, id, ok := ParseSavedImageName(SavedImageName(3, "0a1b2c3d", ".png"))
	if !ok || n != 3 || id != "0a1b2c3d" {
		t.Errorf("round trip = %d %q %v", n, id, ok)
	}
	dir := t.TempDir()
	for _, name := range []string{"img-1-0A1B2C3D.png", "img-1-0a1b2c3d.PNG", "img-1-0a1b.png", ".sent-0a1b2c3d"} {
		if got := SavedImage(savedFile(t, dir, name), dir); !got.Placeholder {
			t.Errorf("%s shown as a saved image: %+v", name, got)
		}
	}
}

func TestReadChat_ImagesOnlyMessageIsKept(t *testing.T) {
	dir := t.TempDir()
	a := savedFile(t, dir, "img-1-aa11aa11.png")
	msgs := readLines(t, dir, imageUserLine("p1", "[Image #1]", 1), imageMetaLine("p1", a))
	if len(msgs) != 1 || msgs[0].Text != "" || len(msgs[0].Images) != 1 || msgs[0].Images[0].ID != "aa11aa11" {
		t.Fatalf("msgs = %+v", msgs)
	}
}

func TestReadChat_ImagePlaceholders(t *testing.T) {
	dir := t.TempDir()
	outside := savedFile(t, t.TempDir(), "img-1-aa11aa11.png")
	msgs := readLines(t, dir,
		imageUserLine("p1", "[Image #1] [Image #2] look", 2),
		imageMetaLine("p1", outside, filepath.Join(dir, "img-2-bb22bb22.png")),
	)
	if len(msgs) != 1 {
		t.Fatalf("msgs = %+v", msgs)
	}
	if want := []ChatImage{{Placeholder: true}, {Placeholder: true}}; !reflect.DeepEqual(msgs[0].Images, want) {
		t.Fatalf("images = %+v, want %+v", msgs[0].Images, want)
	}
}

func TestReadChat_ImageWithoutSourceLineIsPlaceholder(t *testing.T) {
	msgs := readLines(t, t.TempDir(), imageUserLine("p1", "[Image #1] hi", 1))
	if len(msgs) != 1 || !reflect.DeepEqual(msgs[0].Images, []ChatImage{{Placeholder: true}}) {
		t.Fatalf("msgs = %+v", msgs)
	}
}

func TestReadChat_PlainUserLineHasNoImages(t *testing.T) {
	msgs := readLines(t, t.TempDir(), `{"type":"user","uuid":"u1","message":{"content":"hello [Image #1]"}}`)
	if len(msgs) != 1 || msgs[0].Images != nil || msgs[0].Text != "hello [Image #1]" {
		t.Fatalf("msgs = %+v", msgs)
	}
}

func TestReadChat_ChipInMiddleLeavesSingleSpace(t *testing.T) {
	msgs := readLines(t, t.TempDir(), imageUserLine("p1", "look [Image #1] here", 1))
	if len(msgs) != 1 || msgs[0].Text != "look here" {
		t.Fatalf("msgs = %+v", msgs)
	}
}

func TestReadChat_LineOverTenMegabytesKeepsLaterLines(t *testing.T) {
	big := `{"type":"user","uuid":"u1","message":{"content":[{"type":"text","text":"big"},{"type":"image","source":{"data":"` +
		strings.Repeat("A", 11<<20) + `"}}]}}`
	msgs := readLines(t, t.TempDir(), big, `{"type":"assistant","uuid":"a1","message":{"content":[{"type":"text","text":"after"}]}}`)
	if len(msgs) != 2 || msgs[1].Text != "after" {
		t.Fatalf("got %d msgs: %+v", len(msgs), msgs)
	}
}

func TestReadChat_ImageBeforeCompactBoundaryKeepsItsImages(t *testing.T) {
	dir := t.TempDir()
	a := savedFile(t, dir, "img-1-aa11aa11.png")
	msgs := readLines(t, dir,
		imageUserLine("p1", "[Image #1] x", 1),
		imageMetaLine("p1", a),
		`{"type":"system","subtype":"`+compactBoundarySubtype+`","uuid":"c1"}`,
	)
	if len(msgs) != 2 || msgs[0].Images[0].ID != "aa11aa11" || msgs[1].Kind != ChatKindCompacted {
		t.Fatalf("msgs = %+v", msgs)
	}
}

func TestReadChat_FallbackServesTheImageFromTheConversation(t *testing.T) {
	dir := t.TempDir()
	saved := savedFile(t, dir, "img-1-aa11aa11.png")
	lines := []string{
		imageUserLine("p", "[Image #1] [Image #2] hi", 2),
		imageMetaLine("p", saved, filepath.Join(dir, "img-2-bb22bb22.png")),
	}
	all := strings.Join(lines, "\n") + "\n"
	msgs, err := ReadChatImages(strings.NewReader(all), Images{Dir: dir, Conversation: "c1"})
	if err != nil {
		t.Fatal(err)
	}
	images := msgs[0].Images
	if images[0] != SavedImage(saved, dir) {
		t.Errorf("saved copy = %+v, want it to win", images[0])
	}
	conversation, message, pos, ok := ParseConversationImageID(images[1].ID)
	if !ok || conversation != "c1" || images[1].Placeholder {
		t.Fatalf("gone copy = %+v, want a conversation image", images[1])
	}
	data, ok, err := ConversationImage(strings.NewReader(all), message, pos)
	if err != nil || !ok || !bytes.Equal(data, []byte{0, 0, 0}) {
		t.Errorf("ConversationImage = %v, %v, %v, want the line's bytes", data, ok, err)
	}
	if _, ok, _ := ConversationImage(strings.NewReader(all), message, 2); ok {
		t.Error("ConversationImage found an image past the last one")
	}
}
