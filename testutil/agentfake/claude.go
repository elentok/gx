package agentfake

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/elentok/gx/claudedoctor"
	"github.com/elentok/gx/testutil/claudefake"
)

// ClaudeEnv, set to "1", makes a test binary that calls Claude from its
// TestMain act as `claude -p` speaking stream-json.
const ClaudeEnv = "GX_AGENTFAKE_CLAUDE"

// Actions a Control message asks the fake claude to take.
const (
	// ActionFinish ends the current turn (or /compact) with a result.
	ActionFinish = "finish"
	// ActionBlock waits on a permission prompt gx did not send.
	ActionBlock = "block"
	// ActionRedraw replaces the waiting TUI fake's dialog rows with Dialog and
	// reports no status.
	ActionRedraw = "redraw"
	// ActionRateLimit reports a rejected rate limit resetting at ResetsAt.
	ActionRateLimit = "ratelimit"
	// ActionStall leaves every later prompt unstarted, and on the TUI fake a
	// dialog open on Esc.
	ActionStall = "stall"
	// ActionBackground starts (Running) or ends a background task.
	ActionBackground = "background"
	// ActionShell ends the turn like ActionFinish but writes the pid status
	// `shell`, as claude does while a background task runs (TUI fake only).
	ActionShell = "shell"
	// ActionFast makes the TUI fake's next turn start and end at once, so a
	// poll of its pid file sees no busy edge; only the OSC reports show it.
	ActionFast = "fast"
	// ActionDialog makes the TUI fake open a dialog on the next "/" command,
	// as /help does.
	ActionDialog = "dialog"
	// ActionBusy makes the TUI fake's next "/" command start a turn that stays
	// busy until ActionFinish, ActionBlock or ActionExit. Unlike ActionStall,
	// the prompt is accepted.
	ActionBusy = "busy"
	// ActionHoldTurns keeps every later plain chat turn of the TUI fake busy
	// until ActionFinish, as ChatSlowMarker does for the one prompt naming it.
	ActionHoldTurns = "holdturns"
	// ActionArmPrompt makes the TUI fake take a later chat prompt starting with
	// Message without writing it to the transcript. It stays busy, or, with
	// Reply set, writes that reply and goes idle, or with Run set, runs it and
	// goes idle, or with Exit set, exits with Code.
	ActionArmPrompt = "armprompt"
	// ActionUndecided makes the TUI fake's next "/" draft submit leave its text
	// in the input, swallow every Enter after it and draw a frame with no box
	// and our text on a row that is neither the echo nor a menu row, so the box
	// reader cannot decide.
	ActionUndecided = "undecided"
	// ActionDropDraft makes the TUI fake's next "/" draft submit empty the input
	// box: no turn starts and no record is written.
	ActionDropDraft = "drop-draft"
	// ActionUnknownSkill makes the TUI fake answer every later skill prompt as an
	// unknown command, as TUIUnknownSkillEnv does from launch.
	ActionUnknownSkill = "unknownskill"
	// ActionAPIError makes the TUI fake append the transcript line claude
	// writes for a failed API call: Error, Status and Message say which. The
	// headless fake ends its turn with Error and Status instead.
	ActionAPIError = "apierror"
	// ActionModel makes the TUI fake report Model on every later reply, as a
	// session does after the user switches model with /model.
	ActionModel = "model"
	// ActionUsage makes the fake report a context count of Tokens: the TUI fake
	// appends an assistant line whose usage holds it, the Codex fake's next
	// finished turn reports it.
	ActionUsage = "usage"
	// ActionCommandOutput makes the TUI fake answer the next "/" command as a
	// built-in one: it writes the command line, claude's caveat line and a
	// stdout line holding Message (empty for a command with no output).
	ActionCommandOutput = "commandoutput"
	// ActionIgnoreAllow makes the TUI fake ignore Enter on a dialog, so the
	// dialog stays open.
	ActionIgnoreAllow = "ignoreallow"
	// ActionToolUse makes the TUI fake append one assistant tool_use line per
	// entry of ToolCalls, with no tool_result, and go busy: the calls are in
	// flight until ActionFinish.
	ActionToolUse = "tooluse"
	// ActionBackgroundAgent makes the TUI fake run a background agent. The next
	// Ctrl+C stops it and shows claude's exit warning for a while, and another
	// one inside that window quits. WarnAfter paints the warning that much later.
	ActionBackgroundAgent = "backgroundagent"
	// ActionAskQuestion makes the TUI fake run the settings' PreToolUse hook
	// for AskUserQuestion with Ask as its call, busy while the hook holds.
	// Esc sends the hook SIGTERM.
	ActionAskQuestion = "askquestion"
	// ActionAskScreen makes the TUI fake open the AskUserQuestion dialog in
	// AskScreen with no hook: a screen that takes arrows, digits, Enter, Esc
	// and typed text and records them. ActionAskEscTimeout is the fake's own
	// end of an Esc that no "[" followed.
	ActionAskScreen     = "askscreen"
	ActionAskEscTimeout = "askesctimeout"
	// The Codex fake's scripted events. ActionToolCall runs Tool (default
	// "Bash") with Command through its PreToolUse hooks; ActionPermission asks
	// approval for Command through its PermissionRequest hooks; ActionTokenCount
	// writes a rate-limit sample at UsedPercent; ActionCompact writes a compacted
	// line; ActionTaskError ends the turn with the error Message and Error.
	ActionToolCall   = "toolcall"
	ActionPermission = "permission"
	// ActionPermissionScreen is ActionPermission with no hook run: only the
	// screen dialog shows, the rows of Dialog when set (a dialog gx cannot read).
	ActionPermissionScreen = "permissionscreen"
	ActionTokenCount       = "tokencount"
	ActionCompact          = "compact"
	ActionTaskError        = "taskerror"
	// ActionQuestion makes the Codex fake open the request_user_input call in
	// Question; ActionQuestionShow draws the overlay of a Quiet one.
	ActionQuestion     = "question"
	ActionQuestionShow = "questionshow"
)

// Control stands in for what real claude does on its own. It travels on the
// agent's stdin like a prompt, so the fake handles it in order with gx's
// messages and the test never has to wait for the fake to catch up.
type Control struct {
	Action   string `json:"action"`
	ResetsAt int64  `json:"resets_at,omitempty"`
	Running  bool   `json:"running,omitempty"`
	// WaitingFor is the dialog an ActionBlock shows on the TUI fake.
	WaitingFor string `json:"waiting_for,omitempty"`
	// Dialog is the screen rows an ActionBlock shows on the TUI fake in place
	// of its bare "Do you want to proceed?" prompt, for a test that needs a
	// dialog claudeui can parse.
	Dialog []string `json:"dialog,omitempty"`
	// FinishOnAllow makes Enter on the ActionBlock dialog of the TUI fake leave
	// it idle instead of busy, for a block that interrupts no turn.
	FinishOnAllow bool `json:"finish_on_allow,omitempty"`
	// Code is the exit code of the TUI fake and the fake program, for ActionExit
	// and an ActionArmPrompt with Exit.
	Code int `json:"code,omitempty"`
	// Exit makes an ActionArmPrompt exit the TUI fake.
	Exit bool `json:"exit,omitempty"`
	// State, Kind and Message are the OSC 7501 report an ActionReport makes
	// the fake program write.
	State   string `json:"state,omitempty"`
	Kind    string `json:"kind,omitempty"`
	Message string `json:"message,omitempty"`
	// Reply is the answer text of an ActionArmPrompt.
	Reply string `json:"reply,omitempty"`
	// Run is a script an ActionArmPrompt runs with sh in place of a reply, with
	// the worker config's Env and its gx binary as $GX, before going idle.
	Run string `json:"run,omitempty"`
	// Title is the OSC 0 title an ActionTitle makes the fake program set.
	Title string `json:"title,omitempty"`
	// Output is the raw terminal output an ActionWrite makes the fake program
	// write, such as a mode switch or a terminal query.
	Output string `json:"output,omitempty"`
	// ConversationID is the id an ActionConversation makes the fake program
	// report.
	ConversationID string `json:"conversation_id,omitempty"`
	// Error and Status are the claude error kind (such as "rate_limit" or
	// "authentication_error") and HTTP status of an ActionAPIError line; its
	// text is Message.
	Error  string `json:"error,omitempty"`
	Status int    `json:"status,omitempty"`
	// Subagent makes the headless fake's ActionAPIError a subagent's error.
	Subagent bool `json:"subagent,omitempty"`
	// Stamp is the timestamp of an ActionAPIError line; zero means now.
	Stamp time.Time `json:"stamp,omitzero"`
	// AskScreen is the dialog an ActionAskScreen opens.
	AskScreen *AskScreen `json:"ask_screen,omitempty"`
	// Model is the model an ActionModel makes the TUI fake report.
	Model string `json:"model,omitempty"`
	// Tokens is the context count an ActionUsage reports.
	Tokens int `json:"tokens,omitempty"`
	// WarnAfter delays the exit warning of an ActionBackgroundAgent.
	WarnAfter time.Duration `json:"warn_after,omitempty"`
	// Tool and Command describe an ActionToolCall or ActionPermission of the
	// Codex fake.
	Tool    string `json:"tool,omitempty"`
	Command string `json:"command,omitempty"`
	// Question is the call an ActionQuestion opens.
	Question *QuestionCall `json:"question,omitempty"`
	// Ask is the AskUserQuestion call an ActionAskQuestion runs the hook for.
	Ask *AskCall `json:"ask,omitempty"`
	// ToolCalls are the calls an ActionToolUse leaves in flight, oldest first.
	ToolCalls []ToolCall `json:"tool_calls,omitempty"`
	// Count and Depth shape the tree an ActionDescendants spawns.
	Count int `json:"count,omitempty"`
	Depth int `json:"depth,omitempty"`
	// UsedPercent is the primary rate-limit use an ActionTokenCount writes.
	UsedPercent float64 `json:"used_percent,omitempty"`
}

const controlType = "agentfake_control"

// fifoOpenWait bounds how long SendControl waits for the agent to open its end
// of the FIFO.
var fifoOpenWait = 5 * time.Second

// openFIFOWriter opens the FIFO at path for writing without blocking. A plain
// O_WRONLY open waits forever when the agent has died, so a test that races an
// agent's exit would hang until the package timeout; ENXIO means no reader yet.
func openFIFOWriter(path string) (*os.File, error) {
	for deadline := time.Now().Add(fifoOpenWait); ; time.Sleep(10 * time.Millisecond) {
		fd, err := syscall.Open(path, syscall.O_WRONLY|syscall.O_NONBLOCK, 0)
		if err == nil {
			return os.NewFile(uintptr(fd), path), nil
		}
		if err != syscall.ENXIO || time.Now().After(deadline) {
			return nil, &os.PathError{Op: "open", Path: path, Err: err}
		}
	}
}

// SendControl writes c to the agent's stdin FIFO. One write of a short line
// is atomic, so it never interleaves with gx's own writes.
func SendControl(stdin string, c Control) error {
	f, err := openFIFOWriter(stdin)
	if err != nil {
		return err
	}
	defer f.Close()
	data, err := json.Marshal(struct {
		Type string `json:"type"`
		Control
	}{controlType, c})
	if err != nil {
		return err
	}
	_, err = f.Write(append(data, '\n'))
	return err
}

// Claude runs the fake claude over stdin and stdout and exits.
func Claude() {
	go exitWithParent()
	flag := "--session-id"
	if slices.Contains(os.Args, "--resume") {
		flag = "--resume"
	}
	sessionID := os.Args[slices.Index(os.Args, flag)+1]
	init, err := initEvent(sessionID)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := runClaude(os.Stdin, os.Stdout, init); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

// exitWithParent ends the fake once the process that started it is gone. It
// talks over pipes, so unlike the pty-hosted fakes nothing hangs up on it when
// a test binary is killed before its cleanup, and it would otherwise wait on
// its stdin FIFO forever.
func exitWithParent() {
	parent := os.Getppid()
	for range time.Tick(200 * time.Millisecond) {
		if os.Getppid() != parent {
			os.Exit(1)
		}
	}
}

// initEvent is the doctor's recorded init event, re-keyed to sessionID.
func initEvent(sessionID string) (string, error) {
	src, err := claudedoctor.FixtureSource()
	if err != nil {
		return "", err
	}
	rec, err := src.Session("init")
	if err != nil {
		return "", err
	}
	var e map[string]any
	if err := json.Unmarshal(rec.Events[0], &e); err != nil {
		return "", err
	}
	e["session_id"] = sessionID
	data, err := json.Marshal(e)
	return string(data), err
}

type message struct {
	Type      string `json:"type"`
	UUID      string `json:"uuid"`
	RequestID string `json:"request_id"`
	Message   struct {
		Content string `json:"content"`
	} `json:"message"`
	// Response is gx's answer to a permission request.
	Response struct {
		RequestID string `json:"request_id"`
		Response  struct {
			Behavior string `json:"behavior"`
			Message  string `json:"message"`
		} `json:"response"`
	} `json:"response"`
	Control
}

func runClaude(in io.Reader, out io.Writer, init string) error {
	emit := func(lines ...string) {
		for _, l := range lines {
			fmt.Fprintln(out, l)
		}
	}
	lifecycle := func(uuid, state string) string {
		return fmt.Sprintf(`{"type":"command_lifecycle","command_uuid":%q,"state":%q}`, uuid, state)
	}

	var (
		initSent, stalled, compacting bool
		// cmd is the gx command whose turn is running.
		cmd string
		// queue holds the gx commands claude accepted behind the running turn.
		queue []string
		// dialog makes the next "/" command open a dialog, as /help does.
		dialog bool
		// failed counts the failing turns, to give each its own uuid.
		failed int
	)
	sendInit := func() {
		if !initSent {
			emit(init)
			initSent = true
		}
	}
	startCmd := func(uuid string) {
		cmd = uuid
		emit(lifecycle(cmd, "started"))
		sendInit()
		emit(`{"type":"assistant","message":{"content":[{"type":"text","text":"ok"}]}}`)
	}
	closeTurn := func(result ...string) {
		emit(result...)
		if cmd != "" {
			emit(lifecycle(cmd, "completed"))
			cmd = ""
		}
		if len(queue) > 0 {
			next := queue[0]
			queue = queue[1:]
			startCmd(next)
		}
	}
	endTurn := func(subtype string) {
		closeTurn(fmt.Sprintf(`{"type":"result","subtype":%q}`, subtype))
	}
	// finishTurn ends a turn the model answered, with the error the claudefake
	// login scripts, if any.
	finishTurn := func() error {
		failure, isError, err := claudefake.TurnError()
		if err != nil || !isError {
			if err == nil {
				endTurn("success")
			}
			return err
		}
		failed++
		lines, err := errorTurnLines(failure, failureID(failed))
		if err != nil {
			return err
		}
		closeTurn(lines...)
		return nil
	}

	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64*1024), 10*1024*1024)
	for scanner.Scan() {
		var msg message
		if err := json.Unmarshal(scanner.Bytes(), &msg); err != nil {
			return fmt.Errorf("bad stdin line %q: %w", scanner.Text(), err)
		}
		switch msg.Type {
		case "user":
			// The agent's own record of what it received, for tests to read back.
			text, _ := json.Marshal(msg.Message.Content)
			emit(fmt.Sprintf(`{"type":"agentfake_received","text":%s}`, text))
			if stalled {
				continue
			}
			switch content := msg.Message.Content; {
			case content == "/compact":
				// Claude runs /compact without a command lifecycle.
				emit(`{"type":"system","subtype":"status","status":"compacting"}`)
				compacting = true
			case strings.HasPrefix(content, "/") && !strings.HasPrefix(content, "/gx-"):
				// Most "/" commands run with no turn and no lifecycle event; a
				// gx skill command starts one, like any prompt.
				sendInit()
				switch {
				case dialog:
					dialog = false
					emit(`{"type":"system","subtype":"session_state_changed","state":"requires_action"}`)
				case content == "/clear":
					emit(lifecycle(msg.UUID, "queued"), lifecycle(msg.UUID, "started"))
					cmd = msg.UUID
					endTurn("success")
				}
			case cmd != "":
				emit(lifecycle(msg.UUID, "queued"))
				queue = append(queue, msg.UUID)
			default:
				emit(lifecycle(msg.UUID, "queued"))
				startCmd(msg.UUID)
			}
		case "control_request":
			emit(fmt.Sprintf(`{"type":"control_response","response":{"subtype":"success","request_id":%q}}`, msg.RequestID))
			endTurn("error_during_execution")
		case "control_response":
			// The fake echoes the decision so a test can read what claude was told.
			answer := msg.Response.Response
			emit(
				`{"type":"system","subtype":"session_state_changed","state":"running"}`,
				fmt.Sprintf(`{"type":"assistant","message":{"content":[{"type":"text","text":%q}]}}`,
					strings.TrimSpace("permission "+answer.Behavior+" "+answer.Message)),
			)
		case controlType:
			switch msg.Action {
			case ActionFinish:
				if compacting {
					emit(`{"type":"system","subtype":"compact_boundary","compact_metadata":{"trigger":"manual"}}`)
					compacting = false
				}
				if err := finishTurn(); err != nil {
					return err
				}
			case ActionBlock:
				emit(
					`{"type":"control_request","request_id":"perm-1","request":{"subtype":"can_use_tool","tool_name":"Bash","input":{"command":"ls"}}}`,
					`{"type":"system","subtype":"session_state_changed","state":"requires_action"}`,
				)
			case ActionRateLimit:
				emit(fmt.Sprintf(`{"type":"rate_limit_event","rate_limit_info":{"status":"rejected","resetsAt":%d}}`, msg.ResetsAt))
			case ActionStall:
				stalled = true
			case ActionDialog:
				dialog = true
			case ActionBackground:
				tasks := `[]`
				if msg.Running {
					tasks = `[{"task_id":"b1"}]`
				}
				emit(fmt.Sprintf(`{"type":"system","subtype":"background_tasks_changed","tasks":%s}`, tasks))
			case ActionAPIError:
				failed++
				lines, err := errorTurnLines(claudefake.APIError{Name: msg.Error, Status: msg.Status}, failureID(failed))
				if err != nil {
					return err
				}
				if msg.Subagent {
					if lines, err = asSubagentError(lines); err != nil {
						return err
					}
				}
				closeTurn(lines...)
			default:
				return fmt.Errorf("unknown control action %q", msg.Action)
			}
		}
	}
	return scanner.Err()
}

func failureID(n int) string { return fmt.Sprintf("fake-%d-%d", os.Getpid(), n) }

// asSubagentError turns errorTurnLines into a subagent's failed reply, followed
// by an error result with no API error of the main agent's own.
func asSubagentError(lines []string) ([]string, error) {
	var reply map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &reply); err != nil {
		return nil, err
	}
	reply["parent_tool_use_id"] = "toolu_subagent"
	data, err := json.Marshal(reply)
	if err != nil {
		return nil, err
	}
	result := fmt.Sprintf(`{"type":"result","subtype":"error_during_execution","uuid":"%s-result","is_error":true}`, reply["uuid"])
	return []string{string(data), result}, nil
}

// errorTurnLines are the assistant and result lines `claude -p` ends a turn with
// when its API call fails. id makes their uuids, which gx dedupes the error by.
func errorTurnLines(failure claudefake.APIError, id string) ([]string, error) {
	var status any // null with no status
	if failure.Status != 0 {
		status = failure.Status
	}
	assistant := map[string]any{
		"type": "assistant", "uuid": id + "-reply", "error": failure.Name, "api_error_status": status,
		"message": map[string]any{"content": []map[string]any{{"type": "text", "text": "API Error: " + failure.Name}}},
	}
	result := map[string]any{
		"type": "result", "subtype": "success", "uuid": id + "-result", "is_error": true, "api_error_status": status,
	}
	if failure.Code != "" {
		assistant["apiError"], result["api_error"] = failure.Code, failure.Code
	}
	var lines []string
	for _, line := range []map[string]any{assistant, result} {
		data, err := json.Marshal(line)
		if err != nil {
			return nil, err
		}
		lines = append(lines, string(data))
	}
	return lines, nil
}
