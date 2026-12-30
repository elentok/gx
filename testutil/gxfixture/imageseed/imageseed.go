// Package imageseed seeds the images of a fixture: map images, drafts and the
// chat lines of a pasted image. It sits in a package of its own because
// testutil/gxfixture is at its size limit.
package imageseed

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/server/designs/drafts"
	"github.com/elentok/gx/server/imagestore"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/transcript"
)

// PNGBase64 is a 1x1 PNG.
const PNGBase64 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR4nGP4z8DwHwAFAAH/iZk9HQAAAABJRU5ErkJggg=="

// EpicImages saves n PNGs into a map's images folder; none makes no folder.
func EpicImages(dir string, n int) error {
	if n == 0 {
		return nil
	}
	png, err := base64.StdEncoding.DecodeString(PNGBase64)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for i := 1; i <= n; i++ {
		if err := os.WriteFile(filepath.Join(dir, transcript.SavedImageName(i, fmt.Sprintf("%08x", i), ".png")), png, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// Drafts stores the drafts with the real draft store, so the server reads them
// as it reads a draft a person saved.
func Drafts(stateDir string, list []spec.Draft) error {
	png, err := base64.StdEncoding.DecodeString(PNGBase64)
	if err != nil {
		return err
	}
	store := drafts.New(stateDir)
	for _, d := range list {
		if d.AfterStart {
			continue
		}
		saved, err := store.Create(d.Project, d.Slug, d.Idea)
		if err != nil {
			return err
		}
		for range d.Images {
			if res, err := store.AddImage(saved.ID, png); err != nil || res.Refused {
				return fmt.Errorf("draft %q: image: %v %+v", saved.Label, err, res)
			}
		}
	}
	return nil
}

// Message is one user message of the seeded chat: its text, how many saved
// images it carries, and whether its source path lies outside the session folder.
type Message struct {
	Text    string
	Images  int
	Outside bool
	// Tall saves the images as TallPNG instead of the 1x1 PNG.
	Tall bool
	// Failed is how many of the last images are never written: the chat then
	// shows a placeholder, the nearest server state to a failed upload.
	Failed int
	// Files sends server.log and design.pdf with the message (see AttachFiles).
	Files bool
}

// Sets are the named image chats a SessionSpec.ImageSet picks.
var Sets = map[string][]Message{
	// ChatImages is a chat of several image messages, one of them from outside
	// the session folder.
	ChatImages: chatImages(false),
	// ChatImagesFiles is ChatImages with files on each message that has images.
	ChatImagesFiles: chatImages(true),
	// ComposerThree is one message of three images, the last one gone.
	ComposerThree: {{Text: "three images", Images: 3, Failed: 1}},
	// ComposerTall is one message with one tall image.
	ComposerTall: {{Text: "a tall image", Images: 1, Tall: true}},
}

func chatImages(files bool) []Message {
	return []Message{
		{Text: "look at these", Images: 3, Files: files},
		{Images: 2, Files: files},
		{Text: "no image here"},
		{Text: "moved away", Images: 1, Outside: true, Files: files},
		{Text: "the whole set", Images: 10, Files: files},
	}
}

// Names of Sets.
const (
	ChatImages      = "chat-images"
	ChatImagesFiles = "chat-images-files"
	ComposerThree   = "composer-three"
	ComposerTall    = "composer-tall"
)

// AttachFiles saves the files of the n-th message into the session folder and
// returns m with the block naming them after its text, as gx sends it.
func AttachFiles(sessionDir string, n int, m Message) (Message, error) {
	if !m.Files {
		return m, nil
	}
	paths, err := saveFiles(sessionDir, fileID(n*100+1), fileID(n*100+2))
	if err != nil {
		return m, err
	}
	lines := append([]string{transcript.AttachedFilesHeader}, paths...)
	m.Text = strings.TrimPrefix(m.Text+"\n\n"+strings.Join(lines, "\n"), "\n\n")
	return m, nil
}

func fileID(n int) string { return fmt.Sprintf("%08x", n) }

// saveFiles saves server.log and design.pdf under the two ids and returns their paths.
func saveFiles(sessionDir, logID, pdfID string) ([]string, error) {
	var paths []string
	for _, f := range []struct {
		id, name string
		size     int
	}{{logID, "server.log", 48 << 10}, {pdfID, "design.pdf", 1258291}} {
		dir := filepath.Join(sessionDir, transcript.FilesDirName, f.id)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
		path := filepath.Join(dir, f.name)
		if err := os.WriteFile(path, make([]byte, f.size), 0o644); err != nil {
			return nil, err
		}
		paths = append(paths, path)
	}
	return paths, nil
}

// Queue saves two images and two files into the session folder for next to hold.
func Queue(sessionDir string, next *wire.NextPrompt) error {
	png, err := base64.StdEncoding.DecodeString(PNGBase64)
	if err != nil {
		return err
	}
	folder := filepath.Join(sessionDir, imagestore.ImagesDir)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	// Numbered and named apart from the chat messages' images.
	images := []string{fileID(0xa001), fileID(0xa002)}
	for i, id := range images {
		if err := os.WriteFile(filepath.Join(folder, transcript.SavedImageName(100+i, id, ".png")), png, 0o644); err != nil {
			return err
		}
	}
	files := []string{fileID(0xa003), fileID(0xa004)}
	if _, err := saveFiles(sessionDir, files[0], files[1]); err != nil {
		return err
	}
	next.Images = append(images, files...)
	next.Files = imagestore.PromptFiles(sessionDir, files)
	return nil
}

// TallWidth and TallHeight size TallPNG: the height is over twice the width, and the width is wider than any
// test window, so the viewer's Fit (the width) differs from 100%.
const (
	TallWidth  = 1600
	TallHeight = 4800
)

// TallPNG is a solid PNG TallWidth by TallHeight pixels.
func TallPNG() ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, TallWidth, TallHeight))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = 0x40, 0x80, 0xc0, 0xff
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// chips is "[Image #1] [Image #2] ..." followed by the text.
func chips(m Message) string {
	parts := make([]string, 0, m.Images+1)
	for i := 1; i <= m.Images; i++ {
		parts = append(parts, fmt.Sprintf("[Image #%d]", i))
	}
	if m.Text != "" {
		parts = append(parts, m.Text)
	}
	return strings.Join(parts, " ")
}

// ClaudeLines is the person line, then the isMeta line naming the saved files,
// as Claude writes a pasted image.
func ClaudeLines(n int, m Message, paths []string) []string {
	promptID := fmt.Sprintf("img-prompt-%d", n)
	blocks := []string{fmt.Sprintf(`{"type":"text","text":%q}`, chips(m))}
	var sources []string
	for _, p := range paths {
		blocks = append(blocks, `{"type":"image","source":{"type":"base64","media_type":"image/png","data":"`+PNGBase64+`"}}`)
		sources = append(sources, fmt.Sprintf(`{"type":"text","text":%q}`, "[Image: source: "+p+"]"))
	}
	lines := []string{fmt.Sprintf(`{"type":"user","uuid":"u-%s","promptId":%q,"timestamp":"2026-01-01T10:00:%02dZ","message":{"content":[%s]}}`,
		promptID, promptID, n, strings.Join(blocks, ","))}
	if len(paths) > 0 {
		lines = append(lines, fmt.Sprintf(`{"type":"user","isMeta":true,"promptId":%q,"message":{"content":[%s]}}`, promptID, strings.Join(sources, ",")))
	}
	return lines
}

// CodexLine is one user response_item, each image wrapped as Codex does.
func CodexLine(m Message, paths []string) string {
	var parts []string
	for i, p := range paths {
		parts = append(parts,
			fmt.Sprintf(`{"type":"input_text","text":%q}`, fmt.Sprintf(`<image name=[Image #%d] path="%s">`, i+1, p)),
			`{"type":"input_image","image_url":"data:image/png;base64,`+PNGBase64+`"}`,
			`{"type":"input_text","text":"</image>"}`)
	}
	if m.Text != "" {
		parts = append(parts, fmt.Sprintf(`{"type":"input_text","text":%q}`, m.Text))
	}
	return fmt.Sprintf(`{"timestamp":"2026-01-01T10:00:00Z","type":"response_item","payload":{"type":"message","role":"user","content":[%s]}}`, strings.Join(parts, ","))
}
