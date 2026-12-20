package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/wire"
)

func TestComposerStates(t *testing.T) {
	t.Parallel()
	r := start(t, "composer-states")
	list := r.Sessions(t)
	var chats, designs int
	var withImages []wire.SessionInfo
	for _, s := range list {
		if s.Design {
			designs++
			continue
		}
		chats++
		for _, m := range r.Chat(t, s.ID).Messages {
			if len(m.Images) > 0 {
				withImages = append(withImages, s)
				if len(m.Images) == 3 {
					// Seam 3: the failed upload is the last image, a placeholder with no saved file.
					if got := m.Images[2]; !got.Placeholder || m.Images[0].Placeholder || m.Images[1].Placeholder {
						t.Errorf("three-image message = %+v, want only the last a placeholder", m.Images)
					}
				}
			}
		}
	}
	if designs == 0 || chats == 0 {
		t.Fatalf("sessions = %+v, want a Chat and a Design session", list)
	}
	if len(withImages) != 2 {
		t.Fatalf("sessions with images = %d, want 2", len(withImages))
	}
	// Seam 2: one saved image is taller than twice its width.
	tall := false
	for _, s := range withImages {
		files, _ := filepath.Glob(filepath.Join(r.Root(), "data", "gx", "sessions", s.ID, chat.ImagesDir, "*"))
		for _, name := range files {
			f, err := os.Open(name)
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := png.DecodeConfig(f)
			_ = f.Close()
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Height > 2*cfg.Width {
				tall = true
			}
		}
	}
	if !tall {
		t.Error("no saved image is taller than twice its width")
	}
}
