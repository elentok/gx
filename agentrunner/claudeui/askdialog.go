package claudeui

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// AskCursor says which row of an AskDialog the ❯ cursor is on.
type AskCursor string

const (
	AskCursorOption  AskCursor = "option"  // AskDialog.Options[Index]
	AskCursorAdvance AskCursor = "advance" // the unnumbered Next/Submit row
	AskCursorChat    AskCursor = "chat"    // "Chat about this"
)

// AskTab is one question tab in the dialog's tab bar.
type AskTab struct {
	Label    string
	Answered bool // ☒ rather than ☐
}

// AskOption is one numbered row of the question list.
type AskOption struct {
	Label       string // first row of the label
	Description string // indented rows under the label, including wrapped label rows
	Checked     bool   // multi-select [✔]
	// Other is the free-text row ("Type something."); once typed its Label is
	// the typed text. It is always the last numbered option.
	Other bool
}

// AskReviewItem is one answered question on the review screen.
type AskReviewItem struct {
	Question string
	Answer   string
}

// AskDialog is a parsed Claude AskUserQuestion screen: one question, or the
// review screen. Parsing sends nothing.
type AskDialog struct {
	Tabs        []AskTab
	SubmitTab   bool // the "✔ Submit" tab is in the bar
	Review      bool
	Question    string
	Multi       bool
	Options     []AskOption // on the review screen: "Submit answers", "Cancel"
	Advance     string      // "Next" or "Submit" on a multi-select, else ""
	ChatNumber  int         // digit of "Chat about this", 0 when absent
	Cursor      AskCursor
	CursorIndex int // option index when Cursor is AskCursorOption
	ReviewItems []AskReviewItem
	Preview     *AskPreview // non-nil when the question uses the preview layout
	ID          string      // hash of the question block, stable across answers, notes and cursor moves
}

var (
	askNumbered = regexp.MustCompile(`^(❯)?\s*(\d+)\.\s+(.*)$`)
	askCheckbox = regexp.MustCompile(`^\[( |✔)\]\s*(.*)$`)
	askScroll   = regexp.MustCompile(`^[↑↓]\s`)
	askTabSplit = regexp.MustCompile(`\s{2,}`)
)

const (
	askReviewTitle  = "Review your answers"
	askReviewPrompt = "Ready to submit your answers?"
	askChatLabel    = "Chat about this"
)

// ParseAskDialog reads the AskUserQuestion dialog off the screen rows. It reads
// the tab-bar layouts and the titled single-question layout, which has an
// "Ask · <title>" row in place of the tab bar. ok is false for any layout it
// cannot read with certainty: an unknown footer, rows hidden behind ↑/↓ scroll
// markers, no ❯ row in view, or a broken preview box. Only a review screen may
// have no footer, and then its "Cancel" row must be the last.
func ParseAskDialog(rows []string) (d AskDialog, ok bool) {
	rows = CutPanel(rows)
	lines := make([]string, len(rows))
	for i, r := range rows {
		lines[i] = askClean(r)
	}

	bar, end, footed, titled := askFrame(lines)
	switch {
	case bar < 0:
		return AskDialog{}, false
	case titled:
		// The title becomes the one synthetic tab.
		d.Tabs = []AskTab{{Label: strings.TrimSpace(strings.TrimPrefix(lines[bar], askTitlePrefix))}}
	case !d.readTabs(lines[bar]):
		return AskDialog{}, false
	}

	body := lines[bar+1 : end]
	switch footer := Normalize(lines[end:]...); {
	// The review and preview variants of the titled layout are not known.
	case titled:
		ok = askListInView(body) && d.readQuestion(body)
	// Before the rest: a preview may hold any text, the review title or ↑ rows included.
	case footed && strings.Contains(footer, askNotesHint):
		ok = d.readPreview(rows[bar+1:end], body, footer)
	case !askListInView(body):
	case !footed || strings.Contains(strings.Join(body, "\n"), askReviewTitle):
		ok = d.readReview(body, footed)
	default:
		ok = d.readQuestion(body)
	}
	if !ok || d.Cursor == "" {
		return AskDialog{}, false
	}
	d.ID = d.id()
	return d, true
}

const (
	askTitlePrefix  = "Ask · "
	askTitledFooter = "↑/↓ to navigate · Enter to select"
)

// AskDialogText is the normalized text from the screen's lowest question tab bar
// down, or "" with none. Unlike ParseAskDialog it accepts any layout below the
// bar. Rows above it are scrollback, which may echo an answered question.
func AskDialogText(rows []string) string {
	rows = CutPanel(rows)
	for i := len(rows) - 1; i >= 0; i-- {
		if isTabBar(askClean(rows[i])) {
			return Normalize(rows[i:]...)
		}
	}
	return ""
}

// askListInView says a ❯ row shows and no row hides behind a scroll marker.
func askListInView(body []string) bool {
	cursorSeen := false
	for _, l := range body {
		if askScroll.MatchString(l) {
			return false
		}
		if strings.HasPrefix(l, "❯") {
			cursorSeen = true
		}
	}
	return cursorSeen
}

// askClean drops the "│ " gutter claude draws at narrow widths and the
// surrounding space.
func askClean(row string) string {
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(row), "│"))
}

// askFrame finds the row that heads the dialog (-1 when it finds no dialog) and
// the end of its body. That row is the tab bar or, when titled, the title row of
// the layout with no tab bar, which is looked for only when no tab bar is found.
func askFrame(lines []string) (bar, end int, footed, titled bool) {
	if bar, end, footed = askTabFrame(lines); bar >= 0 {
		return bar, end, footed, false
	}
	bar, end = askTitledFrame(lines)
	return bar, end, true, true
}

// askTabFrame finds the tab bar. A footed dialog ends at its footer. A review
// screen with no footer ends at its "2. Cancel" row, and its tab bar is the one
// right above the title: the scrollback above may quote another.
func askTabFrame(lines []string) (bar, end int, footed bool) {
	last := prevText(lines, len(lines))
	if last >= 0 {
		if label, _, ok := readOption(lines[last], 2); ok && label == "Cancel" {
			for i := last - 1; i >= 0; i-- {
				if lines[i] == askReviewTitle {
					if above := prevText(lines, i); above >= 0 && isTabBar(lines[above]) {
						return above, last + 1, false
					}
					break
				}
			}
			return -1, 0, false
		}
	}
	for end = len(lines) - 1; end >= 0; end-- {
		if strings.HasPrefix(lines[end], "Enter to select") {
			break
		}
	}
	if end < 0 || !askFooterKnown(lines[end:]) {
		return -1, 0, false
	}
	return slices.IndexFunc(lines[:end], isTabBar), end, true
}

// askTitledFrame finds the titled layout: a rule, an "Ask · <title>" row, the
// question and the list, then the arrow footer.
func askTitledFrame(lines []string) (title, end int) {
	for end = len(lines) - 1; end >= 0; end-- {
		if strings.HasPrefix(lines[end], askTitledFooter) {
			break
		}
	}
	if end < 0 || !strings.Contains(Normalize(lines[end:]...), "Esc to cancel") {
		return -1, 0
	}
	for i := end - 1; i > 0; i-- {
		if above := prevText(lines, i); strings.HasPrefix(lines[i], askTitlePrefix) && above >= 0 && isRule(lines[above]) {
			return i, end
		}
	}
	return -1, 0
}

// prevText is the index of the last non-empty line before i, or -1.
func prevText(lines []string, i int) int {
	for i--; i >= 0 && lines[i] == ""; i-- {
	}
	return i
}

func isTabBar(line string) bool {
	line = strings.TrimLeft(line, "← ")
	return strings.HasPrefix(line, "☐") || strings.HasPrefix(line, "☒")
}

// askFooterKnown accepts the footer, wrapped over several rows, and the extra
// hints claude appends ("ctrl+g to edit in Vim", the auto-continue countdown).
func askFooterKnown(rows []string) bool {
	text := Normalize(rows...)
	return strings.HasPrefix(text, "Enter to select") && strings.Contains(text, "Esc to cancel")
}

func (d *AskDialog) readTabs(bar string) bool {
	for _, tok := range askTabSplit.Split(strings.Trim(bar, "← →"), -1) {
		switch {
		case tok == "✔ Submit":
			d.SubmitTab = true
		case strings.HasPrefix(tok, "☐ "), strings.HasPrefix(tok, "☒ "):
			d.Tabs = append(d.Tabs, AskTab{Label: strings.TrimSpace(tok[len("☐"):]), Answered: strings.HasPrefix(tok, "☒")})
		default:
			return false
		}
	}
	return len(d.Tabs) > 0
}

// readOption reads a numbered row expected to carry number n.
func readOption(l string, n int) (label string, cursor, ok bool) {
	m := askNumbered.FindStringSubmatch(l)
	if m == nil || m[2] != strconv.Itoa(n) {
		return "", false, false
	}
	return strings.TrimSpace(m[3]), m[1] != "", true
}

func (d *AskDialog) readQuestion(body []string) bool {
	var question []string
	i := 0
	for ; i < len(body); i++ {
		if _, _, ok := readOption(body[i], 1); ok {
			break
		}
		if body[i] != "" {
			question = append(question, body[i])
		}
	}
	d.Question = Normalize(question...)
	if d.Question == "" || i == len(body) {
		return false
	}

	var desc []string
	flush := func() {
		if n := len(d.Options); n > 0 {
			d.Options[n-1].Description = Normalize(desc...)
		}
		desc = nil
	}
	rule := -1
	for ; i < len(body) && rule < 0; i++ {
		l := body[i]
		if label, cur, ok := readOption(l, len(d.Options)+1); ok {
			flush()
			opt := AskOption{Label: label}
			if m := askCheckbox.FindStringSubmatch(label); m != nil {
				opt.Checked, opt.Label = m[1] == "✔", m[2]
				d.Multi = len(d.Options) == 0 || d.Multi
			}
			d.Options = append(d.Options, opt)
			if cur {
				d.Cursor, d.CursorIndex = AskCursorOption, len(d.Options)-1
			}
			continue
		}
		switch t := strings.TrimSpace(strings.TrimPrefix(l, "❯")); {
		case l == "":
		case isRule(l):
			rule = i
		case d.Multi && len(desc) == 0 && (t == "Next" || t == "Submit"):
			d.Advance = t
			if strings.HasPrefix(l, "❯") {
				d.Cursor = AskCursorAdvance
			}
		default:
			desc = append(desc, t)
		}
	}
	flush()
	if len(d.Options) == 0 {
		return false
	}
	d.Options[len(d.Options)-1].Other = true

	if rule < 0 {
		return true
	}
	for _, l := range body[rule+1:] {
		if l == "" {
			continue
		}
		label, cur, ok := readOption(l, len(d.Options)+1)
		if !ok || label != askChatLabel || d.ChatNumber != 0 {
			return false
		}
		d.ChatNumber = len(d.Options) + 1
		if cur {
			d.Cursor = AskCursorChat
		}
	}
	return true
}

// readReview reads both review layouts. The footed one asks askReviewPrompt
// above its options; the other goes straight to them. Either way the prompt is
// the dialog's Question.
func (d *AskDialog) readReview(body []string, footed bool) bool {
	d.Review = true
	var item *AskReviewItem
	inAnswer := false
	i := 0
	for ; i < len(body) && !strings.HasPrefix(body[i], askReviewPrompt); i++ {
		if label, _, ok := readOption(body[i], 1); ok && label == "Submit answers" {
			break
		}
		switch t := body[i]; {
		case t == "" || t == askReviewTitle:
		case item == nil && strings.HasPrefix(t, "⚠"):
		case strings.HasPrefix(t, "●"):
			d.ReviewItems = append(d.ReviewItems, AskReviewItem{Question: Normalize(strings.TrimPrefix(t, "●"))})
			item, inAnswer = &d.ReviewItems[len(d.ReviewItems)-1], false
		case item == nil:
			return false
		case strings.HasPrefix(t, "→"):
			item.Answer, inAnswer = Normalize(strings.TrimPrefix(t, "→")), true
		case inAnswer:
			item.Answer = Normalize(item.Answer, t)
		default:
			item.Question = Normalize(item.Question, t)
		}
	}
	if i < len(body) && strings.HasPrefix(body[i], askReviewPrompt) {
		i++
	} else if footed {
		return false
	}
	d.Question = askReviewPrompt
	for _, l := range body[i:] {
		if l == "" {
			continue
		}
		label, cur, ok := readOption(l, len(d.Options)+1)
		if !ok {
			return false
		}
		d.Options = append(d.Options, AskOption{Label: label})
		if cur {
			d.Cursor, d.CursorIndex = AskCursorOption, len(d.Options)-1
		}
	}
	return len(d.Options) == 2 && d.Options[0].Label == "Submit answers" && d.Options[1].Label == "Cancel"
}

// id hashes the question block: tab labels, question, option labels and
// descriptions. Answers, checkmarks, the typed Other text and the cursor are
// left out so the id survives them.
func (d *AskDialog) id() string {
	parts := []string{strconv.FormatBool(d.Review), d.Question}
	for _, t := range d.Tabs {
		parts = append(parts, t.Label)
	}
	for _, o := range d.Options {
		if o.Other && !d.Review {
			parts = append(parts, "other")
			continue
		}
		parts = append(parts, o.Label, o.Description)
	}
	for _, it := range d.ReviewItems {
		parts = append(parts, it.Question)
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:8])
}
