package recovery

import (
	"cmp"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/elentok/gx/server/ticketwrite"
)

// UnreadableBlock is a session that stays Blocked with no card to answer it.
type UnreadableBlock struct {
	Session string
	Harness string
	Version string
	// Kind is the Blocked kind of the session's status.
	Kind string
	// Rows is the screen the session shows.
	Rows []string
}

const (
	// unreadableSource is the one source of every repeat, so an open draft counts
	// them in one line per day whatever session they came from.
	unreadableSource   = "a Blocked session"
	unreadableRows     = 40
	unreadableRowBytes = 16 << 10
)

// FileUnreadableBlock logs a block with no card and files a draft follow-up for
// it, or counts a repeat on the open draft of the same harness, kind and dialog
// title line. An unregistered target project only logs.
func (rec *Recovery) FileUnreadableBlock(b UnreadableBlock) error {
	rec.d.Log.Warn("blocked prompt has no card", "session", b.Session, "harness", b.Harness,
		"version", b.Version, "kind", b.Kind, "title", dialogTitleLine(b.Rows))
	// A bare epic name in the setting means that epic in gx, which has the fault.
	epicPath, err := rec.FollowUpsEpicPath("gx")
	if errors.Is(err, errNoFollowUpProject) {
		rec.d.Log.Warn("follow-ups project missing, blocked prompt only logged", "session", b.Session, "err", err)
		return nil
	}
	if err != nil {
		return err
	}
	_, err = WriteFollowUpIn(epicPath, unreadableSource, unreadableFollowUp(b))
	return err
}

func unreadableFollowUp(b UnreadableBlock) ticketwrite.FollowUp {
	title := dialogTitleLine(b.Rows)
	kind := cmp.Or(b.Kind, "unknown")
	lines := []string{
		OutsideTextLine("harness", b.Harness, 64),
		OutsideTextLine("version", b.Version, 100),
		OutsideTextLine("blocked kind", kind, 64),
		OutsideTextLine("dialog title line", title, 300),
		OutsideTextLine("session", b.Session, 200),
	}
	// One line per row: no row can open a heading, a section or a dedupe line.
	for _, row := range lastRows(b.Rows) {
		lines = append(lines, OutsideTextLine("screen", row, unreadableRowBytes))
	}
	return ticketwrite.FollowUp{
		Slug:         "blocked-no-card-" + kind,
		Title:        fmt.Sprintf("Blocked prompt with no card: %s %s", b.Harness, kind),
		Source:       "A session that stayed Blocked with no card to answer it.",
		Problem:      strings.Join(lines, "\n"),
		SuggestedFix: "Make gx show a card that answers the prompt in the Problem section, or decide that it never should.",
		Key:          fmt.Sprintf("unreadable-block/%s/%s/%x", b.Harness, kind, sha256.Sum256([]byte(title))),
	}
}

// dialogTitleLine is the first non-blank row under the last full-width line of
// the screen, or "". The screen read gives no width, but no row is wider than
// the screen, so a rule as wide as the widest row is full-width.
func dialogTitleLine(rows []string) string {
	width := 0
	for _, r := range rows {
		width = max(width, utf8.RuneCountInString(strings.TrimRight(r, " ")))
	}
	title := ""
	for _, r := range slices.Backward(rows) {
		row := strings.TrimRight(r, " ")
		if row != "" && strings.Trim(row, "─") == "" && utf8.RuneCountInString(row) == width {
			return title
		}
		if t := strings.TrimSpace(row); t != "" {
			title = t
		}
	}
	return ""
}

// lastRows is the end of the screen: its last rows above the blank bottom, cut
// from the top to the byte limit, as a dialog sits at the bottom.
func lastRows(rows []string) []string {
	for len(rows) > 0 && strings.TrimSpace(rows[len(rows)-1]) == "" {
		rows = rows[:len(rows)-1]
	}
	text := strings.Join(rows[max(len(rows)-unreadableRows, 0):], "\n")
	if text == "" {
		return nil
	}
	if over := len(text) - unreadableRowBytes; over > 0 {
		for over < len(text) && !utf8.RuneStart(text[over]) {
			over++
		}
		text = text[over:]
	}
	return strings.Split(text, "\n")
}
