package webflows

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/elentok/gx/server/imagestore"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

// Large: the seed could attach the wrong number of images to the map, or leave no live session;
// only a started fixture shows it, and no flow reads them.
func TestDesignImages_ListsTheMapsAttachedImages(t *testing.T) {
	t.Parallel()
	r := start(t, "design-images")
	defer r.Stop(t)
	listed := imagestore.List(filepath.Join(r.Root(), "data", "gx", "tickets", "demo", "design-epic", "images"))
	if len(listed) != spec.DesignImagesCount {
		t.Errorf("attached images = %d, want %d", len(listed), spec.DesignImagesCount)
	}
	paths, err := filepath.Glob(filepath.Join(r.Root(), "data", "gx", "tickets", "demo", "design-epic", ".attached-files", "*", "*"))
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, fmt.Sprintf("%s %d", info.Name(), info.Size()))
	}
	if want := []string{"server.log 49152", "design.pdf 1258291"}; !reflect.DeepEqual(files, want) {
		t.Errorf("attached files = %q, want %q", files, want)
	}
	var list []wire.SessionInfo
	if err := json.Unmarshal([]byte(r.Gx(t, "agents", "list", "--json")), &list); err != nil {
		t.Fatal(err)
	}
	if len(list) == 0 {
		t.Error("no design session is open")
	}
}

// Large: a seeded Next prompt could name files the server cannot find, which only a started fixture shows.
func TestAgentsImages_CodexNextPromptHoldsTwoFiles(t *testing.T) {
	t.Parallel()
	r := start(t, "agents-images")
	defer r.Stop(t)
	root := filepath.Join(r.Root(), "data", "gx", "sessions")
	dirs, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, dir := range dirs {
		meta, err := sessions.ReadMeta(filepath.Join(root, dir.Name()))
		if err != nil || meta.NextPrompt == nil {
			continue
		}
		next := meta.NextPrompt
		got = append(got, fmt.Sprintf("%s %q %d ids", meta.Info().Harness, next.Text, len(next.Images)))
		for _, f := range next.Files {
			path, ok := imagestore.FindFile(filepath.Join(root, dir.Name(), imagestore.FilesDir), f.ID)
			info, err := os.Stat(path)
			if !ok || err != nil || f.Size == nil || info.Size() != *f.Size {
				t.Fatalf("file %s: found %v, err %v, listed size %v", f.Name, ok, err, f.Size)
			}
			got = append(got, fmt.Sprintf("%s %d", filepath.Base(path), info.Size()))
		}
	}
	want := []string{`codex "Also check the server log" 4 ids`, "server.log 49152", "design.pdf 1258291"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Next prompts = %q, want %q", got, want)
	}
}

// Large: a real Claude or Codex chat could lose images, placeholders or sent files between disk and the
// server's chat; only real sessions show it, and no flow reads them.
func TestAgentsImages_ClaudeAndCodexChatsListSavedImages(t *testing.T) {
	t.Parallel()
	r := start(t, "agents-images")
	defer r.Stop(t)
	var list []wire.SessionInfo
	if err := json.Unmarshal([]byte(r.Gx(t, "agents", "list", "--json")), &list); err != nil {
		t.Fatal(err)
	}
	// Per message: saved images, then a placeholder flag.
	want := []string{"3", "2", "0", "placeholder", "10"}
	// Only the Codex chat sends files, on each message that has images: text, then each file.
	both := " [server.log 49152] [design.pdf 1258291]"
	wantSent := map[string][]string{
		"codex":  {"look at these" + both, both, "no image here", "moved away" + both, "the whole set" + both},
		"claude": {"look at these", "", "no image here", "moved away", "the whole set"},
	}
	harnesses := map[string]int{}
	for _, si := range list {
		var chat wire.SessionChatResponse
		if err := json.Unmarshal([]byte(r.Gx(t, "agents", "chat", si.ID, "--json")), &chat); err != nil {
			t.Fatal(err)
		}
		var got, sent []string
		for _, m := range chat.Messages {
			if m.Role == "person" {
				line := m.Text
				for _, f := range m.Files {
					size := int64(-1)
					if f.Size != nil {
						size = *f.Size
					}
					line += fmt.Sprintf(" [%s %d]", f.Name, size)
				}
				sent = append(sent, line)
			}
			switch {
			case len(m.Images) == 1 && m.Images[0].Placeholder:
				got = append(got, "placeholder")
			case m.Role == "person":
				got = append(got, map[int]string{0: "0", 2: "2", 3: "3", 10: "10"}[len(m.Images)])
			}
		}
		if len(got) < len(want) || !reflect.DeepEqual(got[len(got)-len(want):], want) {
			continue
		}
		harnesses[si.Harness]++
		if !si.OffersHistory {
			t.Errorf("%s chat offers no History", si.Harness)
		}
		if sent = sent[len(sent)-len(want):]; !reflect.DeepEqual(sent, wantSent[si.Harness]) {
			t.Errorf("%s chat = %q, want %q", si.Harness, sent, wantSent[si.Harness])
		}
		entries, err := os.ReadDir(filepath.Join(r.Root(), "data", "gx", "sessions", si.ID, "images"))
		// The Codex chat's Next prompt holds two more.
		saved := map[string]int{"claude": 15, "codex": 17}[si.Harness]
		if err != nil || len(entries) != saved {
			t.Errorf("session %s: saved images %d, err %v; want %d", si.ID, len(entries), err, saved)
		}
	}
	if harnesses["claude"] != 1 || harnesses["codex"] != 1 {
		t.Errorf("sessions with the five image messages by harness = %v, want one claude and one codex", harnesses)
	}
}
