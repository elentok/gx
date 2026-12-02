package chat

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/elentok/gx/agentrunner/claudeui"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/server/wire"
)

// claudeFallbackCards is the keystroke-fallback card of a question dialog no
// hook holds: the session is Blocked on a question, the dialog was not handed
// back to the terminal and its screen parses. The status message is not read,
// as claude words it differently across versions; the parse is what tells a
// question from a picker.
func (c *Chat) claudeFallbackCards(dir string, m Meta, snap Snapshot) []wire.QuestionCard {
	if m.Status.State == wire.SessionBlocked && m.Status.Kind == "dialog" {
		return startupDialogCards(c.log, dir, m, snap)
	}
	if !blockedOnQuestion(m) {
		return nil
	}
	d, ok := c.askScreen(dir, m)
	if !ok {
		return nil
	}
	cards := ClaudeFallbackCard(d, personTurns(snap.Msgs))
	if d.Preview != nil {
		c.fillPreviews(m, d, cards[0])
	}
	return cards
}

func blockedOnQuestion(m Meta) bool {
	return m.Status.State == wire.SessionBlocked && m.Status.Kind == "question"
}

// askScreen parses the question dialog on the session's screen. A dialog handed
// back to the terminal is none.
func (c *Chat) askScreen(dir string, m Meta) (claudeui.AskDialog, bool) {
	conn, err := holder.DialHolder(dir)
	if err != nil {
		return claudeui.AskDialog{}, false
	}
	rows, _, err := conn.Screen(0)
	if err != nil {
		c.log.Warn("read screen for claude dialog card", "session", m.ID, "err", err)
		return claudeui.AskDialog{}, false
	}
	d, ok := claudeui.ParseAskDialog(rows)
	if !ok || c.src.AskReleased(m.ID, d.Question) {
		return claudeui.AskDialog{}, false
	}
	return d, true
}

// ClaudeFallbackCard is the dialog on screen as a claude-dialog card with no
// note field. Its id holds the dialog id, the turn and a hash of the whole
// block, so the same dialog on a later turn, or after an answer changed the
// block, is a new card. A preview and the highlight follow the terminal cursor,
// so they stay out of the hash. An option's id is its 1-based position.
func ClaudeFallbackCard(d claudeui.AskDialog, turn int) []wire.QuestionCard {
	q := wire.QuestionCardQuestion{Kind: "options", Title: d.Question}
	if d.Review {
		q.Body = reviewBody(d.ReviewItems)
	}
	if d.Multi {
		q.Kind = "multi-select"
	}
	hashed := []string{d.Question}
	for _, t := range d.Tabs {
		hashed = append(hashed, t.Label, strconv.FormatBool(t.Answered))
	}
	for i, o := range d.Options {
		opt := wire.QuestionCardOption{ID: strconv.Itoa(i + 1), Label: o.Label, Description: o.Description, Text: o.Other}
		if o.Other {
			opt.Label, opt.ID = "Other", "other"
		}
		if d.Preview != nil && i == d.Preview.Highlighted {
			opt.Preview, q.Highlighted = d.Preview.Text, opt.ID
		}
		q.Options = append(q.Options, opt)
		hashed = append(hashed, o.Label, o.Description, strconv.FormatBool(o.Checked))
	}
	for _, it := range d.ReviewItems {
		hashed = append(hashed, it.Question, it.Answer)
	}
	sum := sha256.Sum256([]byte(strings.Join(hashed, "\x00")))
	return []wire.QuestionCard{{
		Source:    wire.CardSourceClaudeDialog,
		ID:        fmt.Sprintf("%s-%d-%s", d.ID, turn, hex.EncodeToString(sum[:6])),
		Questions: []wire.QuestionCardQuestion{q},
		Fallback:  true,
	}}
}

// reviewBody lists the answers of the review screen, one per line.
func reviewBody(items []claudeui.AskReviewItem) string {
	lines := make([]string, len(items))
	for i, it := range items {
		lines[i] = "- " + it.Question + " → " + it.Answer
	}
	return strings.Join(lines, "\n")
}

// startupDialogCards is the card of the directory dialog a launch is stuck on,
// "Adding a new directory" or trust, when its screen parses. gx also answers
// these itself where it may; the card is for where it does not or fails.
func startupDialogCards(log *slog.Logger, dir string, m Meta, snap Snapshot) []wire.QuestionCard {
	conn, err := holder.DialHolder(dir)
	if err != nil {
		return nil
	}
	rows, _, err := conn.Screen(0)
	if err != nil {
		log.Warn("read screen for startup dialog card", "session", m.ID, "err", err)
		return nil
	}
	if d, ok := claudeui.ParseAddDirDialog(rows); ok {
		return AddDirCard(d, personTurns(snap.Msgs))
	}
	if d, ok := claudeui.ParseTrustDialog(rows); ok {
		d.Dir = ownDir(m.Dir, d.Dir)
		return TrustCard(d, personTurns(snap.Msgs))
	}
	return nil
}

// ownDir is the session's folder own, as claude shows it, when the trust dialog
// can be about it: only own still has the spaces a wrapped screen lost. Else it
// is the parsed folder.
func ownDir(own, parsed string) string {
	if real, err := filepath.EvalSymlinks(own); err == nil && claudeui.SameDir(parsed, real) {
		return real
	}
	return parsed
}

// AddDirCard is the add-directory dialog as a claude-dialog card.
func AddDirCard(d claudeui.AddDirDialog, turn int) []wire.QuestionCard {
	return dirDialogCard(d.ID, turn, "Add "+d.Dir+"?",
		"This session hasn't worked here before. Claude Code will be able to read, edit and run files there.",
		"Yes, add it")
}

// TrustCard is the trust dialog as a claude-dialog card.
func TrustCard(d claudeui.TrustDialog, turn int) []wire.QuestionCard {
	return dirDialogCard(d.ID, turn, "Trust "+d.Dir+"?",
		"Claude Code will be able to read, edit and run files there.",
		"Yes, I trust this folder")
}

// dirDialogCard is a startup dialog about a directory, with its accept and exit
// options numbered 1 and 2.
func dirDialogCard(id string, turn int, title, body, yes string) []wire.QuestionCard {
	return []wire.QuestionCard{{
		Source: wire.CardSourceClaudeDialog,
		ID:     fmt.Sprintf("%s-%d", id, turn),
		Questions: []wire.QuestionCardQuestion{{
			Kind:  "options",
			Title: title,
			Body:  body,
			Options: []wire.QuestionCardOption{
				{ID: "1", Label: yes},
				{ID: "2", Label: "No, exit"},
			},
		}},
		Fallback: true,
	}}
}
