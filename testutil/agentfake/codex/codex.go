package codex

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/x/term"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/agentfake/judgeplay"
)

// CodexIDEnv, when not empty, is the session id a fresh fake launch takes
// instead of a random one. A test needs it to address the fake's control FIFO,
// since real Codex has no --session-id to pass.
const CodexIDEnv = "GX_AGENTFAKE_CODEX_ID"

// CodexDropPromptEnv, set to "1", makes the fake drop every "$" skill prompt:
// it writes no user record and starts no turn.
const CodexDropPromptEnv = "GX_AGENTFAKE_CODEX_DROP_PROMPT"

// CodexUnknownSkillEnv, set to "1", makes every "$" skill prompt an unknown
// command: the pane draws `Unrecognized command '$gx-…'` and the rollout gets
// no user record and no turn.
const CodexUnknownSkillEnv = "GX_AGENTFAKE_CODEX_UNKNOWN_SKILL"

// CodexUnknownUntilInstalledEnv, set to "1", does the same until
// $HOME/.agents/skills/<skill>/SKILL.md exists: a registry that learns the
// skill once gx has refreshed the install.
const CodexUnknownUntilInstalledEnv = "GX_AGENTFAKE_CODEX_UNKNOWN_UNTIL_INSTALLED"

// CodexBusyAtLaunchEnv, set to "1", makes a fake with a prompt argument start
// its turn without reporting idle first.
const CodexBusyAtLaunchEnv = "GX_AGENTFAKE_CODEX_BUSY_AT_LAUNCH"

// CodexVersion is the Codex release the fake imitates; a test fixes it.
const CodexVersion = "0.166.0"

// codexMarker is Codex's bold input marker.
const codexMarker = "\x1b[1m›\x1b[0m "

const (
	// codexAppName is the app= value Codex's OSC 7501 reports carry.
	codexAppName = "codex"
	// codexSpinner is one frame of the title spinner shown while working.
	codexSpinner = "⠋"
	// Token figures a turn reports: the context grows by this much per turn.
	codexTurnTokens     = 1000
	codexContextWindow  = 475000
	codexReply          = "done"
	codexRateWindowMins = 10080
)

// CodexArgsPath holds the argv (a JSON array) the Codex fake running sessionID
// was started with.
func CodexArgsPath(codexHome, sessionID string) string {
	return filepath.Join(codexHome, "agentfake", sessionID+".args")
}

// CodexLaunchLogPath logs the argv of every launch of sessionID, one JSON array
// per line, where CodexArgsPath keeps only the last.
func CodexLaunchLogPath(codexHome, sessionID string) string {
	return filepath.Join(codexHome, "agentfake", sessionID+".launches")
}

// ReadCodexLaunches is the argv of each launch of sessionID, in order.
func ReadCodexLaunches(codexHome, sessionID string) ([][]string, error) {
	return agentfake.ReadLaunches(CodexLaunchLogPath(codexHome, sessionID))
}

// CodexReleasePath is the file whose existence releases a held launch (see
// agentfake.ModelHold) of sessionID.
func CodexReleasePath(codexHome, sessionID string) string {
	return filepath.Join(codexHome, "agentfake", sessionID+".release")
}

// CodexUnarchiveErrorPath is the file whose text, when it exists, the fake's
// unarchive fails with.
func CodexUnarchiveErrorPath(codexHome string) string {
	return filepath.Join(codexHome, "agentfake", "unarchive-error")
}

// ReadCodexArgs is the argv the Codex fake running sessionID was started with.
func ReadCodexArgs(codexHome, sessionID string) ([]string, error) {
	data, err := os.ReadFile(CodexArgsPath(codexHome, sessionID))
	if err != nil {
		return nil, err
	}
	var args []string
	return args, json.Unmarshal(data, &args)
}

// TUICodex runs the fake interactive Codex on the process's terminal and exits
// with the code an exit control asked for.
func TUICodex() {
	code, err := runCodex()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(code)
}

type codexOptions struct {
	// resume is the id after "resume"; empty for a fresh launch.
	resume string
	// hooks are the inline `-c hooks.<Event>=...` commands by event.
	hooks map[string][]codexHook
	// model is --model/-m and effort is `-c model_reasoning_effort=`; empty
	// when the launch gave none.
	model, effort string
	// prompt is the positional argument; empty when the launch gave none.
	prompt string
	// judge is the gx_judge server of the launch, nil outside a Judge's.
	judge *judgeplay.Server
}

// parseCodexArgs accepts exactly the launch flags the Codex harness passes and
// one prompt as the last argument, so a new flag fails a test instead of
// passing unseen.
func parseCodexArgs(args []string) (codexOptions, error) {
	var opts codexOptions
	if len(args) > 0 && args[0] == "resume" {
		if len(args) < 2 || strings.HasPrefix(args[1], "-") {
			return opts, errors.New("fakecodex: resume needs a session id")
		}
		opts.resume, args = args[1], args[2:]
	}
	flags := flag.NewFlagSet("codex", flag.ContinueOnError)
	for _, name := range []string{"sandbox", "s", "ask-for-approval", "a", "cd", "C"} {
		flags.String(name, "", "")
	}
	for _, name := range []string{"model", "m"} {
		flags.StringVar(&opts.model, name, "", "")
	}
	for _, name := range []string{"approve-for-me", "dangerously-bypass-hook-trust", "no-daemon"} {
		flags.Bool(name, false, "")
	}
	// --disable names a feature the fake does not have, once per feature.
	flags.Func("disable", "", func(string) error { return nil })
	flags.Func("c", "", func(setting string) error {
		key, value, _ := strings.Cut(setting, "=")
		if key == "model_reasoning_effort" {
			opts.effort = strings.Trim(value, `"`)
		}
		if key == judgeServerKey {
			var err error
			opts.judge, err = parseJudgeServer(value)
			return err
		}
		event, isHook := strings.CutPrefix(key, "hooks.")
		if !isHook {
			return nil
		}
		hooks, err := parseCodexHooks(value)
		if opts.hooks == nil {
			opts.hooks = map[string][]codexHook{}
		}
		opts.hooks[event] = append(opts.hooks[event], hooks...)
		return err
	})
	if err := flags.Parse(args); err != nil {
		return opts, err
	}
	// Real Codex rejects these with --approve-for-me; keep the fake as strict so CI sees it.
	conflict := false
	flags.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "sandbox", "s", "ask-for-approval", "a":
			conflict = true
		}
	})
	if conflict && flags.Lookup("approve-for-me").Value.String() == "true" {
		return opts, errors.New("--sandbox and --ask-for-approval cannot be used with '--approve-for-me'")
	}
	// Parse stops at the prompt, so anything after it counts as an argument.
	if flags.NArg() > 1 {
		return opts, fmt.Errorf("fakecodex: unexpected argument %q", flags.Arg(1))
	}
	opts.prompt = flags.Arg(0)
	return opts, nil
}

// codexHome is Codex's home as the child reads it: CODEX_HOME, else ~/.codex.
func codexHome() (string, error) {
	env := os.Environ()
	if dir := harness.LookupEnv(env, "CODEX_HOME"); dir != "" {
		return dir, nil
	}
	home := harness.LookupEnv(env, "HOME")
	if home == "" {
		return "", errors.New("fakecodex: neither CODEX_HOME nor HOME is set")
	}
	return filepath.Join(home, ".codex"), nil
}

func runCodex() (int, error) {
	args := os.Args[1:]
	if len(args) == 1 && args[0] == "--version" {
		fmt.Println("codex-cli " + CodexVersion)
		return 0, nil
	}
	if len(args) == 1 && args[0] == "app-server" {
		return agentfake.RunCodexProbe()
	}
	if len(args) == 2 && args[0] == "unarchive" {
		return 0, runUnarchive(args[1])
	}
	opts, err := parseCodexArgs(args)
	if err != nil {
		return 0, err
	}
	if term.IsTerminal(os.Stdin.Fd()) {
		if _, err := term.MakeRaw(os.Stdin.Fd()); err != nil {
			return 0, err
		}
	}
	home, err := codexHome()
	if err != nil {
		return 0, err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return 0, err
	}
	// A UUID like real Codex ids: the closed-chat list finds no rollout named otherwise.
	freshID := fmt.Sprintf("%08x-c0de-4000-8000-%012x", os.Getpid(), time.Now().UnixNano()&0xffffffffffff)
	id := cmp.Or(opts.resume, os.Getenv(CodexIDEnv), freshID)
	argv, err := json.Marshal(args)
	if err != nil {
		return 0, err
	}
	if err := os.MkdirAll(filepath.Dir(CodexArgsPath(home, id)), 0o755); err != nil {
		return 0, err
	}
	if err := os.WriteFile(CodexArgsPath(home, id), argv, 0o644); err != nil {
		return 0, err
	}
	if err := agentfake.AppendLaunch(CodexLaunchLogPath(home, id), args); err != nil {
		return 0, err
	}
	if err := agentfake.LogEnvLaunch("codex", args); err != nil {
		return 0, err
	}
	row, _ := agentfake.LaunchModel(opts.model)
	switch row.Behaviour {
	case agentfake.ModelExitAtStart:
		return 1, fmt.Errorf("fakecodex: model %q exits at start", opts.model)
	case agentfake.ModelHold:
		if err := agentfake.WaitForRelease(CodexReleasePath(home, id), agentfake.HoldTimeout); err != nil {
			return 0, err
		}
	}

	dir := agentfake.ProgramDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}
	// The generic fake Watch finds a program's conversation by pid.
	convPath := agentfake.ProgramConversationPath(dir, os.Getpid())
	if err := os.WriteFile(convPath, []byte(id), 0o644); err != nil {
		return 0, err
	}
	defer os.Remove(convPath)
	ctl, closeCtl, err := agentfake.OpenProgramChannel(dir, id)
	if err != nil {
		return 0, err
	}
	defer closeCtl()

	c := &codexFake{
		out:     os.Stdout,
		id:      id,
		home:    home,
		cwd:     cwd,
		title:   filepath.Base(cwd),
		box:     agentfake.NewInputBox(os.Stdout, ""),
		hooks:   opts.hooks,
		dialogs: codexDialogs(),
		ctlPath: filepath.Join(dir, id+".ctl"),
		model:   opts.model,
		effort:  opts.effort,
		row:     row,
		judge:   opts.judge,

		argPrompt: opts.prompt,
	}
	c.dropKeys, _ = strconv.Atoi(os.Getenv(CodexFolderAccessDropKeysEnv))
	c.box.Marker = codexMarker
	c.box.Hung = agentfake.HangThisLaunch(os.Getenv(agentfake.TUIHangLaunchesEnv))
	if err := c.openRollout(home, opts.resume != ""); err != nil {
		return 0, err
	}
	return c.run(os.Stdin, ctl)
}

type codexFake struct {
	// model and effort are the launch's; row is the model list's row for model
	// (zero for a normal launch); modelErrored is set once the first message got
	// the row's error.
	model, effort string
	row           agentfake.ProbeModel
	modelErrored  bool
	// judge is the gx_judge server of a Judge's launch, nil for any other.
	judge *judgeplay.Server
	// contextTokens, when set by an ActionUsage, is the last_token_usage input
	// each finished turn reports instead of the per-turn default.
	contextTokens int
	out           io.Writer
	id            string
	home          string
	cwd           string
	title         string
	box           *agentfake.InputBox
	hooks         map[string][]codexHook
	// dialogs are the startup dialogs still waiting for a key; ctlPath is this
	// fake's own control channel, for work that runs off the input loop.
	dialogs []string
	ctlPath string
	// dropKeys is how many keys the Folder access dialog still loses.
	dropKeys int
	// onKey, when set, takes the next key instead of the input box.
	onKey func(key byte) error
	// argPrompt is the positional argument, "" once it has been submitted.
	argPrompt string
	// resumeWork is a ticket whose first prompt ended in a rate-limit error; the
	// next prompt does its work.
	resumeWork *agentfake.PendingWork
	// design plays a gx-design session's scripted turns; reply is the assistant
	// message the running turn ends with, empty for the default.
	design agentfake.DesignState
	reply  string
	// rollout is the session file; ordinal numbers its next line.
	rollout string
	ordinal int
	// turns counts the turns this session ran, including resumed ones.
	turns   int
	working bool
	prompt  string
	// background is a background terminal still running; input is the key layer.
	background bool
	input      codexInput
	// ask is the open request_user_input call, nil with none.
	ask *codexAsk
	// turnImages are the pasted images of the prompt being submitted; startTurn
	// writes them into the user message.
	turnImages []string
}

// openRollout finds the session's rollout under home, or creates it with its
// session_meta line. A resumed session appends to the file it already has.
func (c *codexFake) openRollout(home string, resume bool) error {
	sessions := filepath.Join(home, "sessions")
	if resume {
		err := filepath.WalkDir(sessions, func(path string, e fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			name := strings.TrimSuffix(e.Name(), ".zst")
			if !e.IsDir() && c.rollout == "" && strings.HasSuffix(name, ".jsonl") && strings.Contains(name, c.id) {
				c.rollout = path
			}
			return nil
		})
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	// The fake cannot unpack, so a compressed rollout stays untouched and unread.
	if plain, compressed := strings.CutSuffix(c.rollout, ".zst"); compressed {
		c.rollout = plain
		return nil
	}
	if c.rollout != "" {
		data, err := os.ReadFile(c.rollout)
		if err != nil {
			return err
		}
		c.ordinal = bytes.Count(data, []byte("\n"))
		c.turns = bytes.Count(data, []byte(`"type":"task_complete"`))
		return nil
	}
	now := time.Now().UTC()
	c.rollout = filepath.Join(sessions, now.Format("2006"), now.Format("01"), now.Format("02"),
		"rollout-"+now.Format("2006-01-02T15-04-05")+"-"+c.id+".jsonl")
	if err := os.MkdirAll(filepath.Dir(c.rollout), 0o755); err != nil {
		return err
	}
	return c.writeLine("session_meta", map[string]any{
		"session_id":     c.id,
		"id":             c.id,
		"timestamp":      timestamp(now),
		"cwd":            c.cwd,
		"originator":     "codex-tui",
		"cli_version":    CodexVersion,
		"source":         "cli",
		"model_provider": "openai",
	})
}

// turnID names the turn in progress, as Codex's task_complete lines do.
func (c *codexFake) turnID() string { return fmt.Sprintf("%s-turn-%d", c.id, c.turns) }

func timestamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

// writeLine appends one rollout line.
func (c *codexFake) writeLine(typ string, payload map[string]any) error {
	line, err := json.Marshal(map[string]any{
		"timestamp": timestamp(time.Now()),
		"ordinal":   c.ordinal,
		"type":      typ,
		"payload":   payload,
	})
	if err != nil {
		return err
	}
	f, err := os.OpenFile(c.rollout, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Write(append(line, '\n')); err != nil {
		return err
	}
	c.ordinal++
	return nil
}

func (c *codexFake) message(role, contentType, text string) map[string]any {
	return map[string]any{
		"type":    "message",
		"role":    role,
		"content": []map[string]any{{"type": contentType, "text": text}},
	}
}

func (c *codexFake) setTitle(title string) { fmt.Fprint(c.out, "\x1b]0;"+title+"\a") }

func (c *codexFake) report(state string) {
	agentfake.WriteAppReport(c.out, codexAppName, state, "", "")
}

func (c *codexFake) run(in io.Reader, ctl io.Reader) (int, error) {
	events := agentfake.TuiEvents(in, ctl)
	c.setTitle(c.title)
	// Codex turns bracketed paste on, so a paste keeps its newlines.
	fmt.Fprint(c.out, "\x1b[?2004h")
	if err := c.showNext(); err != nil {
		return 0, err
	}
	for ev := range events {
		switch {
		case ev.Err != nil:
			if agentfake.PtyClosed(ev.Err) {
				c.exit()
				return 0, nil
			}
			return 0, ev.Err
		case ev.Resized:
			if len(c.dialogs) == 0 {
				c.box.Draw()
			}
		case ev.Control != nil:
			if ev.Control.Action == agentfake.ActionExit {
				c.exit()
				return ev.Control.Code, nil
			}
			if err := c.control(*ev.Control); err != nil {
				return 0, err
			}
		case len(c.dialogs) > 0:
			// Real Codex loses a key sent before it reads input.
			if c.dialogs[0] == CodexFolderAccessDialog && c.dropKeys > 0 {
				c.dropKeys--
				continue
			}
			// Real Codex's daemon dialog rests on Cancel, which exits: only 1 passes.
			if c.dialogs[0] == CodexDaemonDialog {
				if ev.Key != '1' {
					continue
				}
				// Real Codex redraws over the dialog once it is answered.
				fmt.Fprint(c.out, "\x1b[2J\x1b[H")
			}
			c.dialogs = c.dialogs[1:]
			if err := c.showNext(); err != nil {
				return 0, err
			}
		case c.onKey != nil:
			next := c.onKey
			c.onKey = nil
			if err := next(ev.Key); err != nil {
				return 0, err
			}
		default:
			if err := c.key(ev.Key); err != nil {
				return 0, err
			}
		}
	}
	return 0, nil
}

// showNext shows the first startup dialog still waiting, or, with none left,
// the idle prompt: SessionStart and Ready come only after every dialog is
// answered, as in Codex. A prompt argument is then submitted.
func (c *codexFake) showNext() error {
	if len(c.dialogs) > 0 {
		fmt.Fprint(c.out, c.dialogs[0]+"\r\n")
		return nil
	}
	if err := c.sessionStart(); err != nil {
		return err
	}
	if c.argPrompt == "" || os.Getenv(CodexBusyAtLaunchEnv) != "1" {
		c.report("idle")
	}
	c.box.Draw()
	text := c.argPrompt
	if text == "" {
		return nil
	}
	c.argPrompt = ""
	return c.submitLogged(text)
}

func (c *codexFake) exit() {
	c.setTitle("")
	fmt.Fprint(c.out, "\x1b]7501;state=clear\a")
}

// startTurn takes a submitted prompt. The turn stays working until an
// ActionFinish control ends it.
func (c *codexFake) startTurn(prompt string) error {
	c.working = true
	c.prompt = prompt
	c.turns++
	c.setTitle(codexSpinner + " " + c.title)
	c.report("working")
	turnID := fmt.Sprintf("%s-turn-%d", c.id, c.turns)
	if err := c.writeLine("event_msg", map[string]any{"type": "task_started", "turn_id": turnID}); err != nil {
		return err
	}
	if c.model != "" {
		turnContext := map[string]any{"turn_id": turnID, "model": c.model}
		if c.effort != "" {
			turnContext["effort"] = c.effort
		}
		if err := c.writeLine("turn_context", turnContext); err != nil {
			return err
		}
	}
	msg := c.message("user", "input_text", prompt)
	if len(c.turnImages) > 0 {
		var content []map[string]any
		for i, img := range c.turnImages {
			content = append(content,
				map[string]any{"type": "input_text", "text": fmt.Sprintf("<image name=[Image #%d] path=%q>", i+1, img)},
				map[string]any{"type": "input_image", "image_url": "data:" + agentfake.ImageMediaType(img) + ";base64,AA==", "detail": "high"},
				map[string]any{"type": "input_text", "text": "</image>"})
		}
		msg["content"] = append(content, map[string]any{"type": "input_text", "text": prompt})
		c.turnImages = nil
	}
	return c.writeLine("response_item", msg)
}

// finishTurn writes the turn's reply, token usage and completion, then ends
// the turn on screen in the recorded order.
func (c *codexFake) finishTurn() error {
	if !c.working {
		return nil
	}
	c.working = false
	reply := cmp.Or(c.reply, codexReply)
	c.reply = ""
	if err := c.writeLine("response_item", c.message("assistant", "output_text", reply)); err != nil {
		return err
	}
	input := cmp.Or(c.contextTokens, codexTurnTokens*c.turns)
	usage := func(tokens int) map[string]any {
		return map[string]any{"input_tokens": tokens, "total_tokens": tokens}
	}
	// Each turn's whole context is its input; the session total sums them.
	total := codexTurnTokens * c.turns * (c.turns + 1) / 2
	count := map[string]any{
		"type": "token_count",
		"info": map[string]any{
			"total_token_usage":    usage(total),
			"last_token_usage":     usage(input),
			"model_context_window": codexContextWindow,
		},
	}
	// A Judge reports no limits: gx would take them as a newer sample than the
	// one a fixture seeded.
	if c.judge == nil {
		count["rate_limits"] = map[string]any{
			"primary": map[string]any{
				"used_percent":   10.0,
				"window_minutes": codexRateWindowMins,
				"resets_at":      time.Now().Add(codexRateWindowMins * time.Minute).Unix(),
			},
		}
	}
	if err := c.writeLine("event_msg", count); err != nil {
		return err
	}
	if err := c.writeLine("event_msg", map[string]any{"type": "task_complete", "turn_id": c.turnID(), "last_agent_message": reply}); err != nil {
		return err
	}
	if err := c.stopHooks(); err != nil {
		return err
	}
	if c.background {
		c.showResting()
		return c.runQueued()
	}
	c.setTitle(c.title)
	c.report("done")
	c.setTitle(c.prompt + " | " + c.title)
	c.report("idle")
	return c.runQueued()
}

func (c *codexFake) control(ctl agentfake.Control) error {
	switch ctl.Action {
	case agentfake.ActionFinish:
		return c.finishTurn()
	case agentfake.ActionReport:
		agentfake.WriteAppReport(c.out, codexAppName, ctl.State, ctl.Kind, ctl.Message)
	case agentfake.ActionTitle:
		c.setTitle(ctl.Title)
	case agentfake.ActionBackground:
		c.backgroundControl(ctl.Running)
	case actionInterrupt:
		// The timer's Esc is now a key of its own; a later byte must not log it again.
		if len(c.input.seq) != 1 {
			return nil
		}
		c.input.seq, c.input.escTimer = nil, nil
		return c.interrupt(agentfake.ProgramEscEntry)
	case agentfake.ActionToolCall:
		return c.toolCall(ctl.Tool, ctl.Command)
	case agentfake.ActionPermission:
		return c.permission(ctl.Command, nil)
	case agentfake.ActionPermissionScreen:
		c.screenPermission(ctl)
	case agentfake.ActionQuestion:
		return c.openQuestion(ctl.Question)
	case agentfake.ActionQuestionShow:
		c.showQuestion()
	case agentfake.ActionTokenCount:
		return c.tokenCount(ctl.UsedPercent, ctl.ResetsAt)
	case agentfake.ActionUsage:
		c.contextTokens = ctl.Tokens
	case agentfake.ActionCompact:
		return c.compact()
	case agentfake.ActionTaskError:
		return c.taskError(ctl.Message, ctl.Error)
	default:
		return fmt.Errorf("unknown codex control action %q", ctl.Action)
	}
	return nil
}
