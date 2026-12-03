package tuiclaude

import . "github.com/elentok/gx/testutil/agentfake"

import (
	"os"
	"strings"
	"time"
)

// Local-command events, one per line of TUILocalCommandsPath.
const (
	eventCompactStart = "compact-start"
	eventCompactDone  = "compact-done"
	eventModelSaved   = "model-saved"
	eventModelKept    = "model-kept"
	eventHelpClosed   = "help-closed"
)

const (
	dialogModel = "/model"
	dialogHelp  = "/help"

	compactDoneStdout = "Compacted (ctrl+o to see full summary)"
	modelSavedResult  = "Set model to Haiku 5.5"
	modelKeptResult   = "Kept model as Haiku 5.5"
	helpClosedResult  = "Help dialog dismissed"
)

// localEcho is the row claude draws for a command it ran locally: the prompt
// glyph on a grey chip at column 0, then the command in white. The bytes are
// the ones claude paints under COLORTERM=truecolor; the other colour depths
// follow the same switch as the input box.
func localEcho(command string) string {
	if !colorEnabled() {
		return "❯ " + command
	}
	switch os.Getenv("COLORTERM") {
	case "truecolor", "24bit":
		return "\x1b[38;2;153;153;153;48;2;55;55;55m❯\x1b[39m \x1b[38;2;255;255;255m" + command + "\x1b[39m"
	}
	return "\x1b[38;5;246;48;5;237m❯\x1b[39m \x1b[38;5;231m" + command + "\x1b[39m"
}

// localCommands are the commands claude runs itself (/model, /help, /compact),
// and the modes that upset a "/" draft.
type localCommands struct {
	t *tui
	// dialog is the /model or /help dialog that is open ("" for none); it takes
	// every key until it closes.
	dialog string
	// compact is the running /compact, nil when none runs.
	compact *compactRun
	// landed are the rows of a finished local command, drawn above the box
	// until the next submitted prompt.
	landed []string
	// undecidedNext arms the undecided mode for the next "/" draft; undecided
	// is it active (see ActionUndecided).
	undecidedNext, undecided bool
	// dropDraftNext arms ActionDropDraft.
	dropDraftNext bool
}

func newLocalCommands(t *tui) localCommands { return localCommands{t: t} }

func (l *localCommands) log(event string) error {
	f, err := os.OpenFile(TUILocalCommandsPath(l.t.opts.home, l.t.opts.sessionID), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(event + "\n")
	return err
}

// opensLocalDialog reports whether text is a bare /model or /help. Its launch
// record is not written: a local command's records come when it ends.
func opensLocalDialog(text string) bool {
	return text == dialogModel || text == dialogHelp
}

// openDialog draws the /model or /help dialog. The session stays idle:
// that is the worst case, gx sees a promptable session and could type.
func (l *localCommands) openDialog(command string) {
	l.dialog = command
	l.t.draw()
}

func (l *localCommands) dialogRows() []string {
	rows := []string{localEcho(l.dialog), BoxRule()}
	if l.dialog == dialogModel {
		return append(rows,
			"  Select model",
			"  Switch between Claude models. Applies to this session and future Claude Code sessions.",
			"    1.  Default (recommended)",
			"    2.  Opus 5.5",
			"    3.  Sonnet 5.5",
			"    4.  Fable 5.2",
			"  ❯ 5.  Haiku 5.5 ✔",
			"",
			"  s to use this session only · Enter to save · Esc to cancel",
		)
	}
	return append(rows,
		"  Help  General   Commands   Custom commands",
		"",
		"  Claude understands your codebase, makes edits with your permission, and executes commands.",
		"  Type / to see the available commands.",
		"",
		"  ←/→ to switch · Esc to close",
	)
}

// dialogKey takes one key of an open dialog. Esc closes it, Enter saves
// the highlighted model; every other key is ignored.
func (l *localCommands) dialogKey(key byte) error {
	command := l.dialog
	switch {
	case key == EscKey:
		result, event := helpClosedResult, eventHelpClosed
		if command == dialogModel {
			result, event = modelKeptResult, eventModelKept
		}
		return l.closeDialog(result, event)
	case key == '\r' && command == dialogModel:
		return l.closeDialog(modelSavedResult, eventModelSaved)
	}
	return nil
}

// closeDialog lands the command: its transcript records are written only
// now, and its echo and result stay above the box.
func (l *localCommands) closeDialog(result, event string) error {
	command := l.dialog
	l.dialog = ""
	l.landed = []string{localEcho(command), "  ⎿  " + result}
	if err := l.log(event); err != nil {
		return err
	}
	if err := l.t.writeCommandOutput(command, result); err != nil {
		return err
	}
	l.t.draw()
	return nil
}

// compactRows is the frame of a running /compact: the box stays, empty.
func (l *localCommands) compactRows() []string {
	return []string{
		localEcho(l.compact.command),
		"✢ Compacting conversation… (1s · ↓ 54 tokens)",
		BoxRule(),
		"❯ ",
		BoxRule(),
		"  ⏵⏵ auto mode on (shift+tab to cycle) · esc to interrupt",
	}
}

// startCompact marks the turn that is about to go busy as a compaction. With
// TUICompactDurationEnv it ends by itself, otherwise only a control ends it.
func (l *localCommands) startCompact(command string) error {
	l.compact = &compactRun{command: command}
	if err := l.log(eventCompactStart); err != nil {
		return err
	}
	if d := l.t.opts.compactDuration; d > 0 {
		ctlPath := l.t.ctlPath
		time.AfterFunc(d, func() { _ = SendControl(ctlPath, Control{Action: ActionFinish}) })
	}
	return nil
}

// finishCompact lands a running compaction; it does nothing when none runs.
func (l *localCommands) finishCompact() error {
	c := l.compact
	if c == nil {
		return nil
	}
	l.compact = nil
	l.landed = []string{"✻ Conversation compacted", localEcho(c.command), "  ⎿  " + compactDoneStdout}
	if err := l.log(eventCompactDone); err != nil {
		return err
	}
	return l.t.writeCommandOutput(c.command, compactDoneStdout)
}

type compactRun struct{ command string }

// undecidedRows is a frame the box reader cannot decide on: no box, and our
// text on a row that is neither the echo nor a menu row. A menu row is
// whitespace then "/", so the text follows a word.
func (l *localCommands) undecidedRows() []string {
	return []string{colored("✻ Welcome to Claude Code"), "", "  draft: " + l.t.typed.String()}
}

// dropDraft empties a "/" draft once, when ActionDropDraft armed it.
func (l *localCommands) dropDraft() bool {
	if !l.dropDraftNext || !strings.HasPrefix(l.t.typed.String(), "/") {
		return false
	}
	l.dropDraftNext = false
	l.t.typed.Reset()
	l.t.pastes = nil
	return true
}

// armUndecided activates the undecided mode when the draft is a "/" command.
func (l *localCommands) armUndecided() bool {
	if l.undecidedNext && strings.HasPrefix(l.t.typed.String(), "/") {
		l.undecidedNext, l.undecided = false, true
	}
	return l.undecided
}
