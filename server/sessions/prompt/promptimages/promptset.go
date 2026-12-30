package promptimages

import (
	"log/slog"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/agentrunner/deliver"
	"github.com/elentok/gx/server/imagestore"
	"github.com/elentok/gx/transcript"
)

// Set is what a send attaches to its text: images are pasted before it, files
// are named by path after it. The zero value attaches nothing.
type Set struct {
	// IDs is every id, images and files, in attach order.
	IDs []string
	// Paths is the saved path of every id, in the same order.
	Paths []string
	// Images are the saved image paths; imageIDs[i] is the id of Images[i].
	Images          []string
	imageIDs        []string
	files, filesIDs []string
	sent            func(id string)
}

// SetOf is the Set of the ids ResolveImages resolved to paths, marking each
// sent in sessionDir as it is typed.
func (p *Store) SetOf(log *slog.Logger, sessionDir string, ids, paths []string) Set {
	s := Set{IDs: ids, Paths: paths, sent: func(id string) {
		if err := p.MarkImagesSent(sessionDir, []string{id}); err != nil {
			log.Warn("marking attachment sent", "session", filepath.Base(sessionDir), "id", id, "err", err)
		}
	}}
	folder := filepath.Join(sessionDir, imagestore.FilesDir) + string(filepath.Separator)
	for i, path := range paths {
		if strings.HasPrefix(path, folder) {
			s.files, s.filesIDs = append(s.files, path), append(s.filesIDs, ids[i])
			continue
		}
		s.Images, s.imageIDs = append(s.Images, path), append(s.imageIDs, ids[i])
	}
	return s
}

// Onto sets on t the images it pastes before its text, and marks the files
// sent once t has typed. A retype runs both again.
func (s Set) Onto(t *deliver.Target) {
	t.Images = s.Images
	if s.sent == nil {
		return
	}
	t.ImageSent = func(i int) { s.sent(s.imageIDs[i]) }
	if len(s.files) == 0 {
		return
	}
	next := t.OnTyped
	t.OnTyped = func() {
		for _, id := range s.filesIDs {
			s.sent(id)
		}
		if next != nil {
			next()
		}
	}
}

// Typed is text as gx types it: with the files' paths after it.
func (s Set) Typed(text string) string {
	if len(s.files) == 0 {
		return text
	}
	block := transcript.AttachedFilesHeader + "\n" + strings.Join(s.files, "\n")
	if text == "" {
		return block
	}
	return text + "\n\n" + block
}

// Noun names what ids attach, for a refusal.
func Noun(sessionDir string, ids []string) string {
	if len(imagestore.PromptFiles(sessionDir, ids)) > 0 {
		return "files"
	}
	return "images"
}
