package agentfake

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/elentok/gx/agentrunner/codexui"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/transcript"
)

// TUIEnv, set to "1", makes a test binary that calls TUIClaude from its
// TestMain act as interactive claude on a PTY.
const TUIEnv = "GX_AGENTFAKE_TUI"

// Launch knobs for the TUI fake. They are env vars rather than controls
// because they act before the fake's first status write, before a test could
// send anything.
const (
	// TUITrustEnv, set to "1", shows the trust dialog as claude does: "No,
	// exit" selected first, arrows move the cursor, Enter picks.
	TUITrustEnv = "GX_AGENTFAKE_TUI_TRUST"
	// TUITrustFileEnv, a path, shows the same dialog to a launch that finds
	// that file, so a test can ask it of one new session in a running fixture.
	TUITrustFileEnv = "GX_AGENTFAKE_TUI_TRUST_FILE"
	// TUITrustDropKeyEnv, set to "1", drops the first key at the trust
	// dialog, as claude does with one typed before it reads input.
	TUITrustDropKeyEnv = "GX_AGENTFAKE_TUI_TRUST_DROP_KEY"
	// TUINoPidFileEnv, set to "1", never writes the pid status file.
	TUINoPidFileEnv = "GX_AGENTFAKE_TUI_NO_PID_FILE"
	// TUIMouseEnv, set to "1", runs in the alternate screen with SGR mouse
	// reporting on, as claude does, and counts the wheel events it reads on
	// screen. An Esc then only interrupts as part of a sequence.
	TUIMouseEnv = "GX_AGENTFAKE_TUI_MOUSE"
	// TUIDraftEnv, when not empty, seeds the input with that draft and draws
	// the input row as claude does: a styled marker, and a dim placeholder while
	// empty, so a draft check can decide.
	TUIDraftEnv = "GX_AGENTFAKE_TUI_DRAFT"
	// TUIClearLeavesIEnv, set to "1", makes the first clear key leave a lone "i"
	// in the input; the second clears it.
	TUIClearLeavesIEnv = "GX_AGENTFAKE_TUI_CLEAR_LEAVES_I"
	// TUIClearIgnoredEnv, set to "1", makes every clear key do nothing and
	// leaves the screen unchanged: a hung pane.
	TUIClearIgnoredEnv = "GX_AGENTFAKE_TUI_CLEAR_IGNORED"
	// TUIRedrawDelayEnv, a Go duration, redraws the screen that long after a
	// typed key or clear key, as a real agent does: a screen read right after
	// the key still shows the old rows.
	TUIRedrawDelayEnv = "GX_AGENTFAKE_TUI_REDRAW_DELAY"
	// TUIHangLaunchesEnv, "<n>:<counter file>", hangs the first n launches that
	// share the counter file: the pane echoes typed text but takes neither
	// Enter nor a clear key, so the screen stops changing. Later launches are
	// healthy. The file counts launches across the fake's processes.
	TUIHangLaunchesEnv = "GX_AGENTFAKE_TUI_HANG_LAUNCHES"
	// TUIVimWedgeEnv, "<INSERT|NORMAL>:<n>:<counter file>", wedges the first n
	// launches that share the counter file: once idle the pane draws that vim
	// footer below the input and takes no key at all, as the hung panes did.
	// Later launches are healthy.
	TUIVimWedgeEnv = "GX_AGENTFAKE_TUI_VIM_WEDGE"
	// TUIIgnoreEditorModeEnv, set to "1", starts every launch in vim INSERT
	// (the "-- INSERT --" footer at idle) although --settings carried
	// editorMode normal, as a person's vim setting beating the override does.
	// Keys still work.
	TUIIgnoreEditorModeEnv = "GX_AGENTFAKE_TUI_IGNORE_EDITOR_MODE"
	// TUIRegistryDelayEnv, a Go duration, keeps the skill registry empty for
	// that long after start: a skill prompt typed earlier is an unknown command.
	TUIRegistryDelayEnv = "GX_AGENTFAKE_TUI_REGISTRY_DELAY"
	// TUIUnknownSkillEnv, set to "1", makes every skill prompt an unknown
	// command: the pane draws "Unknown command: /<skill>" and the transcript
	// gets a system record and no user record.
	TUIUnknownSkillEnv = "GX_AGENTFAKE_TUI_UNKNOWN_SKILL"
	// TUIUnknownUntilInstalledEnv, set to "1", makes a skill prompt an unknown
	// command until $HOME/.claude/skills/<skill>/SKILL.md exists: a registry that
	// learns the skill once gx has refreshed the install.
	TUIUnknownUntilInstalledEnv = "GX_AGENTFAKE_TUI_UNKNOWN_UNTIL_INSTALLED"
	// TUIUnknownUntilFileEnv, a path, makes a skill prompt an unknown command
	// until that file exists: a registry that stays broken however often gx
	// refreshes, until a test fixes it.
	TUIUnknownUntilFileEnv = "GX_AGENTFAKE_TUI_UNKNOWN_UNTIL_FILE"
	// TUIPromptLogEnv, a path, gets one JSON line {"cwd","text","session"} per
	// prompt the session receives at idle; ReadPromptLog reads it back.
	TUIPromptLogEnv = "GX_AGENTFAKE_TUI_PROMPT_LOG"
	// TUIRefuseFileEnv, a path, makes a rate-limited session refuse its next
	// prompt again for as long as that file exists.
	TUIRefuseFileEnv = "GX_AGENTFAKE_TUI_REFUSE_FILE"
	// TUINoTurnEnv, set to "1", leaves the agent idle after a skill prompt: no
	// turn, no transcript record.
	TUINoTurnEnv = "GX_AGENTFAKE_TUI_NO_TURN"
	// TUILaunchRecordEnv makes a skill prompt's first transcript record the
	// user record claude writes for the command. On by default; "0" turns it off.
	TUILaunchRecordEnv = "GX_AGENTFAKE_TUI_LAUNCH_RECORD"
	// TUIPasteOverEnv, a character count, makes a skill prompt longer than
	// that a paste, as real claude takes a long typed input: the first user
	// record is a <pasted_content> record with queueSkipSlashCommands, not the
	// <command-name> record, so the skill never runs. "<chars>:<n>:<counter
	// file>" pastes only the first n launches that share the counter file.
	TUIPasteOverEnv = "GX_AGENTFAKE_TUI_PASTE_OVER"
	// TUIPlainScreenEnv, set to "1", draws the plain "> " screen instead of the
	// input box claudeui.InputBox recognises.
	TUIPlainScreenEnv = "GX_AGENTFAKE_TUI_PLAIN_SCREEN"
	// TUIClassifierOutageEnv, set to a count, makes that many turns fail as claude
	// does when the auto-mode classifier is down: the turn ends on a "no verdict"
	// tool error and the ticket is not worked. A later prompt works it.
	TUIClassifierOutageEnv = "GX_AGENTFAKE_TUI_CLASSIFIER_OUTAGE"
	// TUICompactDurationEnv, a Go duration, ends a running /compact by itself
	// after that long. Without it only ActionFinish ends the compaction.
	TUICompactDurationEnv = "GX_AGENTFAKE_TUI_COMPACT_DURATION"
	// TUIUndecidedEnv, set to "1", arms ActionUndecided at launch.
	TUIUndecidedEnv = "GX_AGENTFAKE_TUI_UNDECIDED"
	// TUISwallowEnterEnv, a count, makes that many Enters from launch do
	// nothing, draft kept, as ActionSwallowEnter does.
	TUISwallowEnterEnv = "GX_AGENTFAKE_TUI_SWALLOW_ENTER"
	// TUIDropTypedEnv, set to "1", drops every typed character before it
	// reaches the input box, so a typed prompt never shows.
	TUIDropTypedEnv = "GX_AGENTFAKE_TUI_DROP_TYPED"
)

// TUILocalCommandsPath logs one line per local-command event of the TUI fake
// running sessionID under home: compact-start, compact-done, model-saved,
// model-kept and help-closed.
func TUILocalCommandsPath(home, sessionID string) string {
	return filepath.Join(home, ".claude", "agentfake", sessionID+".localcmds")
}

// ReadTUILocalCommands is the events logged at TUILocalCommandsPath, in order.
func ReadTUILocalCommands(home, sessionID string) []string {
	raw, err := os.ReadFile(TUILocalCommandsPath(home, sessionID))
	if err != nil {
		return nil
	}
	return strings.Fields(string(raw))
}

// UnknownCommandText is what claude draws, and records, for a skill it doesn't know.
func UnknownCommandText(skill string) string { return "Unknown command: " + skill }

// PermissionPromptPrefix, at the start of a submitted prompt, makes the TUI
// fake ask permission to run the rest of the prompt as a Bash command, with no
// control needed.
const PermissionPromptPrefix = "fakeclaude:permission "

// PermissionCommand is the Bash command a BehaviourPermission worker asks to run.
const PermissionCommand = "rg fixture"

// BashPermissionDialog is the screen rows of a Bash permission prompt for command.
func BashPermissionDialog(command string) []string {
	return []string{
		"────────────────────",
		"Bash command",
		"  " + command,
		"Do you want to proceed?",
		"❯ 1. Yes",
		"  2. No",
		"Esc to cancel",
	}
}

// CodexApprovalDialog is the screen rows of Codex's shell command approval for
// command. An empty command leaves a dialog gx cannot read.
func CodexApprovalDialog(command string) []string {
	return []string{
		"  " + codexui.Title,
		"",
		"  Environment: local",
		"",
		"  $ " + command,
		"",
		"› 1. Yes, proceed (y)",
		"  2. No, and tell Codex what to do differently (esc)",
		"",
		"  " + CodexApprovalFooter,
	}
}

// CodexApprovalFooter is the last row of CodexApprovalDialog, so a screen that
// shows it shows the whole dialog.
const CodexApprovalFooter = "Press enter to confirm or esc to cancel"

// PlanDialog is Claude's plan approval for the plan in planPath. options are
// the numbered rows; the real dialog lists three, the last "Tell Claude what to
// change".
func PlanDialog(planPath string, options ...string) []string {
	rows := []string{
		"────────────────────",
		" Ready to code?",
		" Here is Claude's plan:",
		" - [ ] a step shown on screen",
		"────────────────────",
		" Claude has written up a plan and is ready to execute. Would you like to proceed?",
	}
	for i, o := range options {
		cursor := "  "
		if i == 0 {
			cursor = "❯ "
		}
		rows = append(rows, fmt.Sprintf(" %s%d. %s", cursor, i+1, o))
	}
	return append(rows, "", " ctrl+g to edit in Vim · "+planPath)
}

// WrappedPermissionDialog is a Bash permission prompt whose second option wraps
// onto a second row and grants a standing permission.
func WrappedPermissionDialog(command string) []string {
	return []string{
		"────────────────────",
		"Bash command",
		"  " + command,
		"Do you want to proceed?",
		"❯ 1. Yes",
		"  2. Yes, and don't ask again for this command in",
		"     /some/long/project/path",
		"  3. No",
		"Esc to cancel",
	}
}

// The panel screen's size, and the display cell its border sits in.
const (
	panelScreenRows = 50
	panelBorderCell = 110
)

// PanelDialog is a full screen showing dialog at its bottom with the diff side
// panel beside it, as claude draws it: the header in the top rows and the
// border on every row. A dialog row wider than the left column is not wrapped.
func PanelDialog(dialog []string) []string {
	rows := make([]string, panelScreenRows)
	copy(rows[panelScreenRows-len(dialog):], dialog)
	for i, row := range rows {
		beside := ""
		switch i {
		case 0:
			beside = strings.Repeat(" ", 40) + "✕"
		case 1:
			beside = "1 file changed"
		case 3:
			beside = "hello.txt"
		}
		rows[i] = row + strings.Repeat(" ", panelBorderCell-ansi.StringWidth(row)) + "│" + beside
	}
	return rows
}

// AskDialogRows is the screen of Claude's AskUserQuestion dialog for one
// single-select question: its tab bar, numbered options with the cursor on the
// first, the free-text row, the chat row and the footer.
func AskDialogRows(question string, options ...string) []string {
	rows := []string{"←  ☐ Q  ✔ Submit  →", "", question}
	for i, o := range options {
		cursor := "  "
		if i == 0 {
			cursor = "❯ "
		}
		rows = append(rows, fmt.Sprintf("%s%d. %s", cursor, i+1, o), "     about "+o)
	}
	return append(rows,
		fmt.Sprintf("  %d. Type something.", len(options)+1),
		"────────────",
		fmt.Sprintf("  %d. Chat about this", len(options)+2),
		"",
		"Enter to select · Tab/Arrow keys to navigate · Esc to cancel",
	)
}

// QuestionMenuDialog is the screen rows of a question menu: a numbered choice
// list that is not an approvable permission card.
func QuestionMenuDialog() []string {
	return []string{
		"────────────────────",
		"Question",
		"  Which option should the fake worker take?",
		"Do you want option A or option B?",
		"❯ 1. Option A",
		"  2. Option B",
		"Esc to cancel",
	}
}

// Pid status file values, as real claude writes them.
const (
	StatusBusy    = "busy"
	StatusIdle    = "idle"
	StatusWaiting = "waiting"
	StatusShell   = "shell"
)

// PidFile is the shape of claude's ~/.claude/sessions/<pid>.json, limited to
// the fields gx reads plus the ones that identify the process. Status is
// absent while starting; WaitingFor is absent unless Status is waiting.
type PidFile struct {
	Pid             int    `json:"pid"`
	SessionID       string `json:"sessionId"`
	Cwd             string `json:"cwd"`
	StartedAt       int64  `json:"startedAt"`
	ProcStart       string `json:"procStart"`
	Version         string `json:"version"`
	Kind            string `json:"kind"`
	Entrypoint      string `json:"entrypoint"`
	Status          string `json:"status,omitempty"`
	WaitingFor      string `json:"waitingFor,omitempty"`
	UpdatedAt       int64  `json:"updatedAt"`
	StatusUpdatedAt int64  `json:"statusUpdatedAt,omitempty"`
}

// PidFilePath is where claude running as pid under home writes its status.
func PidFilePath(home string, pid int) string {
	return filepath.Join(home, ".claude", "sessions", strconv.Itoa(pid)+".json")
}

// pidPathFor is PidFilePath, moved under CLAUDE_CONFIG_DIR when it is set, as
// real claude does.
func PidPathFor(home string, pid int) string {
	if dir, err := harness.ClaudeSessionsDirIn(os.Environ()); err == nil {
		return filepath.Join(dir, strconv.Itoa(pid)+".json")
	}
	return PidFilePath(home, pid)
}

// tuiTranscriptPath is transcript.PathIn, moved under CLAUDE_CONFIG_DIR when
// it is set, as real claude does.
func TUITranscriptPath(home, cwd, sessionID string) string {
	if dir, err := harness.ClaudeProjectsDirIn(os.Environ()); err == nil {
		return filepath.Join(dir, transcript.Slugify(cwd), sessionID+".jsonl")
	}
	return transcript.PathIn(home, cwd, sessionID)
}

// TUIControlPath is the side-channel FIFO of the TUI fake running sessionID
// under home. Controls never travel on the PTY, so typed input stays exactly
// what the runner sent.
func TUIControlPath(home, sessionID string) string {
	return filepath.Join(home, ".claude", "agentfake", sessionID+".ctl")
}

// TUIInputPath logs every key the TUI fake running sessionID under home read
// off its terminal.
func TUIInputPath(home, sessionID string) string {
	return filepath.Join(home, ".claude", "agentfake", sessionID+".in")
}

// TUIAckPath logs one byte per control the TUI fake running sessionID under
// home has handled.
func TUIAckPath(home, sessionID string) string {
	return filepath.Join(home, ".claude", "agentfake", sessionID+".ack")
}

// TUIArgsPath holds the argv (a JSON array) the TUI fake running sessionID
// under home was started with.
func TUIArgsPath(home, sessionID string) string {
	return filepath.Join(home, ".claude", "agentfake", sessionID+".args")
}

// ReadTUIArgs is the argv the TUI fake running sessionID under home was
// started with.
func ReadTUIArgs(home, sessionID string) ([]string, error) {
	data, err := os.ReadFile(TUIArgsPath(home, sessionID))
	if err != nil {
		return nil, err
	}
	var args []string
	return args, json.Unmarshal(data, &args)
}

// TUILaunchLogPath logs the argv of every launch of sessionID under home, one
// JSON array per line, where TUIArgsPath keeps only the last.
func TUILaunchLogPath(home, sessionID string) string {
	return filepath.Join(home, ".claude", "agentfake", sessionID+".launches")
}

// ReadTUILaunches is the argv of each launch of sessionID under home, in order.
func ReadTUILaunches(home, sessionID string) ([][]string, error) {
	return ReadLaunches(TUILaunchLogPath(home, sessionID))
}

// TUIReleasePath is the file whose existence releases a held launch (see
// ModelHold) of sessionID under home.
func TUIReleasePath(home, sessionID string) string {
	return filepath.Join(home, ".claude", "agentfake", sessionID+".release")
}

// ReportedModel is the model the TUI fake reports on its replies when it was
// started without --model; StaleModel makes it exit at once, as claude does
// for a model it no longer knows.
const (
	ReportedModel = "claude-fake-1"
	StaleModel    = "stale-model"
)

// SendTUIControl writes c to the side channel of the TUI fake running
// sessionID under home, waiting for the fake to create it and then to handle
// c. The control FIFO and the PTY's keys reach the fake on separate paths, so
// a key sent before the ack can beat the control. ActionExit gets no ack.
func SendTUIControl(home, sessionID string, c Control) error {
	ackPath := TUIAckPath(home, sessionID)
	var handled int64
	if st, err := os.Stat(ackPath); err == nil {
		handled = st.Size()
	}
	ctlPath := TUIControlPath(home, sessionID)
	if err := SendControlWhenReady(func() (string, bool) {
		_, err := os.Stat(ctlPath)
		return ctlPath, err == nil
	}, c); err != nil {
		return err
	}
	if c.Action == ActionExit {
		return nil
	}
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		if st, err := os.Stat(ackPath); err == nil && st.Size() > handled {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("agentfake: control %s not handled", c.Action)
		}
	}
}
