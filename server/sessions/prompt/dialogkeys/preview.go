package dialogkeys

import (
	"slices"
	"strings"
	"unicode"

	"github.com/elentok/gx/agentrunner/claudeui"
	"github.com/elentok/gx/server/wire"
)

var noteLines = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ")

// previewPick is the one option and the note an answer to a preview question
// gives. The layout has no free-text row, so every numbered row is an option.
func previewPick(d claudeui.AskDialog, a wire.SessionAnswer) (pick int, note string, err error) {
	picks, err := PickedIDs(a, len(d.Options))
	if err != nil {
		return 0, "", badAnswer(err.Error() + " of the dialog")
	}
	if strings.TrimSpace(a.Text) != "" || slices.Contains(picks, PickOther) {
		return 0, "", badAnswer("a question with previews takes no free text")
	}
	if len(picks) != 1 {
		return 0, "", badAnswer("pick one option")
	}
	note = strings.TrimSpace(noteLines.Replace(a.Note))
	if strings.ContainsFunc(note, unicode.IsControl) {
		return 0, "", badAnswer("the note has a control character")
	}
	return picks[0], note, nil
}

// answerPreview moves to the option, writes the note and presses Enter.
func (k *keyDriver) answerPreview(pick int, note string) error {
	d, err := k.moveTo(pick)
	if err != nil {
		return err
	}
	if note != "" {
		if err := k.typeNote(d, note); err != nil {
			return err
		}
	}
	return k.enter()
}

// typeNote writes note into the note field and leaves it with Esc: Enter inside
// the field can answer with no option.
func (k *keyDriver) typeNote(d claudeui.AskDialog, note string) error {
	// Typing would add to a note someone else left, not replace it.
	if d.Preview.Note != "" {
		return dialogMismatch("the question already has a note")
	}
	for _, keys := range []string{"n", note} {
		if _, err := k.press(keys); err != nil {
			return err
		}
		cur, err := k.read()
		if err != nil {
			return err
		}
		if !cur.Preview.NoteOpen {
			return dialogMismatch("the note field is not open")
		}
	}
	if _, err := k.press("\x1b"); err != nil {
		return err
	}
	cur, err := k.read()
	if err != nil {
		return err
	}
	switch {
	case cur.Preview.NoteOpen:
		return dialogMismatch("the note field did not close")
	// The screen wraps a long note.
	case claudeui.Normalize(cur.Preview.Note) != claudeui.Normalize(note):
		return dialogMismatch("the note on screen is not the one typed")
	case cur.Cursor != claudeui.AskCursorOption || cur.CursorIndex != d.CursorIndex:
		return dialogMismatch("the cursor left the option")
	}
	return nil
}
