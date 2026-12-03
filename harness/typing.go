package harness

import (
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"unicode"

	"github.com/elentok/gx/agentrunner"
)

// Codex is the codex harness's name (see codexHarness and LookupTyping).
const Codex agentrunner.Kind = "codex"

// InputState is what a screen read says about the agent's input box.
type InputState int

const (
	// InputUndecided is a read that can't tell, such as one with no styling.
	InputUndecided InputState = iota
	InputEmpty
	InputNotEmpty
)

// Typing is the part of a harness that the typing paths call: they never look
// at an agent's screen themselves.
type Typing interface {
	// InputIsEmpty reads the input box from styled rows (ANSI SGR
	// sequences kept). The placeholder is told apart from a draft by its dim
	// style, never by its words, so a read without styling is InputUndecided.
	InputIsEmpty(styledRows []string) InputState
	// ClearKey is the key a full clear repeats.
	ClearKey() string
	// InterruptKey is the one key that ends a Working turn and keeps the
	// session.
	InterruptKey() string
	// ReadyToType runs before any typed text and reports whether typing can
	// start; false means give up. It may press keys and re-read through io.
	ReadyToType(io TypingIO) bool
	// InputPresses is how many `i` keys ReadyToType pressed in session, so a
	// later check can tell gx's `i` from a draft.
	InputPresses(session string) int
	// SubmitKey is the key that sends typed text; working says a turn runs.
	SubmitKey(working bool) string
	// PastesText reports whether text goes in as one paste whatever its
	// length, because typed keys would split it.
	PastesText(text string) bool
}

// TypingIO is how a ready-to-type step reads the agent's screen and presses
// keys, whichever runner owns the session. Rows may be styled or plain.
type TypingIO struct {
	Rows     func() ([]string, error)
	SendKeys func(keys string) error
	// Session keys the probe's per-session memory (the id Launch or Resume was
	// given). Log and Caller are optional: no Log logs nothing.
	Session string
	Log     *slog.Logger
	Caller  string
}

func (io TypingIO) log(msg string) {
	if io.Log != nil {
		io.Log.Info("vim probe: "+msg, "caller", io.Caller, "session", io.Session)
	}
}

// logUnknown logs an unknown result with a capture of the screen.
func (io TypingIO) logUnknown(msg string) {
	if io.Log == nil {
		return
	}
	rows, _ := io.Rows()
	io.Log.Warn("vim probe: unknown, not typing: "+msg, "caller", io.Caller, "session", io.Session, "screen", strings.Join(rows, "\n"))
}

// LookupTyping returns the typing rules for kind.
func LookupTyping(kind agentrunner.Kind) (Typing, error) {
	switch kind {
	case Claude:
		return claudeHarness{}, nil
	case Codex:
		return codexTyping{codexInput}, nil
	}
	return nil, fmt.Errorf("no typing rules for %q", kind)
}

const ctrlU = "\x15"

// ClaudeTyping is the typing rules of the claude harness, the only one the
// server and the PTY runner type into.
func ClaudeTyping() Typing { return claudeHarness{} }

// ClaudeTypingIn is ClaudeTyping reading claude's config from env (see
// LookupEnv).
func ClaudeTypingIn(env []string) Typing { return claudeHarness{env: env} }

// markerTyping is the typing part shared by harnesses whose input row starts
// with a marker rune.
type markerTyping struct {
	marker string
	bold   bool
}

var (
	claudeInput = markerTyping{marker: "❯"}
	codexInput  = markerTyping{marker: "›", bold: true}
)

func (m markerTyping) InputIsEmpty(styledRows []string) InputState {
	return inputState(styledRows, m)
}

func (markerTyping) ClearKey() string { return ctrlU }

func (claudeHarness) InputIsEmpty(styledRows []string) InputState {
	return claudeInput.InputIsEmpty(styledRows)
}

func (claudeHarness) ClearKey() string { return claudeInput.ClearKey() }

func (claudeHarness) InterruptKey() string { return "\x03" }

func (claudeHarness) SubmitKey(bool) string { return "\r" }

func (claudeHarness) PastesText(string) bool { return false }

type codexTyping struct{ markerTyping }

// WaitsForImageChips reports whether a pasted image path is replaced with
// an image chip before the rest of the prompt can be typed. Codex leaves
// the pasted path in the composer.
func WaitsForImageChips(typing Typing) bool {
	_, codex := typing.(codexTyping)
	return !codex
}

func (codexTyping) ReadyToType(TypingIO) bool { return true }

func (codexTyping) InputPresses(string) int { return 0 }

// InterruptKey is Esc: Codex reads Ctrl+C as quit when idle and as an
// interrupt when busy, so Esc is the one safe key.
func (codexTyping) InterruptKey() string { return "\x1b" }

// SubmitKey is Tab while a turn runs, which queues the text until it ends.
func (codexTyping) SubmitKey(working bool) string {
	if working {
		return "\t"
	}
	return "\r"
}

// PastesText: Codex runs with paste-burst detection off, so a newline typed as
// a key would submit.
func (codexTyping) PastesText(text string) bool { return strings.Contains(text, "\n") }

// lastInputRow is the index of the last row that starts with the marker (bold
// when m.bold), or -1.
func lastInputRow(rows []string, m markerTyping) int {
	start := -1
	for i, row := range rows {
		cells := parseCells(row)
		if len(cells) > 0 && string(cells[0].r) == m.marker && (!m.bold || cells[0].style.bold) {
			start = i
		}
	}
	return start
}

// inputState decides from the styling of the text after the last input row's
// marker and of the draft rows that continue it.
func inputState(rows []string, m markerTyping) InputState {
	styled := false
	for _, row := range rows {
		if strings.Contains(row, "\x1b[") {
			styled = true
			break
		}
	}
	if !styled {
		return InputUndecided
	}
	start := lastInputRow(rows, m)
	if start < 0 {
		return InputUndecided
	}
	if tornFrame(plain(rows[start])) {
		return InputUndecided
	}
	// The first row's text follows the marker; a multi-line draft continues on
	// rows indented under it, up to the first row that isn't.
	first := parseCells(rows[start])[1:]
	if hasDraftText(first) {
		return InputNotEmpty
	}
	// A placeholder shows only in an empty input, so the rows under it are not
	// draft rows. Codex's undimmed footer is indented like one.
	if hasPlaceholderText(first) {
		return InputEmpty
	}
	for _, row := range rows[start+1:] {
		if text := plain(row); !strings.HasPrefix(text, "  ") || isBorder(text) {
			break
		}
		if hasDraftText(parseCells(row)) {
			return InputNotEmpty
		}
	}
	return InputEmpty
}

// tornFrame reports whether the input row carries Claude's startup header or
// logo, which means the read caught a frame mid-paint. Neither is a draft.
func tornFrame(row string) bool {
	return strings.ContainsRune(row, '█') || strings.Contains(row, "Claude Code v")
}

// isBorder reports whether row holds only box-drawing runes and spaces, such as
// a table line left on screen where the input box's bottom rule belongs. Ctrl+U
// can't remove it, so it must not read as a draft.
func isBorder(row string) bool {
	row = strings.TrimSpace(row)
	return row != "" && strings.IndexFunc(row, func(r rune) bool {
		return !unicode.IsSpace(r) && (r < '\u2500' || r > '\u257f')
	}) < 0
}

// hasDraftText reports whether cells hold a visible rune that is neither dim
// nor reverse video. Reverse video is the cursor block, which sits on the
// first placeholder rune or past the end of a draft. Any space counts as
// blank: Claude draws a no-break space after its marker.
func hasDraftText(cells []cell) bool {
	for _, c := range cells {
		if !unicode.IsSpace(c.r) && !c.style.dim && !c.style.reverse {
			return true
		}
	}
	return false
}

// hasPlaceholderText reports whether cells hold a visible dim rune.
func hasPlaceholderText(cells []cell) bool {
	for _, c := range cells {
		if !unicode.IsSpace(c.r) && c.style.dim {
			return true
		}
	}
	return false
}

type sgr struct{ bold, dim, reverse bool }

type cell struct {
	r     rune
	style sgr
}

// PlainRows strips the SGR styling from styled screen rows.
func PlainRows(rows []string) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = plain(r)
	}
	return out
}

func plain(row string) string {
	var sb strings.Builder
	for _, c := range parseCells(row) {
		sb.WriteRune(c.r)
	}
	return sb.String()
}

// parseCells splits a row into runes with the SGR state each was drawn in.
// Other escape sequences are dropped.
func parseCells(row string) []cell {
	var cells []cell
	var st sgr
	rs := []rune(row)
	for i := 0; i < len(rs); i++ {
		if rs[i] != '\x1b' || i+1 >= len(rs) || rs[i+1] != '[' {
			cells = append(cells, cell{rs[i], st})
			continue
		}
		j := i + 2
		for j < len(rs) && (rs[j] < '@' || rs[j] > '~') {
			j++
		}
		if j < len(rs) && rs[j] == 'm' {
			st = applySGR(st, string(rs[i+2:j]))
		}
		i = j
	}
	return cells
}

func applySGR(st sgr, params string) sgr {
	if params == "" {
		return sgr{}
	}
	parts := strings.Split(params, ";")
	for i := 0; i < len(parts); i++ {
		n, _ := strconv.Atoi(parts[i])
		switch n {
		case 38, 48, 58:
			// Colour arguments are not flags: 2;R;G;B or 5;N.
			if i+1 >= len(parts) {
				return st
			}
			i++
			if m, _ := strconv.Atoi(parts[i]); m == 2 {
				i += 3
			} else {
				i++
			}
		case 0:
			st = sgr{}
		case 1:
			st.bold = true
		case 2:
			st.dim = true
		case 7:
			st.reverse = true
		case 22:
			st.bold, st.dim = false, false
		case 27:
			st.reverse = false
		}
	}
	return st
}
