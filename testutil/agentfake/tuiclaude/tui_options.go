package tuiclaude

import . "github.com/elentok/gx/testutil/agentfake"

import (
	"cmp"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/charmbracelet/x/term"
	"github.com/elentok/gx/testutil/agentfake/claudesettings"
	"github.com/elentok/gx/testutil/agentfake/judgeplay"
	"github.com/elentok/gx/transcript"
)

// outageTurns parses TUIClassifierOutageEnv: a count of failing turns, 0 when unset or bad.
func outageTurns(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// exitAfterAskLimit caps how long an agent that exits after asking waits for
// the server to adopt the ask before it leaves anyway.
const exitAfterAskLimit = 30 * time.Second

// stallTurnLength is how long a BehaviourStall turn stays busy.
const stallTurnLength = 1500 * time.Millisecond

// TUIClaude runs the fake interactive claude on the process's terminal and
// exits with the code an exit control asked for.
func TUIClaude() {
	code, err := runTUIClaude()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(code)
}

type tuiOptions struct {
	sessionID string
	// prompt is the positional argument, "" once it has been submitted.
	prompt string
	// judge is the gx_judge server of --mcp-config, nil outside a Judge's launch.
	judge     *judgeplay.Server
	trust     bool
	dropKey   bool
	noPidFile bool
	mouse     bool
	// draft seeds the input; a non-empty one also styles the input row.
	draft string
	// clearLeavesI makes the first Ctrl+U leave "i" (see TUIClearLeavesIEnv).
	clearLeavesI bool
	// clearIgnored makes every Ctrl+U a no-op (see TUIClearIgnoredEnv).
	clearIgnored bool
	// redrawDelay holds back the redraw after a typed key or clear (see TUIRedrawDelayEnv).
	redrawDelay time.Duration
	// hung makes Enter a no-op as well (see TUIHangLaunchesEnv).
	hung bool
	// vimFooter is the vim footer row drawn at idle, "" for none; wedged makes
	// the pane take no key (see TUIVimWedgeEnv, TUIIgnoreEditorModeEnv).
	vimFooter string
	wedged    bool
	// registryDelay, unknownSkill, noTurn and launchRecord are the skill-prompt
	// knobs; see the TUI...Env consts.
	registryDelay time.Duration
	unknownSkill  bool
	// unknownUntilInstalled keeps a skill unknown until its SKILL.md is installed.
	unknownUntilInstalled bool
	// unknownUntilFile keeps a skill unknown until this file exists, "" for no such wait.
	unknownUntilFile string
	// promptLog gets a line per idle prompt; refuseFile makes a rate-limited
	// session refuse its next prompt again while it exists. "" for neither.
	promptLog, refuseFile string
	// home is where the install puts skills, set at start-up.
	home         string
	noTurn       bool
	launchRecord bool
	// pasteOver, when positive, turns a skill prompt longer than it into a paste.
	pasteOver int
	// plainScreen draws the "> " screen instead of the input box (see TUIPlainScreenEnv).
	plainScreen bool
	// classifierOutage is how many more turns fail (see TUIClassifierOutageEnv).
	classifierOutage int
	// model is --model, reported on every reply.
	model string
	// modelRow is the model list's row for --model; its zero value is a normal launch.
	modelRow ProbeModel
	// settings is --settings: inline JSON or a path to a JSON file.
	settings string
	// compactDuration ends a running /compact by itself (see TUICompactDurationEnv).
	compactDuration time.Duration
	// undecided arms ActionUndecided at launch (see TUIUndecidedEnv).
	undecided bool
	// swallow is how many Enters do nothing from launch (see TUISwallowEnterEnv).
	swallow int
	// dropTyped drops every typed character (see TUIDropTypedEnv).
	dropTyped bool
}

// vimWedge parses a TUIVimWedgeEnv spec into the footer row to draw and
// whether this launch is wedged. A bad spec or a launch past the count is
// healthy.
func vimWedge(spec string) (footer string, wedged bool) {
	mode, rest, ok := strings.Cut(spec, ":")
	if !ok || (mode != "INSERT" && mode != "NORMAL") || !HangThisLaunch(rest) {
		return "", false
	}
	return "-- " + mode + " --", true
}

// pasteOverLimit reads a TUIPasteOverEnv spec: "<chars>", or
// "<chars>:<n>:<counter file>" to paste only the first n launches that share
// the counter file. A launch past n gets 0, which pastes nothing.
func pasteOverLimit(spec string) int {
	chars, rest, counted := strings.Cut(spec, ":")
	limit, _ := strconv.Atoi(chars)
	if counted && !HangThisLaunch(rest) {
		return 0
	}
	return limit
}

// parseTUIArgs accepts exactly the PTY runner's launch flags and one prompt, so
// a new flag fails the conformance suite instead of passing unseen.
func parseTUIArgs(args []string) (tuiOptions, error) {
	fs := flag.NewFlagSet("claude", flag.ContinueOnError)
	sessionID := fs.String("session-id", "", "")
	resume := fs.String("resume", "", "")
	fs.String("permission-mode", "", "")
	// Claude merges repeated --settings; the fake only needs the one with the
	// statusLine or the AskUserQuestion hook (gx merges them into one flag).
	var settings string
	fs.Func("settings", "", func(v string) error {
		if settings == "" || claudesettings.StatusLineCommand(v) != "" || claudesettings.HookCommand(v, "PreToolUse", "AskUserQuestion") != "" {
			settings = v
		}
		return nil
	})
	fs.Func("add-dir", "", func(string) error { return nil })
	fs.String("disallowedTools", "", "")
	fs.String("append-system-prompt", "", "")
	fs.String("append-system-prompt-file", "", "")
	model := fs.String("model", "", "")
	fs.String("effort", "", "")
	fs.String("remote-control", "", "")
	for _, name := range []string{"restricted", "disable-slash-commands", "strict-mcp-config"} {
		fs.Bool(name, false, "")
	}
	mcpConfig := fs.String("mcp-config", "", "")
	for _, name := range []string{"tools", "allowedTools"} {
		fs.String(name, "", "")
	}
	if err := fs.Parse(args); err != nil {
		return tuiOptions{}, err
	}
	// Parse stops at the prompt, so take it and parse the flags after it.
	var prompt string
	if fs.NArg() > 0 {
		prompt = fs.Arg(0)
		if err := fs.Parse(fs.Args()[1:]); err != nil {
			return tuiOptions{}, err
		}
		if fs.NArg() > 0 {
			return tuiOptions{}, fmt.Errorf("agentfake: unexpected argument %q", fs.Arg(0))
		}
	}
	// Real claude fails with both unless --fork-session; --resume keeps the id.
	if *sessionID != "" && *resume != "" {
		return tuiOptions{}, errors.New("agentfake: --session-id and --resume are exclusive")
	}
	if *sessionID == "" {
		*sessionID = *resume
	}
	if *sessionID == "" {
		return tuiOptions{}, errors.New("agentfake: --session-id or --resume is required")
	}
	registryDelay, _ := time.ParseDuration(os.Getenv(TUIRegistryDelayEnv))
	redrawDelay, _ := time.ParseDuration(os.Getenv(TUIRedrawDelayEnv))
	hung := HangThisLaunch(os.Getenv(TUIHangLaunchesEnv))
	vimFooter, wedged := vimWedge(os.Getenv(TUIVimWedgeEnv))
	if vimFooter == "" && os.Getenv(TUIIgnoreEditorModeEnv) == "1" {
		vimFooter = "-- INSERT --"
	}
	pasteOver := pasteOverLimit(os.Getenv(TUIPasteOverEnv))
	compactDuration, _ := time.ParseDuration(os.Getenv(TUICompactDurationEnv))
	row, _ := LaunchModel(*model)
	swallow, _ := strconv.Atoi(os.Getenv(TUISwallowEnterEnv))
	return tuiOptions{
		hung:                  hung,
		vimFooter:             vimFooter,
		wedged:                wedged,
		plainScreen:           os.Getenv(TUIPlainScreenEnv) == "1",
		classifierOutage:      outageTurns(os.Getenv(TUIClassifierOutageEnv)),
		sessionID:             *sessionID,
		prompt:                prompt,
		judge:                 judgeServer(*mcpConfig),
		trust:                 os.Getenv(TUITrustEnv) == "1" || fileExists(os.Getenv(TUITrustFileEnv)),
		dropKey:               os.Getenv(TUITrustDropKeyEnv) == "1",
		noPidFile:             os.Getenv(TUINoPidFileEnv) == "1",
		mouse:                 os.Getenv(TUIMouseEnv) == "1",
		draft:                 os.Getenv(TUIDraftEnv),
		clearLeavesI:          os.Getenv(TUIClearLeavesIEnv) == "1",
		clearIgnored:          hung || os.Getenv(TUIClearIgnoredEnv) == "1",
		redrawDelay:           redrawDelay,
		registryDelay:         registryDelay,
		unknownSkill:          os.Getenv(TUIUnknownSkillEnv) == "1",
		unknownUntilInstalled: os.Getenv(TUIUnknownUntilInstalledEnv) == "1",
		unknownUntilFile:      os.Getenv(TUIUnknownUntilFileEnv),
		promptLog:             os.Getenv(TUIPromptLogEnv),
		refuseFile:            os.Getenv(TUIRefuseFileEnv),
		noTurn:                os.Getenv(TUINoTurnEnv) == "1",
		launchRecord:          os.Getenv(TUILaunchRecordEnv) != "0",
		pasteOver:             pasteOver,
		model:                 cmp.Or(ResolveClaudeModel(*model), ReportedModel),
		modelRow:              row,
		settings:              settings,
		compactDuration:       compactDuration,
		undecided:             os.Getenv(TUIUndecidedEnv) == "1",
		swallow:               swallow,
		dropTyped:             os.Getenv(TUIDropTypedEnv) == "1",
	}, nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// versionLine is what `claude --version` prints, new enough for a Judge.
const versionLine = "2.1.328 (Claude Code)"

func runTUIClaude() (int, error) {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println(versionLine)
		return 0, nil
	}
	if IsClaudeProbe(os.Args[1:]) {
		return RunClaudeProbe()
	}
	opts, err := parseTUIArgs(os.Args[1:])
	if err != nil {
		return 0, err
	}
	// Claude reads its terminal raw; a cooked one would hold a lone Esc
	// until the next Enter.
	if term.IsTerminal(os.Stdin.Fd()) {
		if _, err := term.MakeRaw(os.Stdin.Fd()); err != nil {
			return 0, err
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return 0, err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return 0, err
	}
	opts.home = home
	ctlPath := TUIControlPath(home, opts.sessionID)
	if err := os.MkdirAll(filepath.Dir(ctlPath), 0o755); err != nil {
		return 0, err
	}
	// A killed run with the same id (a resumed session) leaves its FIFO behind.
	_ = os.Remove(ctlPath)
	if err := syscall.Mkfifo(ctlPath, 0o600); err != nil {
		return 0, err
	}
	defer os.Remove(ctlPath)
	// Read-write so the FIFO never reads EOF between two senders.
	ctl, err := os.OpenFile(ctlPath, os.O_RDWR, 0)
	if err != nil {
		return 0, err
	}
	defer ctl.Close()
	in, err := os.Create(TUIInputPath(home, opts.sessionID))
	if err != nil {
		return 0, err
	}
	defer in.Close()
	ack, err := os.Create(TUIAckPath(home, opts.sessionID))
	if err != nil {
		return 0, err
	}
	defer ack.Close()
	argv, err := json.Marshal(os.Args[1:])
	if err != nil {
		return 0, err
	}
	if err := os.WriteFile(TUIArgsPath(home, opts.sessionID), argv, 0o644); err != nil {
		return 0, err
	}
	if err := AppendLaunch(TUILaunchLogPath(home, opts.sessionID), os.Args[1:]); err != nil {
		return 0, err
	}
	if err := LogEnvLaunch("claude", os.Args[1:]); err != nil {
		return 0, err
	}
	if opts.model == StaleModel {
		return 0, fmt.Errorf("agentfake: model %q is not available", opts.model)
	}
	if opts.modelRow.Behaviour == ModelExitAtStart {
		return 1, fmt.Errorf("agentfake: model %q exits at start", opts.model)
	}
	if opts.modelRow.Behaviour == ModelHold {
		if err := WaitForRelease(TUIReleasePath(home, opts.sessionID), HoldTimeout); err != nil {
			return 0, err
		}
	}

	now := time.Now()
	t := &tui{
		out:        os.Stdout,
		ack:        ack,
		opts:       opts,
		started:    now,
		pidPath:    PidPathFor(home, os.Getpid()),
		ctlPath:    ctlPath,
		transcript: transcript.Resolve(TUITranscriptPath(home, cwd, opts.sessionID)),
		pid: PidFile{
			Pid:        os.Getpid(),
			SessionID:  opts.sessionID,
			Cwd:        cwd,
			StartedAt:  now.UnixMilli(),
			ProcStart:  now.Format(time.ANSIC),
			Version:    "2.1.296",
			Kind:       "interactive",
			Entrypoint: "cli",
		},
	}
	t.designer = newDesignerChat(t)
	t.local = newLocalCommands(t)
	t.askDialog = newAskDialog(t)
	t.typed.WriteString(opts.draft)
	t.local.undecidedNext = opts.undecided
	t.swallow = opts.swallow
	return t.run(io.TeeReader(os.Stdin, in), ctl)
}
