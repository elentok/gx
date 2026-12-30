package main

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/gxfixture/imageseed"
	"github.com/elentok/gx/transcript"
)

// queuedImageID is the id of the one image a session's Next prompt holds.
const queuedImageID = "0000a001"

// saveQueuedImage saves the Next prompt's image into the session folder.
func saveQueuedImage(sessionDir string) error {
	onePx, err := base64.StdEncoding.DecodeString(imageseed.PNGBase64)
	if err != nil {
		return err
	}
	folder := filepath.Join(sessionDir, chat.ImagesDir)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(folder, transcript.SavedImageName(1, queuedImageID, ".png")), onePx, 0o644)
}

// seedImageMessages saves the images of messages into the session's folder,
// appends the transcript lines that reference them and waits for the chat to
// list them.
func (f sessionSeeder) seedImageMessages(id, harness string, messages []imageseed.Message) error {
	dir := filepath.Join(f.root, "data", "gx", "sessions", id)
	onePx, err := base64.StdEncoding.DecodeString(imageseed.PNGBase64)
	if err != nil {
		return err
	}
	var tall []byte // encoded for the first tall image written
	most := 0
	imagesDir := filepath.Join(dir, chat.ImagesDir)
	if err := os.MkdirAll(imagesDir, 0o755); err != nil {
		return err
	}
	saved := 0
	var lines []string
	for n, m := range messages {
		most = max(most, m.Images)
		paths := make([]string, m.Images)
		for i := range paths {
			folder := imagesDir
			if m.Outside {
				folder = filepath.Join(f.root, "elsewhere")
				if err := os.MkdirAll(folder, 0o755); err != nil {
					return err
				}
			} else {
				saved++
			}
			paths[i] = filepath.Join(folder, transcript.SavedImageName(saved, fmt.Sprintf("%08x", n*100+i+1), ".png"))
			if i >= m.Images-m.Failed {
				continue
			}
			data := onePx
			if m.Tall {
				if tall == nil {
					if tall, err = imageseed.TallPNG(); err != nil {
						return err
					}
				}
				data = tall
			}
			if err := os.WriteFile(paths[i], data, 0o644); err != nil {
				return err
			}
		}
		if m, err = imageseed.AttachFiles(dir, n, m); err != nil {
			return err
		}
		if harness == "codex" {
			lines = append(lines, imageseed.CodexLine(m, paths))
		} else {
			lines = append(lines, imageseed.ClaudeLines(n, m, paths)...)
		}
	}
	if err := f.appendChatLines(id, harness, lines); err != nil {
		return err
	}
	return f.waitFor(id, "the image messages", func(_ wire.SessionInfo, c wire.SessionChatResponse) bool {
		return slices.ContainsFunc(c.Messages, func(msg wire.SessionChatMessage) bool { return len(msg.Images) == most })
	})
}

// seedInterrupted appends the lines of one interrupted turn, as each harness
// writes them, and waits until the chat shows the separator.
func (f sessionSeeder) seedInterrupted(id string, harness string) error {
	var lines []string
	switch harness {
	case "codex":
		lines = []string{
			`{"timestamp":"2026-01-01T10:00:00Z","type":"event_msg","payload":{"type":"turn_aborted","reason":"interrupted"}}`,
			`{"timestamp":"2026-01-01T10:00:00Z","type":"response_item","payload":{"type":"message","role":"developer","content":[{"type":"input_text","text":"<turn_aborted>\nThe user interrupted the previous turn on purpose.\n</turn_aborted>"}]}}`,
		}
	default:
		lines = []string{`{"type":"user","uuid":"u-interrupted","timestamp":"2026-01-01T10:00:00Z","message":{"content":[{"type":"text","text":"` + transcript.InterruptedByUserText + `"}]}}`}
	}
	if err := f.appendChatLines(id, harness, lines); err != nil {
		return err
	}
	return f.waitFor(id, "the interrupted message", func(_ wire.SessionInfo, c wire.SessionChatResponse) bool {
		return slices.ContainsFunc(c.Messages, func(msg wire.SessionChatMessage) bool { return msg.Kind == transcript.ChatKindInterrupted })
	})
}

// appendChatLines appends transcript lines to the session's Claude transcript or
// Codex rollout, once the harness has reported its conversation id.
func (f sessionSeeder) appendChatLines(id, harness string, lines []string) error {
	path, err := f.chatFilePath(id, harness)
	if err != nil {
		return err
	}
	return appendLines(path, lines)
}

// chatFilePath is the session's Claude transcript or Codex rollout, once the
// harness has reported its conversation id and written the file.
func (f sessionSeeder) chatFilePath(id, harness string) (string, error) {
	dir := filepath.Join(f.root, "data", "gx", "sessions", id)
	var meta sessions.Meta
	var path string
	var err error
	// The conversation id can change after the first report, so the meta is read
	// again on each try. Either harness's file may lag the id, and callers append
	// to it without creating it.
	for deadline := time.Now().Add(sessionWaitTimeout); ; time.Sleep(100 * time.Millisecond) {
		if m, merr := sessions.ReadMeta(dir); merr == nil {
			meta = m
		}
		if meta.ConversationID != "" {
			if harness != "codex" {
				path = transcript.PathIn(filepath.Join(f.root, "home"), meta.Dir, meta.ConversationID)
				if _, err = os.Stat(path); err == nil {
					break
				}
			} else {
				var ok bool
				if path, ok, err = codexsession.RolloutPathIn(filepath.Join(f.root, "home", ".codex"), meta.ConversationID); err == nil && ok {
					break
				}
			}
		}
		if time.Now().After(deadline) {
			return "", fmt.Errorf("session %s: no chat file (conversation %q): %v", id, meta.ConversationID, err)
		}
	}
	return path, nil
}

// appendLines appends lines to the file at path.
func appendLines(path string, lines []string) error {
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := file.WriteString(strings.Join(lines, "\n") + "\n"); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}
