package tuiclaude

import . "github.com/elentok/gx/testutil/agentfake"

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// askUI is the live state of an AskScreen.
type askUI struct {
	spec    AskScreen
	cur     int // question index; len(Questions) is the review screen
	pos     int // cursor row of the current screen
	checked [][]bool
	typed   []string
	done    []bool
	keys    int
	esc     bool // an Esc was read; a "[" makes it an arrow, a timeout a cancel
	seq     bool // after Esc "["

	notes    map[int]string // the preview layout's note, by question index
	noteOpen bool           // typed keys go into the note
}

func (t *tui) startAskScreen(s *AskScreen) error {
	if s == nil {
		return fmt.Errorf("ActionAskScreen needs AskScreen")
	}
	u := &askUI{spec: *s, done: make([]bool, len(s.Questions)), typed: make([]string, len(s.Questions)), notes: map[int]string{}}
	for _, q := range s.Questions {
		u.checked = append(u.checked, make([]bool, len(q.Options)+1))
	}
	t.askUI = u
	t.dialog = u.rows()
	return t.setStatus(StatusWaiting, "input needed")
}

// askScreenKey takes one key of an open AskScreen.
func (t *tui) askScreenKey(b byte) error {
	u := t.askUI
	switch {
	case u.seq:
		u.seq, u.esc = false, false
		switch b {
		case 'A':
			u.record("up")
			u.move(-1)
		case 'B':
			u.record("down")
			u.move(1)
		}
	case u.esc && b == '[':
		u.seq = true
	case b == EscKey:
		u.esc = true
		go func() {
			time.Sleep(60 * time.Millisecond)
			_ = SendControl(t.ctlPath, Control{Action: ActionAskEscTimeout})
		}()
		return nil
	default:
		u.esc = false
		if err := u.key(t, b); err != nil {
			return err
		}
	}
	return t.redrawAsk()
}

// askEscTimeout turns a lone Esc into a cancel, or leaves the open note field.
func (t *tui) askEscTimeout() error {
	u := t.askUI
	if u == nil || !u.esc || u.seq {
		return nil
	}
	u.esc = false
	u.record("esc")
	if u.noteOpen {
		u.noteOpen = false
		return t.redrawAsk()
	}
	return t.endAsk("cancelled")
}

func (t *tui) redrawAsk() error {
	if t.askUI == nil {
		return nil
	}
	t.dialog = t.askUI.rows()
	t.draw()
	return nil
}

func (t *tui) endAsk(answers any) error {
	u := t.askUI
	t.askUI, t.dialog = nil, nil
	// Before the session turns idle, so an idle one already shows the answers.
	if m, ok := answers.(map[string]string); ok {
		notes := map[string]string{}
		for _, q := range u.spec.Questions {
			notes[q.Question] = m["note: "+q.Question]
		}
		logAnswers(t.transcript, answerLines(u.spec.Questions, m, notes))
	}
	if u.spec.AnswersFile != "" {
		b, _ := json.Marshal(answers)
		if err := os.WriteFile(u.spec.AnswersFile, b, 0o644); err != nil {
			return err
		}
	}
	if u.spec.BusyAfterChat && answers == "chat" {
		return t.setStatus(StatusBusy, "")
	}
	return t.setStatus(StatusIdle, "")
}

func (u *askUI) record(k string) {
	u.keys++
	if u.spec.KeysFile != "" {
		f, err := os.OpenFile(u.spec.KeysFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err == nil {
			fmt.Fprintln(f, k)
			f.Close()
		}
	}
	if n := u.spec.MutateAfterKeys; n > 0 && u.keys == n && u.cur < len(u.spec.Questions) {
		u.spec.Questions[u.cur].Question += " (changed)"
	}
}

func (u *askUI) q() AskQuestion { return u.spec.Questions[u.cur] }
func (u *askUI) review() bool   { return u.cur >= len(u.spec.Questions) }

// other is the row index of "Type something".
func (u *askUI) other() int { return len(u.q().Options) }

// advanceRow is the row of Next/Submit on a multi-select, else -1.
func (u *askUI) advanceRow() int {
	if u.q().MultiSelect {
		return u.other() + 1
	}
	return -1
}

// preview says the current question takes claude's preview layout, which has no
// free-text row.
func (u *askUI) preview() bool {
	q := u.q()
	return !q.MultiSelect && slices.ContainsFunc(q.Options, func(o AskOption) bool { return o.Preview != "" })
}

func (u *askUI) chatRow() int {
	if u.preview() {
		return len(u.q().Options)
	}
	return u.other() + 1 + btoi(u.q().MultiSelect)
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (u *askUI) move(d int) {
	if u.noteOpen {
		return
	}
	last := 1
	if !u.review() {
		last = u.chatRow()
	}
	u.pos = max(0, min(last, u.pos+d))
}

// key takes a byte that is not part of an arrow.
func (u *askUI) key(t *tui, b byte) error {
	if u.review() {
		switch {
		case b == '\r':
			u.record("enter")
			return u.reviewPick(t, u.pos)
		case b == '1' || b == '2':
			u.record(string(b))
			return u.reviewPick(t, int(b-'1'))
		}
		return nil
	}
	if u.noteOpen {
		// Enter in the field is recorded and nothing else: gx must never send it.
		if b == '\r' {
			u.record("enter")
		} else if b >= ' ' {
			u.record(string(b))
			u.notes[u.cur] += string([]byte{b})
		}
		return nil
	}
	m := u.q().MultiSelect
	onOther := !u.preview() && u.pos == u.other()
	switch {
	case b == 'n' && u.preview() && u.pos < u.chatRow():
		u.record("n")
		u.noteOpen = true
	case b == '\r':
		u.record("enter")
		switch {
		case u.pos == u.chatRow():
			return t.endAsk("chat")
		case u.pos == u.advanceRow():
			return u.advance(t)
		case m:
			u.checked[u.cur][u.pos] = !u.checked[u.cur][u.pos]
		case onOther:
			if u.typed[u.cur] != "" {
				return u.advance(t)
			}
		default:
			return u.pickSingle(t, u.pos)
		}
	case b == 0x7f && onOther:
		u.record("backspace")
		if s := u.typed[u.cur]; s != "" {
			_, n := utf8.DecodeLastRuneInString(s)
			u.typed[u.cur] = s[:len(s)-n]
		}
	case onOther && b >= ' ':
		u.record(string(b))
		u.typed[u.cur] += string(b)
		if m {
			u.checked[u.cur][u.pos] = true
		}
	case b >= '0' && b <= '9':
		return u.digit(t, int(b-'0'))
	}
	return nil
}

// digit is the number keys of the table in the research: what a digit does
// depends on single or multi and on the Other row.
func (u *askUI) digit(t *tui, n int) error {
	u.record(fmt.Sprint(n))
	// In the preview layout a digit only moves the cursor.
	if u.preview() {
		if n >= 1 && n <= len(u.q().Options) {
			u.pos = n - 1
		}
		return nil
	}
	m := u.q().MultiSelect
	switch {
	case n == u.other()+2:
		return t.endAsk("chat")
	case n < 1 || n > u.other()+1:
	case n-1 == u.other():
		if m {
			u.checked[u.cur][n-1] = true
		} else {
			u.pos = n - 1
		}
	case m:
		u.checked[u.cur][n-1] = !u.checked[u.cur][n-1]
	default:
		return u.pickSingle(t, n-1)
	}
	return nil
}

func (u *askUI) pickSingle(t *tui, i int) error {
	u.done[u.cur] = true
	u.typed[u.cur] = ""
	for j := range u.checked[u.cur] {
		u.checked[u.cur][j] = j == i
	}
	return u.advance(t)
}

// advance leaves the current question: the next one, the review, or the end.
func (u *askUI) advance(t *tui) error {
	u.done[u.cur] = true
	u.cur++
	u.pos = 0
	if len(u.spec.Questions) == 1 {
		return t.endAsk(u.answers())
	}
	return nil
}

func (u *askUI) reviewPick(t *tui, i int) error {
	if i == 0 {
		return t.endAsk(u.answers())
	}
	return t.endAsk("cancelled")
}

func (u *askUI) answers() map[string]string {
	out := map[string]string{}
	for i, q := range u.spec.Questions {
		var parts []string
		for j, o := range q.Options {
			if u.checked[i][j] {
				parts = append(parts, o.Label)
			}
		}
		if u.typed[i] != "" && (!q.MultiSelect || u.checked[i][len(q.Options)]) {
			parts = append(parts, u.typed[i])
		}
		out[q.Question] = strings.Join(parts, ", ")
		if n := u.notes[i]; n != "" {
			out["note: "+q.Question] = n
		}
	}
	return out
}

// rows draws the screen as claude does.
func (u *askUI) rows() []string {
	if u.spec.Rows != nil {
		return u.spec.Rows
	}
	if u.spec.Panel {
		return PanelDialog(u.dialogRows())
	}
	return u.dialogRows()
}

func (u *askUI) dialogRows() []string {
	if u.review() {
		return u.reviewRows()
	}
	if u.preview() {
		return u.previewRows()
	}
	q := u.q()
	rows := []string{u.tabBar(), "", q.Question}
	cursor := func(i int) string {
		if u.pos == i {
			return "❯ "
		}
		return "  "
	}
	for i, o := range q.Options {
		label := o.Label
		if q.MultiSelect {
			label = checkbox(u.checked[u.cur][i]) + " " + label
		}
		rows = append(rows, fmt.Sprintf("%s%d. %s", cursor(i), i+1, label))
		if o.Description != "" {
			rows = append(rows, "     "+o.Description)
		}
	}
	o := u.other()
	switch {
	case q.MultiSelect && u.typed[u.cur] != "":
		rows = append(rows, fmt.Sprintf("%s%d. %s %s", cursor(o), o+1, checkbox(u.checked[u.cur][o]), u.typed[u.cur]))
	case q.MultiSelect:
		rows = append(rows, fmt.Sprintf("%s%d. %s Type something", cursor(o), o+1, checkbox(u.checked[u.cur][o])))
	case u.typed[u.cur] != "":
		rows = append(rows, fmt.Sprintf("%s%d. %s", cursor(o), o+1, u.typed[u.cur]))
	default:
		rows = append(rows, fmt.Sprintf("%s%d. Type something.", cursor(o), o+1))
	}
	if q.MultiSelect {
		name := "Next"
		if u.cur == len(u.spec.Questions)-1 {
			name = "Submit"
		}
		rows = append(rows, cursor(u.advanceRow())+"   "+name)
	}
	chat := u.chatRow()
	return append(rows,
		"────────────",
		fmt.Sprintf("%s%d. Chat about this", cursor(chat), u.other()+2),
		"",
		"Enter to select · Tab/Arrow keys to navigate · Esc to cancel",
	)
}

// previewRows draws the preview layout: the options beside a box with the
// preview of the option last under the cursor, which keeps its ❯ while the
// cursor is on the chat row.
func (u *askUI) previewRows() []string {
	q := u.q()
	highlighted := min(u.pos, len(q.Options)-1)
	var left []string
	for i, o := range q.Options {
		mark := "  "
		if i == highlighted {
			mark = "❯ "
		}
		left = append(left, fmt.Sprintf("%s%d. %s", mark, i+1, o.Label))
	}
	leftWidth, boxWidth := 0, 0
	for _, l := range left {
		leftWidth = max(leftWidth, ansi.StringWidth(l)+4)
	}
	for _, o := range q.Options {
		for _, l := range strings.Split(o.Preview, "\n") {
			boxWidth = max(boxWidth, ansi.StringWidth(l)+2)
		}
	}
	pad := func(s string, width int) string { return s + strings.Repeat(" ", width-ansi.StringWidth(s)) }
	box := []string{"┌" + strings.Repeat("─", boxWidth) + "┐"}
	for _, l := range strings.Split(q.Options[highlighted].Preview, "\n") {
		box = append(box, "│"+pad(" "+l, boxWidth)+"│")
	}
	box = append(box, "└"+strings.Repeat("─", boxWidth)+"┘")

	// One question has no arrows and no Submit tab.
	bar := " ☐ " + cmpHeader(q, 0)
	if len(u.spec.Questions) > 1 {
		bar = u.tabBar()
	}
	rows := []string{bar, "", q.Question, ""}
	for i := range max(len(left), len(box)) {
		var l, b string
		if i < len(left) {
			l = left[i]
		}
		if i < len(box) {
			b = box[i]
		}
		rows = append(rows, strings.TrimRight(pad(l, leftWidth)+b, " "))
	}
	chat := "  Chat about this"
	if u.pos == u.chatRow() {
		chat = "❯ Chat about this"
	}
	rows = append(rows, "")
	note := u.notes[u.cur]
	if note == "" {
		note = "press n to add notes"
	}
	label := "Notes: "
	for _, l := range strings.Split(ansi.Wordwrap(note, noteWidth, ""), "\n") {
		rows = append(rows, strings.Repeat(" ", leftWidth)+label+l)
		label = strings.Repeat(" ", len(label))
	}
	rows = append(rows, "", "────────────", chat, "")
	const footer = "Enter to select · ↑/↓ to navigate · n to add notes · "
	switch {
	case !u.noteOpen:
		return append(rows, footer+"Esc to cancel")
	case u.spec.Panel: // claude has less width beside the panel and wraps
		return append(rows, strings.TrimRight(footer, " "), "ctrl+g to edit in Vim · Esc to cancel")
	}
	return append(rows, footer+"ctrl+g to edit in Vim · Esc to cancel")
}

// noteWidth is where the fake wraps a note.
const noteWidth = 40

func checkbox(on bool) string {
	if on {
		return "[✔]"
	}
	return "[ ]"
}

func (u *askUI) tabBar() string {
	bar := "←  "
	for i, q := range u.spec.Questions {
		mark := "☐"
		if u.done[i] {
			mark = "☒"
		}
		bar += mark + " " + cmpHeader(q, i) + "  "
	}
	return bar + "✔ Submit  →"
}

func cmpHeader(q AskQuestion, i int) string {
	if q.Header != "" {
		return q.Header
	}
	return fmt.Sprintf("Q%d", i+1)
}

func (u *askUI) reviewRows() []string {
	rows := []string{u.tabBar(), "", "Review your answers", ""}
	answers := u.answers()
	for _, q := range u.spec.Questions {
		rows = append(rows, " ● "+q.Question, "   → "+answers[q.Question])
	}
	cursor := func(i int) string {
		if u.pos == i {
			return "❯ "
		}
		return "  "
	}
	rows = append(rows, "")
	old := u.spec.ReviewLayout == ReviewLayoutOld
	if old {
		rows = append(rows, "Ready to submit your answers?")
	}
	rows = append(rows, cursor(0)+"1. Submit answers", cursor(1)+"2. Cancel")
	switch {
	case old:
		rows = append(rows, "", "Enter to select · Tab/Arrow keys to navigate · Esc to cancel")
	case u.spec.ReviewLayout == ReviewLayoutUnreadable:
		rows = append(rows, "", "Press any key to continue")
	}
	return rows
}
