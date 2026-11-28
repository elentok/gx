package claudeui

import (
	"regexp"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// AskPreview is what the preview layout adds to an AskDialog: a box beside the
// options that shows one option's preview, and a note field. The layout draws
// no descriptions, no free-text row and an unnumbered "Chat about this".
type AskPreview struct {
	Highlighted int    // option whose preview shows, also when the cursor is on chat
	Text        string // the box content, one line per box row
	Note        string
	NoteOpen    bool // typed keys go into the note
}

const (
	askNotesHint   = "n to add notes" // in the footer of this layout only
	askNotesLabel  = "Notes:"
	askNoNote      = "press n to add notes"
	askNoteEditing = "ctrl+g to edit in"
)

var (
	askBoxTop    = regexp.MustCompile(`┌─+┐$`)
	askBoxBottom = regexp.MustCompile(`^└─+┘$`)
)

// readPreview reads the body of the preview layout. rows are the uncleaned
// forms of lines: the box is found by display cell, and askClean would eat its
// left border on a row with no option.
func (d *AskDialog) readPreview(rows, lines []string, footer string) bool {
	d.Preview = &AskPreview{NoteOpen: strings.Contains(footer, askNoteEditing)}

	top, left, right := -1, 0, 0
	for i, r := range rows {
		r = strings.TrimRight(r, " ")
		at := askBoxTop.FindStringIndex(r)
		if at == nil {
			continue
		}
		if _, _, ok := readOption(askClean(r[:at[0]]), 1); ok {
			top, left, right = i, ansi.StringWidth(r[:at[0]]), ansi.StringWidth(r)
			break
		}
	}
	if top < 0 {
		return false
	}
	var question []string
	for _, l := range lines[:top] {
		if askScroll.MatchString(l) {
			return false
		}
		if l != "" {
			question = append(question, l)
		}
	}
	d.Question = Normalize(question...)
	if d.Question == "" {
		return false
	}

	end, ok := d.readPreviewColumns(rows, top, left, right)
	return ok && d.readPreviewTail(lines[end:])
}

// readPreviewColumns reads the options and the box from the box's top row, whose
// border spans the display cells left to right. end is the first blank row under
// the box and the options.
func (d *AskDialog) readPreviewColumns(rows []string, top, left, right int) (end int, ok bool) {
	var text []string
	closed := false
	marked := 0
	for end = top; end < len(rows); end++ {
		option := strings.TrimRight(rows[end], " ")
		switch {
		case closed:
			if option == "" {
				d.Preview.Text = strings.Join(text, "\n")
				return end, marked == 1
			}
		case end == top:
			option = option[:strings.LastIndex(option, "┌")]
		default:
			if ansi.StringWidth(option) != right {
				return 0, false
			}
			if before, ok := leftOfBorder(option, "│", left); ok && strings.HasSuffix(option, "│") {
				inner := strings.TrimSuffix(option[len(before)+len("│"):], "│")
				text = append(text, strings.TrimRight(strings.TrimPrefix(inner, " "), " "))
				option = before
			} else if before, ok := leftOfBorder(option, "└", left); ok && askBoxBottom.MatchString(option[len(before):]) {
				closed, option = true, before
			} else {
				return 0, false
			}
		}
		l := askClean(option)
		if l == "" {
			continue
		}
		label, cur, ok := readOption(l, len(d.Options)+1)
		if !ok {
			return 0, false
		}
		d.Options = append(d.Options, AskOption{Label: label})
		if cur {
			d.Preview.Highlighted = len(d.Options) - 1
			marked++
		}
	}
	return 0, false
}

// readPreviewTail reads the note, the rule and the chat row. The last option
// keeps a ❯ while the cursor is on the chat row, so the chat row's wins.
func (d *AskDialog) readPreviewTail(lines []string) bool {
	var note []string
	ruled, chat := false, false
	for _, l := range lines {
		switch {
		case l == "":
		case !ruled && isRule(l):
			ruled = true
		case !ruled && note == nil && strings.HasPrefix(l, askNotesLabel):
			note = []string{strings.TrimSpace(strings.TrimPrefix(l, askNotesLabel))}
		case !ruled && note != nil:
			note = append(note, l)
		case ruled && !chat && strings.TrimSpace(strings.TrimPrefix(l, "❯")) == askChatLabel:
			chat = true
			if strings.HasPrefix(l, "❯") {
				d.Cursor = AskCursorChat
			}
		default:
			return false
		}
	}
	if note == nil || !chat {
		return false
	}
	if n := strings.TrimSpace(strings.Join(note, " ")); n != askNoNote {
		d.Preview.Note = n
	}
	if d.Cursor == "" {
		d.Cursor, d.CursorIndex = AskCursorOption, d.Preview.Highlighted
	}
	return true
}
