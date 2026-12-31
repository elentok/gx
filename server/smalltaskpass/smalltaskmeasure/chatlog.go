package smalltaskmeasure

import (
	"encoding/json"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/transcript"
)

// CodexSkillPrefix starts the record Codex adds under the person's role when a
// skill loads.
const CodexSkillPrefix = "<skill>"

// ChatLog is the times of a chat's transcript lines, each list oldest first.
type ChatLog struct {
	Lines []time.Time
	// Person is the Person's messages.
	Person []time.Time
	// Ends is the turn boundaries: turn end lines and interrupted turns.
	Ends []time.Time
	// Starts is the turn starts; Claude transcripts have none.
	Starts []time.Time
}

// ReadChatLog reads the times of the transcripts.
func ReadChatLog(t Transcripts) (ChatLog, error) {
	var log ChatLog
	for _, path := range t.Codex {
		if err := log.addCodex(path); err != nil {
			return ChatLog{}, err
		}
	}
	for _, path := range t.Claude {
		if err := log.addClaude(path); err != nil {
			return ChatLog{}, err
		}
	}
	for _, times := range [][]time.Time{log.Lines, log.Person, log.Ends, log.Starts} {
		slices.SortFunc(times, time.Time.Compare)
	}
	return log, nil
}

func (c *ChatLog) addClaude(path string) error {
	lines, _, err := transcript.ReadAll(path)
	if err != nil {
		return err
	}
	for _, l := range lines {
		if l.Timestamp.IsZero() {
			continue
		}
		c.Lines = append(c.Lines, l.Timestamp)
		if l.Type == "system" && l.Subtype == "turn_duration" {
			c.Ends = append(c.Ends, l.Timestamp)
		}
	}
	msgs, _, err := transcript.ReadChat(path, "")
	if err != nil {
		return err
	}
	for _, m := range msgs {
		switch {
		case m.Role == transcript.ChatRolePerson:
			c.Person = append(c.Person, m.At)
		case m.Kind == transcript.ChatKindInterrupted:
			c.Ends = append(c.Ends, m.At)
		}
	}
	return nil
}

func (c *ChatLog) addCodex(path string) error {
	err := WithRollout(path, func(r io.Reader) error {
		return transcript.ForEachLine(r, func(raw []byte) { c.addCodexLine(raw) })
	})
	if err != nil {
		return err
	}
	return WithRollout(path, func(r io.Reader) error {
		chat, err := codexsession.ReadChat(r, "")
		if err != nil {
			return err
		}
		for _, m := range chat.Messages {
			if m.Role == transcript.ChatRolePerson && !strings.HasPrefix(m.Text, CodexSkillPrefix) && !m.At.IsZero() {
				c.Person = append(c.Person, m.At)
			}
		}
		return nil
	})
}

func (c *ChatLog) addCodexLine(raw []byte) {
	var line struct {
		Timestamp time.Time `json:"timestamp"`
		Type      string    `json:"type"`
		Payload   struct {
			Type string `json:"type"`
		} `json:"payload"`
	}
	if json.Unmarshal(raw, &line) != nil || line.Timestamp.IsZero() {
		return
	}
	c.Lines = append(c.Lines, line.Timestamp)
	if line.Type != "event_msg" {
		return
	}
	switch line.Payload.Type {
	case "task_started":
		c.Starts = append(c.Starts, line.Timestamp)
	case "task_complete", "turn_aborted":
		c.Ends = append(c.Ends, line.Timestamp)
	}
}

// Before is the part of the log before at.
func (c ChatLog) Before(at time.Time) ChatLog {
	cut := func(times []time.Time) []time.Time {
		i, _ := slices.BinarySearchFunc(times, at, time.Time.Compare)
		return times[:i]
	}
	return ChatLog{Lines: cut(c.Lines), Person: cut(c.Person), Ends: cut(c.Ends), Starts: cut(c.Starts)}
}

// EndAfter is the end of the turn that made the report. The next turn, shown by
// its start for Codex and by the Person's message for Claude, ends it at the
// line before when no turn boundary came first.
func (c ChatLog) EndAfter(runHarness string, report time.Time) time.Time {
	nexts := c.Person
	if runHarness == string(harness.Codex) {
		nexts = c.Starts
	}
	boundary, ended := FirstFrom(c.Ends, report)
	next, began := FirstFrom(nexts, report.Add(1))
	if ended && (!began || boundary.Before(next)) {
		return boundary
	}
	lines := c.Lines
	if began {
		lines = c.Before(next).Lines
	}
	if len(lines) == 0 {
		return report
	}
	return lines[len(lines)-1]
}

// FirstFrom is the first of the sorted times at or after from.
func FirstFrom(times []time.Time, from time.Time) (time.Time, bool) {
	i, _ := slices.BinarySearchFunc(times, from, time.Time.Compare)
	if i == len(times) {
		return time.Time{}, false
	}
	return times[i], true
}

// LastBefore is the last of the sorted times strictly before at.
func LastBefore(times []time.Time, at time.Time) (time.Time, bool) {
	i, _ := slices.BinarySearchFunc(times, at, time.Time.Compare)
	if i == 0 {
		return time.Time{}, false
	}
	return times[i-1], true
}
