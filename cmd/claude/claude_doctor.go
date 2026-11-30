package claude

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/claudedoctor"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/nativerunner"
)

type claudeDoctorOptions struct {
	runner string
	json   bool
	record string
	// table overrides claudedoctor.Table so tests never run live checks.
	table []claudedoctor.Check
}

func newClaudeDoctorCmd(d Deps) *cobra.Command {
	var opts claudeDoctorOptions

	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "check the claude features gx's native runners rely on",
		Long: `Check the claude features gx's native runners rely on.

Prints one PASS|FAIL|SKIP line per check and exits 1 on any FAIL. A check
whose dependency did not pass is skipped. A FAIL shows the last screen of its
session under the line.`,
		Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			src := liveDoctorSource()
			if opts.record != "" {
				src = claudedoctor.Record(src, opts.record)
			}
			var fixtureVersion string
			if fixtures, err := claudedoctor.FixtureSource(); err == nil {
				fixtureVersion = fixtures.ClaudeVersion
			}
			return runClaudeDoctor(d, opts, src, fixtureVersion)
		},
	}
	cmd.Flags().StringVar(&opts.runner, "runner", "", "runner to check: headless|pty (default: pty if config agent-runner is pty, else headless)")
	cmd.Flags().BoolVar(&opts.json, "json", false, "print results as a JSON array of {runner,name,mode,status,detail,screen}")
	cmd.Flags().StringVar(&opts.record, "record", "", "save each canned session's raw events, screen frames and status snapshots to this directory, in test-fixture format")
	return cmd
}

// liveDoctorSource runs checks against the installed claude.
func liveDoctorSource() claudedoctor.Source {
	// Run from inside a claude session, the inherited CLAUDE_CODE_CHILD_SESSION
	// marker makes the child skip writing its transcript, which the checks read.
	env := append(os.Environ(), "CLAUDE_CODE_FORCE_SESSION_PERSISTENCE=1")
	ptyRun := sync.OnceValues(func() (claudedoctor.Recording, error) { return livePty(env) })
	src := claudedoctor.Source{
		Live: true,
		Env:  env,
		Session: func(name string) (claudedoctor.Recording, error) {
			if claudedoctor.IsDialogSession(name) {
				return liveDialog(env, name)
			}
			switch name {
			case "turn", "pty-rate-limit":
				// pty-rate-limit reads a real turn's lines with the same reader;
				// a live run is never rate limited, so it passes on "no API error".
				events, err := liveTurn(env)
				return claudedoctor.Recording{Events: events}, err
			case "pty-status", "pty-trust", "pty-startup":
				return ptyRun()
			case "pty-image-paste":
				return liveImage(env, claudedoctor.PtyImagePaste)
			case "pty-image-slash":
				return liveImage(env, claudedoctor.PtyImageSlash)
			}
			return claudedoctor.Recording{}, fmt.Errorf("%w: %s", claudedoctor.ErrNoLiveSession, name)
		},
	}
	version := exec.Command("claude", "--version")
	version.Env = env
	if out, err := version.Output(); err == nil {
		src.ClaudeVersion = claudedoctor.ParseVersion(string(out))
	}
	return src
}

// livePty runs one real claude through the PTY runner in a fresh temp dir, so
// it shows the trust dialog, then opens /model to reach a waiting status. One
// run serves every pty session.
func livePty(env []string) (claudedoctor.Recording, error) {
	return inFreshPty(env, func(p *nativerunner.Pty, cwd string) (claudedoctor.Recording, error) {
		return claudedoctor.PtyLive(p, cwd, func(s agentrunner.Session) error {
			if err := p.Prompt(s, "/model"); err != nil {
				return err
			}
			_, err := p.Wait(s, []agentrunner.State{agentrunner.StateBlocked}, 30*time.Second)
			return err
		})
	})
}

// inFreshPty runs drive with a PTY runner and a cwd, each in its own temp dir.
func inFreshPty(env []string, drive func(p *nativerunner.Pty, cwd string) (claudedoctor.Recording, error)) (claudedoctor.Recording, error) {
	// Short root: holder.sock lives under it and socket paths are length-capped.
	root, err := os.MkdirTemp("", "gxd")
	if err != nil {
		return claudedoctor.Recording{}, err
	}
	defer os.RemoveAll(root)
	cwd, err := os.MkdirTemp("", "gx-doctor-pty-")
	if err != nil {
		return claudedoctor.Recording{}, err
	}
	defer os.RemoveAll(cwd)
	return drive(&nativerunner.Pty{Root: root, Env: env}, cwd)
}

// liveImage runs one real claude through drive with a fresh cwd and an image
// folder, each in its own temp dir.
func liveImage(env []string, drive func(p *nativerunner.Pty, cwd, dataDir string) (claudedoctor.Recording, error)) (claudedoctor.Recording, error) {
	return inFreshPty(env, func(p *nativerunner.Pty, cwd string) (claudedoctor.Recording, error) {
		dataDir, err := os.MkdirTemp("", "gx-doctor-img-")
		if err != nil {
			return claudedoctor.Recording{}, err
		}
		defer os.RemoveAll(dataDir)
		return drive(p, cwd, dataDir)
	})
}

// liveDialog runs one real claude that draws session's dialog.
func liveDialog(env []string, session string) (claudedoctor.Recording, error) {
	return inFreshPty(env, func(p *nativerunner.Pty, cwd string) (claudedoctor.Recording, error) {
		return claudedoctor.PtyDialog(p, cwd, session)
	})
}

// liveTurn runs one real headless turn and returns its raw events.
func liveTurn(env []string) ([]json.RawMessage, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return nil, err
	}
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	id := fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
	msg, err := json.Marshal(map[string]any{
		"type":    "user",
		"uuid":    id,
		"message": map[string]any{"role": "user", "content": "reply with the word ok"},
	})
	if err != nil {
		return nil, err
	}
	cmd := exec.Command("claude", "-p", "--input-format", "stream-json", "--output-format", "stream-json",
		"--verbose", "--session-id", id)
	cmd.Env = env
	cmd.Stdin = strings.NewReader(string(msg) + "\n")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("claude -p: %w", err)
	}
	var events []json.RawMessage
	for _, line := range bytes.Split(out, []byte("\n")) {
		if line = bytes.TrimSpace(line); len(line) > 0 && json.Valid(line) {
			events = append(events, json.RawMessage(bytes.Clone(line)))
		}
	}
	return events, nil
}

// defaultDoctorRunner maps the config agent-runner to the runner doctor
// checks, plus the header explaining it. auto (and an empty value) means pty,
// as in agentrunner.Select; only headless stays headless.
func defaultDoctorRunner(agentRunner string) (runner, header string) {
	if agentRunner == "" {
		agentRunner = string(agentrunner.ChoiceAuto)
	}
	runner = string(agentrunner.ChoicePTY)
	if agentRunner == string(agentrunner.ChoiceHeadless) {
		runner = string(agentrunner.ChoiceHeadless)
	}
	return runner, fmt.Sprintf("runner: %s (agent-runner %s)", runner, agentRunner)
}

func runClaudeDoctor(d Deps, opts claudeDoctorOptions, src claudedoctor.Source, fixtureVersion string) error {
	var runnerHeader string
	if opts.runner == "" {
		cfg, err := d.LoadConfig()
		if err != nil {
			return err
		}
		opts.runner, runnerHeader = defaultDoctorRunner(cfg.AgentRunner)
	}
	runner := agentrunner.Choice(opts.runner)
	if runner != agentrunner.ChoiceHeadless && runner != agentrunner.ChoicePTY {
		return fmt.Errorf("unknown --runner %q (want headless or pty)", opts.runner)
	}
	if src.Live && claudedoctor.NewerThanFixtures(src.ClaudeVersion, fixtureVersion) {
		fmt.Fprintf(d.Stderr, "warning: claude %s is newer than the test fixtures (%s); refresh them with --record\n", src.ClaudeVersion, fixtureVersion)
	}

	table := opts.table
	if table == nil {
		table = claudedoctor.Table
	}
	results := claudedoctor.Run(table, runner, src)

	if opts.json {
		if results == nil {
			results = []claudedoctor.Result{}
		}
		data, err := json.Marshal(results)
		if err != nil {
			return err
		}
		fmt.Fprintln(d.Stdout, string(data))
	} else {
		if runnerHeader != "" {
			fmt.Fprintln(d.Stdout, runnerHeader)
		}
		version := src.ClaudeVersion
		if version == "" {
			version = "unknown"
		}
		fmt.Fprintf(d.Stdout, "claude %s (MinClaudeVersion %s)\n", version, nativerunner.MinClaudeVersion)
		for _, r := range results {
			fmt.Fprintf(d.Stdout, "%s %s - %s\n", r.Status, r.Name, r.Detail)
			cmdbase.PrintDoctorScreen(d.Stdout, r.Screen)
		}
	}

	for _, r := range results {
		if r.Status == claudedoctor.Fail {
			return &cmdbase.ExitError{Code: 1}
		}
	}
	return nil
}
