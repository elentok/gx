package codexsession

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/transcript"
)

// inlineImage links an unwrapped Codex image to a byte-identical file saved
// by gx in this session. A rollout can also contain images attached outside gx.
func inlineImage(rawURL json.RawMessage, imagesDir string) transcript.ChatImage {
	placeholder := transcript.ChatImage{Placeholder: true}
	data, ok := decodeDataURL(rawURL)
	if imagesDir == "" || !ok {
		return placeholder
	}
	entries, err := os.ReadDir(imagesDir)
	if err != nil {
		return placeholder
	}
	for _, entry := range entries {
		_, id, ok := transcript.ParseSavedImageName(entry.Name())
		if !ok || !entry.Type().IsRegular() {
			continue
		}
		info, err := entry.Info()
		if err != nil || info.Size() != int64(len(data)) {
			continue
		}
		saved, err := os.ReadFile(filepath.Join(imagesDir, entry.Name()))
		if err == nil && bytes.Equal(saved, data) {
			return transcript.ChatImage{ID: id}
		}
	}
	return placeholder
}

// decodeDataURL is the bytes of an input_image's data URL.
func decodeDataURL(rawURL json.RawMessage) ([]byte, bool) {
	var url string
	if json.Unmarshal(rawURL, &url) != nil {
		return nil, false
	}
	header, encoded, ok := strings.Cut(url, ",")
	if !ok || !strings.HasPrefix(header, "data:image/") || !strings.HasSuffix(header, ";base64") {
		return nil, false
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	return data, err == nil && len(data) > 0
}

// imageItem is one pasted image of a person message: a wrapper naming its source
// path, or a bare input_image. url is nil when the line holds no bytes for it.
type imageItem struct {
	wrapped bool
	path    string
	url     json.RawMessage
}

// splitContent separates a message's texts from its images, in chip order. Only
// a person's message has images.
func splitContent(role string, content []contentItem) (texts []string, images []imageItem) {
	inImage := false
	for _, c := range content {
		if role == "user" {
			if m := imageOpenRE.FindStringSubmatch(c.Text); m != nil {
				images = append(images, imageItem{wrapped: true, path: m[1]})
				inImage = true
				continue
			}
			if strings.TrimSpace(c.Text) == "</image>" {
				inImage = false
				continue
			}
			if c.Type == "input_image" {
				if !inImage {
					images = append(images, imageItem{url: c.ImageURL})
				} else {
					images[len(images)-1].url = c.ImageURL
				}
				continue
			}
		}
		texts = append(texts, c.Text)
	}
	return texts, images
}

// ConversationImage reads image pos of the person message id out of a rollout.
// ok is false when there is no such image.
func ConversationImage(r io.Reader, id string, pos int) (data []byte, ok bool, err error) {
	n := 0
	err = transcript.ForEachLine(r, func(raw []byte) {
		n++
		var line chatRolloutLine
		if ok || json.Unmarshal(raw, &line) != nil || line.Payload.Role != "user" || messageID(n, line) != id {
			return
		}
		if _, images := splitContent("user", line.Payload.Content); pos < len(images) {
			data, ok = decodeDataURL(images[pos].url)
		}
	})
	return data, ok, err
}
