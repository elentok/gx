package codexdoctor

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/creack/pty"

	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/sessionlookup"
)

const (
	sessionTimeout = 3 * time.Minute
	// settle lets the last frames and hook runs land after task_complete.
	settle = 300 * time.Millisecond
	// slashWait lets the composer redraw after a slash command.
	slashWait        = 2 * time.Second
	ptyRows, ptyCols = 40, 120
)

// ptyTempDir is a fresh dir under DataDir (or the temp dir) for one session.
func (d *Drivers) ptyTempDir() (string, error) {
	if d.DataDir == "" {
		return tempDir("gx-doctor-pty-")
	}
	if err := os.MkdirAll(d.DataDir, 0o700); err != nil {
		return "", err
	}
	return os.MkdirTemp(d.DataDir, "gx-doctor-pty-")
}

// Drivers runs the canned live sessions against the codex found on Env's PATH.
// Each session runs once, however many checks read it. Credentials are copied
// into a throwaway CODEX_HOME so the doctor never writes into the real one.
type Drivers struct {
	// Env is the caller's env: PATH finds codex; HOME and CODEX_HOME say where
	// the credentials live.
	Env []string
	// Timeout bounds each PTY session.
	Timeout time.Duration

	// dialogGrace is how long a dialog session waits for the second of its two
	// signs (a readable screen, a blocked report) after the first.
	dialogGrace time.Duration

	// afterPrompt, when set, runs once the prompt is typed. Tests use it to
	// drive a fake Codex that does not act on a prompt by itself.
	afterPrompt func(codexHome string)

	// DataDir is where PTY sessions keep their throwaway CODEX_HOME; "" means
	// the system temp dir. It may hold a space: the pasted image path never
	// lives under it.
	DataDir string

	launch, features, turn, commit, imagePaste, imageSlash func() (Recording, error)
	question, permission                                   func() (Recording, error)
	verificationSandbox                                    func() (Recording, error)
}

func NewDrivers(env []string) *Drivers {
	d := &Drivers{Env: env, Timeout: sessionTimeout, dialogGrace: 2 * time.Second}
	d.imagePaste = sync.OnceValues(d.runImagePaste)
	d.imageSlash = sync.OnceValues(d.runImageSlash)
	d.launch = sync.OnceValues(d.runLaunch)
	d.features = sync.OnceValues(d.runFeatures)
	d.turn = sync.OnceValues(d.runTurn)
	d.commit = sync.OnceValues(d.runCommit)
	d.question = sync.OnceValues(d.runQuestionDialog)
	d.permission = sync.OnceValues(d.runPermissionDialog)
	d.verificationSandbox = sync.OnceValues(d.runVerificationSandbox)
	return d
}

// Session is a Source.Session for every live session. Names it does not know
// are skipped, not failed.
func (d *Drivers) Session(name string) (Recording, error) {
	switch name {
	case LaunchSession:
		return d.launch()
	case FeaturesSession:
		return d.features()
	case TurnSession:
		return d.turn()
	case CommitSession:
		return d.commit()
	case VerificationSandboxSession:
		return d.verificationSandbox()
	case LiveRolloutsSession:
		return d.liveRollouts()
	case ImagePasteSession:
		return d.imagePaste()
	case ImageSlashSession:
		return d.imageSlash()
	case QuestionDialogSession:
		return d.question()
	case PermissionDialogSession:
		return d.permission()
	}
	return Recording{}, ErrNoSession
}

// liveRollouts is the rollouts the PTY sessions produced, nothing older.
func (d *Drivers) liveRollouts() (Recording, error) {
	var rec Recording
	var errs []error
	var failedFrames []Frame
	for _, run := range []func() (Recording, error){d.turn, d.commit} {
		r, err := run()
		if err != nil {
			errs = append(errs, err)
			if len(r.Frames) > 0 {
				failedFrames = r.Frames
			}
			continue
		}
		rec.Rollouts = append(rec.Rollouts, r.Rollouts...)
	}
	if len(rec.Rollouts) == 0 && len(errs) > 0 {
		return Recording{Frames: failedFrames}, errors.Join(errs...)
	}
	return rec, nil
}

func (d *Drivers) runLaunch() (Recording, error) {
	base, err := tempDir("gx-doctor-launch-")
	if err != nil {
		return Recording{}, err
	}
	defer os.RemoveAll(base)
	home, codexHome, work := filepath.Join(base, "home"), filepath.Join(base, "codex-home"), filepath.Join(base, "work")
	for _, p := range []string{home, codexHome, work} {
		if err := os.MkdirAll(p, 0o700); err != nil {
			return Recording{}, err
		}
	}
	bin, err := codexPath(d.Env)
	if err != nil {
		return Recording{}, err
	}
	args := LaunchArgs([]string{work})
	cmd := exec.Command(bin, append(slices.Clone(args), "debug", "prompt-input", "probe")...)
	cmd.Dir = work
	cmd.Env = withEnv(d.Env, "HOME="+home, "CODEX_HOME="+codexHome,
		"XDG_CONFIG_HOME="+filepath.Join(home, ".config"), "XDG_DATA_HOME="+filepath.Join(home, ".local", "share"),
		"XDG_STATE_HOME="+filepath.Join(home, ".local", "state"))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	rec := Recording{Launch: Launch{Args: args}}
	if err := runWithTimeout(cmd, d.Timeout); err != nil {
		rec.Launch.Err, rec.Launch.Stderr = err.Error(), stderr.String()
	}
	return rec, nil
}

// runFeatures lists Codex's features with the question flag applied, in a
// throwaway home so the person's config cannot change the answer.
func (d *Drivers) runFeatures() (Recording, error) {
	base, err := tempDir("gx-doctor-features-")
	if err != nil {
		return Recording{}, err
	}
	defer os.RemoveAll(base)
	bin, err := codexPath(d.Env)
	if err != nil {
		return Recording{}, err
	}
	codexHome := filepath.Join(base, "codex-home")
	if err := os.MkdirAll(codexHome, 0o700); err != nil {
		return Recording{}, err
	}
	cmd := exec.Command(bin, "-c", harness.CodexQuestionToolFlag, "features", "list")
	cmd.Dir = base
	cmd.Env = withEnv(d.Env, "HOME="+base, "CODEX_HOME="+codexHome)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := runWithTimeout(cmd, d.Timeout); err != nil {
		return Recording{}, fmt.Errorf("codex features list: %w", err)
	}
	return Recording{Features: stdout.String()}, nil
}

func (d *Drivers) runTurn() (Recording, error) {
	cwd, err := tempDir("gx-doctor-turn-")
	if err != nil {
		return Recording{}, err
	}
	defer os.RemoveAll(cwd)
	return d.runPTY(ptySpec{cwd: cwd, prompt: "Run the shell command `echo gx-doctor`, then reply with the word done."})
}

func (d *Drivers) runQuestionDialog() (Recording, error) {
	return d.runDialog(ptySpec{
		questionTool: true,
		dialog:       readsQuestion,
		prompt:       "Call the request_user_input tool now with one question, `Which colour?`, and the options Red and Blue. Do nothing else.",
	})
}

// runPermissionDialog never answers the dialog, so the command never runs.
func (d *Drivers) runPermissionDialog() (Recording, error) {
	return d.runDialog(ptySpec{
		personReviews: true,
		dialog:        readsApproval,
		prompt:        "Run the shell command `sudo -n true` with escalated permissions, outside the sandbox. Ask for approval; do not try another way.",
	})
}

func (d *Drivers) runDialog(spec ptySpec) (Recording, error) {
	cwd, err := tempDir("gx-doctor-dialog-")
	if err != nil {
		return Recording{}, err
	}
	defer os.RemoveAll(cwd)
	spec.cwd = cwd
	return d.runPTY(spec)
}

// personReviewer swaps gx's automatic approval reviewer for a person, so the
// dialog shows. The -c overrides also beat the copied config.toml.
func personReviewer(args []string) []string {
	args = slices.DeleteFunc(args, func(a string) bool { return a == "--approve-for-me" })
	return append(args,
		"-c", `approvals_reviewer="user"`,
		"-c", `approval_policy="on-request"`,
		"-c", `sandbox_mode="workspace-write"`)
}

// onePixelPNG is a valid 1x1 PNG.
var onePixelPNG = []byte{
	0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0, 0, 0, 0x0d, 'I', 'H', 'D', 'R', 0, 0, 0, 1, 0, 0, 0, 1, 8, 6, 0, 0, 0, 0x1f, 0x15, 0xc4, 0x89,
	0, 0, 0, 0x0d, 'I', 'D', 'A', 'T', 0x78, 0x9c, 0x63, 0xf8, 0xcf, 0xc0, 0xf0, 0x1f, 0, 0x05, 0, 0x01, 0xff, 0x89, 0x99, 0x3d, 0x1d,
	0, 0, 0, 0, 'I', 'E', 'N', 'D', 0xae, 0x42, 0x60, 0x82,
}

// writePixel writes the tiny PNG under a fresh temp dir and returns its path.
// Codex takes exactly one plain path per paste, so a path with a space is an
// error here rather than a silent plain-text paste.
func writePixel() (path string, cleanup func(), err error) {
	dir, err := tempDir("gx-doctor-image-")
	if err != nil {
		return "", nil, err
	}
	path = filepath.Join(dir, "pixel.png")
	if strings.ContainsAny(path, " \t\r\n") {
		os.RemoveAll(dir)
		return "", nil, fmt.Errorf("image path %q holds whitespace", path)
	}
	if err := os.WriteFile(path, onePixelPNG, 0o600); err != nil {
		os.RemoveAll(dir)
		return "", nil, err
	}
	return path, func() { os.RemoveAll(dir) }, nil
}

func (d *Drivers) runImagePaste() (Recording, error) {
	cwd, err := tempDir("gx-doctor-image-cwd-")
	if err != nil {
		return Recording{}, err
	}
	defer os.RemoveAll(cwd)
	pixel, cleanup, err := writePixel()
	if err != nil {
		return Recording{}, err
	}
	defer cleanup()
	return d.runPTY(ptySpec{cwd: cwd, images: []string{pixel}, prompt: "Reply with the word done."})
}

// runImageSlash is record-only: it pastes images, runs a slash command and
// notes what the composer did with the chips. It never returns an error, so
// the Warn check cannot become a failure.
func (d *Drivers) runImageSlash() (Recording, error) {
	cwd, err := tempDir("gx-doctor-image-cwd-")
	if err != nil {
		return Recording{Note: "could not run: " + err.Error()}, nil
	}
	defer os.RemoveAll(cwd)
	pixel, cleanup, err := writePixel()
	if err != nil {
		return Recording{Note: "could not run: " + err.Error()}, nil
	}
	defer cleanup()
	rec, err := d.runPTY(ptySpec{cwd: cwd, images: []string{pixel}, prompt: "/status", recordOnly: true})
	if err != nil {
		return Recording{Note: "could not run: " + err.Error()}, nil
	}
	return rec, nil
}

// runCommit commits from a Codex shell call inside a throwaway linked
// worktree whose git dirs are the only writable roots besides the cwd.
func (d *Drivers) runCommit() (Recording, error) {
	base, err := tempDir("gx-doctor-commit-")
	if err != nil {
		return Recording{}, err
	}
	defer os.RemoveAll(base)
	repo, wt := filepath.Join(base, "repo"), filepath.Join(base, "wt")
	store, scratch := filepath.Join(base, "store"), filepath.Join(base, "scratch")
	for _, p := range []string{repo, store, scratch} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			return Recording{}, err
		}
	}
	for _, args := range [][]string{
		{"-C", repo, "init", "-q", "-b", "main"},
		{"-C", repo, "config", "user.name", "gx-doctor"},
		{"-C", repo, "config", "user.email", "gx-doctor@example.invalid"},
		{"-C", repo, "commit", "-q", "--allow-empty", "-m", "initial"},
		{"-C", repo, "worktree", "add", "-q", "-b", "doctor-probe", wt},
	} {
		if out, err := d.git(args...).CombinedOutput(); err != nil {
			return Recording{}, fmt.Errorf("git %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
		}
	}
	gitDirOut, err := d.git("-C", wt, "rev-parse", "--absolute-git-dir").Output()
	if err != nil {
		return Recording{}, err
	}
	roots := []string{strings.TrimSpace(string(gitDirOut)), filepath.Join(repo, ".git"), store, scratch}
	rec, err := d.runPTY(ptySpec{
		cwd:    wt,
		roots:  roots,
		trust:  []string{repo},
		prompt: "Run the shell command `git commit --allow-empty -m gx-doctor-probe` in the current directory, then reply with the word done.",
	})
	if err != nil {
		return rec, err
	}
	out, err := d.git("-C", wt, "rev-list", "--count", "HEAD").Output()
	if err != nil {
		return rec, err
	}
	if n := strings.TrimSpace(string(out)); n != "2" {
		rec.Probe.Err = fmt.Sprintf("the worktree has %s commits after the shell call, want 2", n)
	}
	return rec, nil
}

// ptySpec describes one interactive session.
type ptySpec struct {
	cwd   string
	roots []string
	// trust lists extra dirs to trust; a linked worktree's trust is the main repo's.
	trust  []string
	prompt string
	// images are pasted, one bracketed paste each, before the prompt is typed.
	images []string
	// recordOnly sends the prompt and notes what the composer showed after it,
	// instead of waiting for a finished turn.
	recordOnly bool
	// questionTool launches with Codex's question tool on, as a plain chat does.
	questionTool bool
	// personReviews makes a person the approval reviewer.
	personReviews bool
	// dialog, when set, ends the session on the dialog it reads off the screen:
	// no turn completes while one is open.
	dialog func(rows []string) bool
}

// runPTY starts codex on a pty (not nativerunner.Pty, which hides the raw
// output), records the output with timestamps, answers OSC 7501 probes, types
// the prompt once codex reports idle, and stops at the rollout's task_complete
// or, for a dialog session, at the dialog.
func (d *Drivers) runPTY(spec ptySpec) (Recording, error) {
	bin, err := codexPath(d.Env)
	if err != nil {
		return Recording{}, err
	}
	tmp, err := d.ptyTempDir()
	if err != nil {
		return Recording{}, err
	}
	defer os.RemoveAll(tmp)
	codexHome := filepath.Join(tmp, "codex-home")
	if err := os.MkdirAll(codexHome, 0o700); err != nil {
		return Recording{}, err
	}
	realHome := sessionlookup.RootsFrom(d.Env).CodexHome
	for _, name := range []string{"auth.json", "config.toml"} {
		if data, err := os.ReadFile(filepath.Join(realHome, name)); err == nil {
			if err := os.WriteFile(filepath.Join(codexHome, name), data, 0o600); err != nil {
				return Recording{}, err
			}
		}
	}
	hookLog := filepath.Join(tmp, "hooks.log")
	script := filepath.Join(tmp, "hook.sh")
	if err := os.WriteFile(script, []byte(hookScript(hookLog)), 0o755); err != nil {
		return Recording{}, err
	}
	command := "sh " + shellQuote(script)
	args := harness.CodexArgs(harness.CodexArgsInput{
		WritableRoots: spec.roots,
		Hooks:         &harness.CodexHookCommands{Session: command, GuardBash: command, GuardQuestion: command},
		QuestionTool:  spec.questionTool,
	})
	if spec.personReviews {
		args = personReviewer(args)
	}
	// A fresh temp dir would otherwise stop at the trust dialog.
	for _, dir := range append([]string{spec.cwd}, spec.trust...) {
		// Codex keys trust by the resolved path (macOS temp dirs are symlinks).
		if resolved, err := filepath.EvalSymlinks(dir); err == nil {
			dir = resolved
		}
		// config.toml, not -c: -c does not clear the dialog for a linked worktree's repo root.
		f, err := os.OpenFile(filepath.Join(codexHome, "config.toml"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			return Recording{}, err
		}
		_, err = fmt.Fprintf(f, "\n[projects.%s]\ntrust_level = \"trusted\"\n", strconv.Quote(dir))
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return Recording{}, err
		}
	}
	// The question tool check needs a prompt that does not forbid the tool, as
	// the loop and chat prompts do.
	prompt := ""
	if spec.questionTool {
		prompt = harness.GXFilesSentence
	}
	args = codexHarness().Launch(harness.LaunchOptions{Args: args, Prompt: prompt}).Args

	cmd := exec.Command(bin, args...)
	cmd.Dir = spec.cwd
	cmd.Env = withEnv(d.Env, "CODEX_HOME="+codexHome)
	start := time.Now()
	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: ptyRows, Cols: ptyCols})
	if err != nil {
		return Recording{}, err
	}
	rec := &ptyRecorder{ptmx: ptmx, start: start, idle: make(chan struct{}), done: make(chan struct{})}
	go rec.copy()
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		_ = ptmx.Close()
		<-rec.done
	}()

	// failed keeps what was on the screen, for the doctor to show.
	failed := func(err error) (Recording, error) {
		return Recording{Frames: rec.snapshot()}, err
	}

	timeout := time.After(d.Timeout)
	select {
	case <-rec.idle:
	case <-rec.done:
		return failed(errors.New("codex exited before it reported idle"))
	case <-timeout:
		return failed(errors.New("codex never reported idle"))
	}
	for _, img := range spec.images {
		if _, err := io.WriteString(ptmx, "\x1b[200~"+img+"\x1b[201~"); err != nil {
			return failed(err)
		}
		time.Sleep(200 * time.Millisecond)
	}
	if _, err := io.WriteString(ptmx, spec.prompt); err != nil {
		return failed(err)
	}
	time.Sleep(200 * time.Millisecond)
	framesBefore := len(rec.snapshot())
	if _, err := io.WriteString(ptmx, "\r"); err != nil {
		return failed(err)
	}
	if d.afterPrompt != nil {
		go d.afterPrompt(codexHome)
	}
	if spec.recordOnly {
		time.Sleep(slashWait)
		var after bytes.Buffer
		for _, f := range rec.snapshot()[framesBefore:] {
			after.Write(f.Data)
		}
		note := "image chips cleared after " + spec.prompt
		if bytes.Contains(after.Bytes(), []byte("[Image #")) {
			note = "image chips kept after " + spec.prompt
		}
		return Recording{Frames: rec.snapshot(), Note: note}, nil
	}
	if spec.dialog != nil {
		if err := d.awaitDialog(rec, codexHome, spec.dialog, timeout); err != nil {
			return failed(err)
		}
		return Recording{Frames: rec.snapshot()}, nil
	}

	var rollouts []Rollout
	for {
		rollouts, err = readRollouts(codexHome)
		if err != nil {
			return failed(err)
		}
		if turnCompleted(rollouts) {
			break
		}
		select {
		case <-timeout:
			return failed(errors.New("no task_complete in the rollout before the timeout"))
		case <-rec.done:
			return failed(errors.New("codex exited before the turn completed"))
		case <-time.After(200 * time.Millisecond):
		}
	}
	time.Sleep(settle)
	if rollouts, err = readRollouts(codexHome); err != nil {
		return failed(err)
	}
	var hooks []string
	if data, err := os.ReadFile(hookLog); err == nil {
		hooks = strings.Fields(string(data))
	}
	return Recording{Frames: rec.snapshot(), Rollouts: rollouts, Hooks: hooks}, nil
}

func turnCompleted(rollouts []Rollout) bool {
	return slices.ContainsFunc(rollouts, func(r Rollout) bool { return bytes.Contains(r.Data, []byte(`"task_complete"`)) })
}

// awaitDialog returns once the screen reads as the dialog and gx saw a blocked
// report. Running out of time, a finished turn or an exit is no error: the
// checks judge the frames, so one broken signal does not fail the other's check.
func (d *Drivers) awaitDialog(rec *ptyRecorder, codexHome string, dialog func([]string) bool, timeout <-chan time.Time) error {
	var grace <-chan time.Time
	for {
		frames := rec.snapshot()
		blocked, err := blockedStatuses(frames)
		if err != nil {
			return err
		}
		read := screenReads(frames, dialog)
		if read && len(blocked) > 0 {
			return nil
		}
		if grace == nil && (read || len(blocked) > 0) {
			grace = time.After(d.dialogGrace)
		}
		rollouts, err := readRollouts(codexHome)
		if err != nil {
			return err
		}
		if turnCompleted(rollouts) {
			return nil
		}
		select {
		case <-grace:
			return nil
		case <-timeout:
			return nil
		case <-rec.done:
			return nil
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// ptyRecorder copies the pty's output into timestamped frames and answers the
// terminal-side half of OSC 7501.
type ptyRecorder struct {
	ptmx  io.ReadWriter
	start time.Time

	mu     sync.Mutex
	frames []Frame
	parser harness.ProgramStatusParser

	idle     chan struct{}
	idleOnce sync.Once
	done     chan struct{}
}

func (r *ptyRecorder) copy() {
	defer close(r.done)
	buf := make([]byte, 32*1024)
	for {
		n, err := r.ptmx.Read(buf)
		if n > 0 {
			chunk := bytes.Clone(buf[:n])
			r.mu.Lock()
			r.frames = append(r.frames, Frame{T: time.Since(r.start).Seconds(), Data: chunk})
			probes, reports := r.parser.Feed(chunk)
			r.mu.Unlock()
			for range probes {
				_, _ = io.WriteString(r.ptmx, harness.ProgramStatusProbe)
			}
			for _, rep := range reports {
				if rep.App == "codex" && rep.State == "idle" {
					r.idleOnce.Do(func() { close(r.idle) })
				}
			}
		}
		if err != nil {
			return
		}
	}
}

func (r *ptyRecorder) snapshot() []Frame {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.frames)
}

// hookScript logs each hook event name to log.
func hookScript(log string) string {
	return "payload=$(cat)\n" +
		"event=$(printf '%s' \"$payload\" | sed -n 's/.*\"hook_event_name\" *: *\"\\([A-Za-z]*\\)\".*/\\1/p')\n" +
		"printf '%s\\n' \"$event\" >> " + shellQuote(log) + "\n"
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// readRollouts is every rollout-*.jsonl under home/sessions, by base name.
func readRollouts(home string) ([]Rollout, error) {
	var out []Rollout
	err := filepath.WalkDir(filepath.Join(home, "sessions"), func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() || !strings.HasPrefix(e.Name(), "rollout-") || !strings.HasSuffix(e.Name(), ".jsonl") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		out = append(out, Rollout{Name: e.Name(), Data: data})
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return out, err
}

// tempDir is a fresh temp dir with symlinks resolved: the sandbox wants real
// paths, and macOS temp dirs sit behind one.
func tempDir(prefix string) (string, error) {
	dir, err := os.MkdirTemp("", prefix)
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	return real, nil
}

// codexPath finds codex on env's PATH; exec.Command would read this process's.
func codexPath(env []string) (string, error) {
	for _, dir := range filepath.SplitList(harness.LookupEnv(env, "PATH")) {
		p := filepath.Join(dir, "codex")
		if info, err := os.Stat(p); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return p, nil
		}
	}
	return "", errors.New("codex not found on PATH")
}

// git builds a git command that runs with the caller's env.
func (d *Drivers) git(args ...string) *exec.Cmd {
	cmd := exec.Command("git", args...)
	cmd.Env = d.Env
	return cmd
}

// withEnv returns env with each KEY=VALUE in set replacing any earlier KEY.
func withEnv(env []string, set ...string) []string {
	keys := map[string]bool{}
	for _, kv := range set {
		key, _, _ := strings.Cut(kv, "=")
		keys[key] = true
	}
	out := slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
		key, _, _ := strings.Cut(kv, "=")
		return keys[key]
	})
	return append(out, set...)
}

func runWithTimeout(cmd *exec.Cmd, timeout time.Duration) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return err
	case <-time.After(timeout):
		_ = cmd.Process.Kill()
		<-done
		return fmt.Errorf("timed out after %s", timeout)
	}
}
