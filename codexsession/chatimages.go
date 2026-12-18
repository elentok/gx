package codexsession

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/transcript"
)

// inlineImage links an unwrapped Codex image to a byte-identical file saved
// by gx in this session. A rollout can also contain images attached outside gx.
func inlineImage(rawURL json.RawMessage, imagesDir string) transcript.ChatImage {
	placeholder := transcript.ChatImage{Placeholder: true}
	var url string
	if imagesDir == "" || json.Unmarshal(rawURL, &url) != nil {
		return placeholder
	}
	header, encoded, ok := strings.Cut(url, ",")
	if !ok || !strings.HasPrefix(header, "data:image/") || !strings.HasSuffix(header, ";base64") {
		return placeholder
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(data) == 0 {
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
