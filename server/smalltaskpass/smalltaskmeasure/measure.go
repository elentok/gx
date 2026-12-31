// Package smalltaskmeasure is the one measure of a Small task run's agent time
// and questions. It is apart from the pass because the history fill runs as a
// migration, and the pass imports the migrations.
package smalltaskmeasure

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"math"
	"os"
	"slices"
	"time"

	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/designstats"
	"github.com/elentok/gx/grillround"
	"github.com/elentok/gx/transcript"
)

// Transcripts is the files a run is measured from: the main transcripts of its
// conversations. Subagents' files are found from them.
type Transcripts struct {
	Claude []string
	// Codex is the root threads' rollouts, whose subagents are under CodexHome.
	Codex     []string
	CodexHome string
}

// Measure is the agent time in seconds and the number of questions of the run
// that lasted from from to to. Both are nil when there is no transcript or one
// of them is gone.
func Measure(t Transcripts, from, to time.Time) (agentSeconds, questions *int64, err error) {
	paths := slices.Concat(t.Claude, t.Codex)
	for _, path := range paths {
		if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
			return nil, nil, nil
		} else if err != nil {
			return nil, nil, err
		}
	}
	if len(paths) == 0 {
		return nil, nil, nil
	}
	busy, err := designstats.BusySeconds(t.Claude, t.Codex, t.CodexHome, from, to)
	if err != nil {
		return nil, nil, err
	}
	asked := questionCount{from: from, to: to, seen: map[string]bool{}}
	for _, path := range t.Claude {
		if err := asked.addClaude(path); err != nil {
			return nil, nil, err
		}
	}
	for _, path := range t.Codex {
		if err := asked.addCodex(path); err != nil {
			return nil, nil, err
		}
	}
	seconds := int64(math.Round(busy))
	return &seconds, &asked.n, nil
}

// questionCount sums the questions asked between from and to over a run's
// conversations, which can repeat each other's messages.
type questionCount struct {
	from, to time.Time
	seen     map[string]bool
	n        int64
}

func (q *questionCount) add(key string, at time.Time, n int) {
	if at.Before(q.from) || at.After(q.to) || q.seen[key] {
		return
	}
	q.seen[key] = true
	q.n += int64(n)
}

// addCards counts the printed question cards. A message is told apart by its
// text too, as Codex numbers its messages within one rollout only.
func (q *questionCount) addCards(msgs []transcript.ChatMessage) {
	texts := map[string]string{}
	for _, m := range msgs {
		if m.Kind == transcript.ChatKindText {
			texts[m.ID] = m.Text
		}
	}
	for _, item := range grillround.Count(msgs) {
		if item.Questions > 0 {
			q.add(item.MessageID+"\n"+texts[item.MessageID], item.At, item.Questions)
		}
	}
}

// addDialog counts the questions of one native dialog call.
func (q *questionCount) addDialog(callID string, at time.Time, input []byte) {
	var dialog struct {
		Questions []json.RawMessage `json:"questions"`
	}
	// A call of another shape asks nothing.
	if json.Unmarshal(input, &dialog) == nil {
		q.add(callID, at, len(dialog.Questions))
	}
}

func (q *questionCount) addClaude(path string) error {
	msgs, _, err := transcript.ReadChat(path, "")
	if err != nil {
		return err
	}
	q.addCards(msgs)
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return transcript.ForEachLine(f, func(raw []byte) {
		var line struct {
			Type        string    `json:"type"`
			Timestamp   time.Time `json:"timestamp"`
			IsSidechain bool      `json:"isSidechain"`
			Message     struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(raw, &line) != nil || line.Type != "assistant" || line.IsSidechain {
			return
		}
		var blocks []struct {
			Type  string          `json:"type"`
			ID    string          `json:"id"`
			Name  string          `json:"name"`
			Input json.RawMessage `json:"input"`
		}
		// A string content holds no calls.
		_ = json.Unmarshal(line.Message.Content, &blocks)
		for _, b := range blocks {
			if b.Type == "tool_use" && b.Name == "AskUserQuestion" {
				q.addDialog(b.ID, line.Timestamp, b.Input)
			}
		}
	})
}

// WithRollout runs read on the rollout at path, compressed or not.
func WithRollout(path string, read func(io.Reader) error) error {
	f, err := codexsession.OpenRollout(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return read(f)
}

func (q *questionCount) addCodex(path string) error {
	err := WithRollout(path, func(r io.Reader) error {
		chat, err := codexsession.ReadChat(r, "")
		q.addCards(chat.Messages)
		return err
	})
	if err != nil {
		return err
	}
	timeline, err := codexsession.ReadTimeline(path)
	if err != nil {
		return err
	}
	for _, c := range timeline.ToolCalls {
		if c.Name == codexsession.QuestionToolName {
			q.addDialog(c.ID, c.At, []byte(c.Arguments))
		}
	}
	return nil
}
