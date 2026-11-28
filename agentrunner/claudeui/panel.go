package claudeui

import (
	"regexp"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

const (
	panelBorder     = "│"
	panelHeaderRows = 3
)

// panelHeader matches the border of claude's diff side panel followed by its
// header: the close mark or the change count.
var panelHeader = regexp.MustCompile(panelBorder + ` *(✕ *$|\d+ files? changed|No changes this session)`)

// CutPanel removes the diff side panel claude draws beside a dialog, so no
// dialog row ends in the panel's text. rows must be the whole visible screen.
// It cuts only when certain: the header is in the top rows and the border sits
// in the same display cell on every row. Otherwise rows come back unchanged, so
// an idle screen (the panel stops above the input box) stays as it is.
func CutPanel(rows []string) []string {
	cell := -1
	for _, row := range rows[:min(panelHeaderRows, len(rows))] {
		if m := panelHeader.FindStringIndex(row); m != nil {
			cell = ansi.StringWidth(row[:m[0]])
			break
		}
	}
	if cell < 0 {
		return rows
	}
	out := make([]string, len(rows))
	for i, row := range rows {
		left, ok := leftOfBorder(row, panelBorder, cell)
		if !ok {
			return rows
		}
		out[i] = strings.TrimRight(left, " ")
	}
	return out
}

// HasPanel reports whether the dialog readers cut a diff side panel off rows.
func HasPanel(rows []string) bool { return !slices.Equal(CutPanel(rows), rows) }

// leftOfBorder is row up to the border glyph in display cell cell; ok is false
// when none sits there.
func leftOfBorder(row, border string, cell int) (left string, ok bool) {
	for at := 0; ; at += len(border) {
		i := strings.Index(row[at:], border)
		if i < 0 {
			return "", false
		}
		at += i
		if w := ansi.StringWidth(row[:at]); w >= cell {
			return row[:at], w == cell
		}
	}
}
