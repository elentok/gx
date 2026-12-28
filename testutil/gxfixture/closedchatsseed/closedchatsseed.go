// Package closedchatsseed writes the conversation files and records of removed
// chats, and the messages of a stopped chat's conversation file.
package closedchatsseed

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/transcript"
)

// Turn is one message of a conversation, Ago before the seed time.
type Turn struct {
	Person bool
	Text   string
	Ago    time.Duration
}

// Person is a message the Person wrote.
func Person(ago time.Duration, text string) Turn { return Turn{Person: true, Text: text, Ago: ago} }

// Agent is a reply of the agent.
func Agent(ago time.Duration, text string) Turn { return Turn{Text: text, Ago: ago} }

// Removed is one removed Claude chat.
type Removed struct {
	// ID is the chat identity, and the id of its first conversation.
	ID            string
	Project, Name string
	// Dir is the chat's folder; rootToken in it is the fixture's root.
	Dir       string
	ClosedAgo time.Duration
	// Conversations are in the order the chat used them. One with no turns has a
	// record and no file.
	Conversations [][]Turn
}

// Seed writes each chat's records under the fixture root's data dir and its
// transcripts under the fixture's home.
func Seed(root, rootToken string, now time.Time, chats []Removed) error {
	records := filepath.Join(root, "data", "gx", "conversations")
	for _, c := range chats {
		dir := strings.ReplaceAll(c.Dir, rootToken, root)
		closedAt := now.Add(-c.ClosedAgo)
		for i, turns := range c.Conversations {
			id := strings.Replace(c.ID, "-4000-", fmt.Sprintf("-4%03d-", i), 1)
			r := conversations.Record{
				ID: id, Dir: dir, Harness: "claude", Name: c.Name, Kind: conversations.KindSession,
				ChatID: c.ID, RecordedAt: closedAt, LastUsedAt: closedAt,
			}
			if len(turns) > 0 {
				r.RecordedAt = now.Add(-turns[0].Ago)
				path := transcript.PathIn(filepath.Join(root, "home"), dir, id)
				if err := writeFile(path, ClaudeLines(id, dir, now, turns), closedAt); err != nil {
					return err
				}
			}
			if i == len(c.Conversations)-1 {
				r.Closed = &conversations.Closed{PlainChat: true, At: closedAt, Project: c.Project, Name: c.Name, HandNamed: true}
			} else if len(turns) > 0 {
				r.LastUsedAt = now.Add(-turns[len(turns)-1].Ago)
			}
			if err := conversations.Save(records, r); err != nil {
				return err
			}
		}
	}
	return nil
}

// ReplaceMessages writes lines over the messages a fake harness put in its
// conversation file. A Codex rollout keeps its session_meta line.
func ReplaceMessages(path string, lines []string) error {
	old, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var kept []string
	for l := range strings.Lines(string(old)) {
		if strings.Contains(l, `"session_meta"`) {
			kept = append(kept, strings.TrimSuffix(l, "\n"))
		}
	}
	return writeFile(path, append(kept, lines...), time.Now())
}

func writeFile(path string, lines []string, modTime time.Time) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		return err
	}
	return os.Chtimes(path, modTime, modTime)
}

// ClaudeLines are the Claude transcript lines of turns.
func ClaudeLines(id, cwd string, now time.Time, turns []Turn) []string {
	lines := make([]string, len(turns))
	for i, t := range turns {
		kind, message := "assistant", map[string]any{
			"id": fmt.Sprintf("msg-%s-%d", id, i), "role": "assistant", "model": "claude-sonnet-5-6",
			"content": []map[string]any{{"type": "text", "text": t.Text}},
		}
		if t.Person {
			kind, message = "user", map[string]any{"role": "user", "content": t.Text}
		}
		lines[i] = line(map[string]any{
			"type": kind, "uuid": fmt.Sprintf("%s-%d", id, i), "sessionId": id, "cwd": cwd,
			"timestamp": stamp(now.Add(-t.Ago)), "message": message,
		})
	}
	return lines
}

// CodexLines are the Codex rollout lines of turns.
func CodexLines(now time.Time, turns []Turn) []string {
	lines := make([]string, len(turns))
	for i, t := range turns {
		role, content := "assistant", "output_text"
		if t.Person {
			role, content = "user", "input_text"
		}
		lines[i] = line(map[string]any{
			"timestamp": stamp(now.Add(-t.Ago)), "type": "response_item",
			"payload": map[string]any{"type": "message", "role": role, "content": []map[string]any{{"type": content, "text": t.Text}}},
		})
	}
	return lines
}

func stamp(at time.Time) string { return at.UTC().Format(time.RFC3339Nano) }

func line(v map[string]any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err) // only strings and maps of them
	}
	return string(raw)
}
