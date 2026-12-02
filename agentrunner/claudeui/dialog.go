package claudeui

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// optionRow matches a numbered dialog option, with or without the ❯ cursor.
var optionRow = regexp.MustCompile(`^(?:❯\s*)?(\d+)\.\s+(.*)$`)

// readOptions reads the numbered options at the top of rows. A row indented to
// the label column of the option above, with no number, is that option's
// wrapped label and joins it. The first row that is neither stops the list;
// blank rows are skipped.
func readOptions(rows []string) (options []string, cursor int) {
	cursor = -1
	textCol := 0
	for _, row := range rows {
		t := strings.TrimSpace(row)
		if t == "" {
			continue
		}
		indent := utf8.RuneCountInString(row) - utf8.RuneCountInString(strings.TrimLeft(row, " \t"))
		if m := optionRow.FindStringSubmatchIndex(t); m != nil && t[m[2]:m[3]] == strconv.Itoa(len(options)+1) {
			if strings.HasPrefix(t, "❯") {
				cursor = len(options)
			}
			textCol = indent + utf8.RuneCountInString(t[:m[4]])
			options = append(options, strings.TrimSpace(t[m[4]:]))
			continue
		}
		if len(options) > 0 && indent >= textCol && !isRule(t) && !isDashRule(t) && !isHintRow(t) {
			options[len(options)-1] = Normalize(options[len(options)-1], t)
			continue
		}
		break
	}
	return options, cursor
}

// isHintRow reports whether t is a key hint claude prints under an option,
// which is not part of the label.
func isHintRow(t string) bool {
	return strings.HasPrefix(t, "shift+tab ") || strings.HasPrefix(t, "ctrl+")
}

// headerAndBody reads the title and body between the last rule above the
// question row q and the question.
func headerAndBody(rows []string, q int) (header, body string) {
	start := 0
	for i := q - 1; i >= 0; i-- {
		if isRule(rows[i]) {
			start = i + 1
			break
		}
	}
	var lines []string
	for _, row := range rows[start:q] {
		t := strings.TrimSpace(row)
		switch {
		case t == "", isDashRule(t), strings.HasPrefix(t, "Tip:"), strings.HasPrefix(t, "cwd:"):
		case header == "":
			header = Normalize(t)
		default:
			lines = append(lines, t)
		}
	}
	return header, Normalize(lines...)
}

// countdown is the time left in claude's auto-block warning ("will
// automatically block this request in 1:19"). It ticks every second, so it
// stays out of the ID.
var countdown = regexp.MustCompile(`(automatically block this request in) \d+:\d{2}`)

func dialogID(header, body string) string {
	body = countdown.ReplaceAllString(body, "$1")
	sum := sha256.Sum256([]byte(header + "\n" + body))
	return hex.EncodeToString(sum[:8])
}

// DialogKind says what a dialog read by ReadDialog asks.
type DialogKind string

const (
	DialogUnreadable DialogKind = ""
	DialogPermission DialogKind = "permission"
	DialogPlan       DialogKind = "plan"
)

// DialogView is any numbered-option dialog on screen, whatever its header.
// The zero value (Kind DialogUnreadable) means no such dialog was found.
type DialogView struct {
	Kind     DialogKind
	Header   string
	Body     string
	Question string
	Options  []string
	// Cursor is the 0-based index of the option the ❯ cursor is on, or -1.
	Cursor int
	// PlainYes is true when option 1 is exactly "Yes".
	PlainYes bool
	// ID is a hash of Header and Body only, so it survives a changed cwd line,
	// tip line, footer, terminal width and the auto-block countdown. Empty when unreadable.
	ID string
}

// Approvable is the one rule for when gx may press Enter on this dialog from a
// card or the command line: anything else could grant more than "this once" or
// approve a plan. The header does not matter.
func (v DialogView) Approvable() bool {
	return v.Kind == DialogPermission && v.Cursor == 0 && v.PlainYes
}

// PlanQuestionPrefix starts the question line of a plan approval dialog.
const PlanQuestionPrefix = "Claude has written up a plan"

const planQuestionPrefix = PlanQuestionPrefix

func isQuestionRow(t string) bool {
	return (strings.HasPrefix(t, "Do you want") && strings.HasSuffix(t, "?")) ||
		(strings.HasPrefix(t, planQuestionPrefix) && strings.HasSuffix(t, "?"))
}

// ReadDialog reads the last question line on screen plus the numbered options
// under it. It needs no footer row and applies no header limit; Approvable
// decides whether the dialog may be approved. The layout is not a stable
// contract and changes between claude releases.
func ReadDialog(rows []string) DialogView {
	rows = CutPanel(rows)
	q := -1
	for i := len(rows) - 1; i >= 0; i-- {
		if isQuestionRow(strings.TrimSpace(rows[i])) {
			q = i
			break
		}
	}
	if q < 0 {
		return DialogView{}
	}

	options, cursor := readOptions(rows[q+1:])
	if len(options) == 0 {
		return DialogView{}
	}

	header, body := headerAndBody(rows, q)
	kind := DialogPermission
	if strings.HasPrefix(strings.TrimSpace(rows[q]), planQuestionPrefix) {
		kind = DialogPlan
	}
	return DialogView{
		Kind:     kind,
		Header:   header,
		Body:     body,
		Question: Normalize(rows[q]),
		Options:  options,
		Cursor:   cursor,
		PlainYes: options[0] == "Yes",
		ID:       dialogID(header, body),
	}
}

// PlanFilePath is the plan file the footer of a plan dialog names ("ctrl+g to
// edit in Vim · ~/.claude/plans/x.md"), or "" with none. A narrow screen wraps
// the path onto the row below.
func PlanFilePath(rows []string) string {
	rows = CutPanel(rows)
	for i := len(rows) - 1; i >= 0; i-- {
		t := strings.TrimSpace(rows[i])
		if !strings.HasPrefix(t, "ctrl+g to edit in") {
			continue
		}
		_, path, _ := strings.Cut(t, "·")
		path = strings.TrimSpace(path)
		if path == "" && i+1 < len(rows) {
			path = strings.TrimSpace(rows[i+1])
		}
		return path
	}
	return ""
}

// isDashRule reports whether row is a ╌ separator around a diff or command.
func isDashRule(row string) bool {
	return strings.Contains(row, "╌╌╌") && strings.Trim(row, "╌ ") == ""
}
