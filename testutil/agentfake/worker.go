package agentfake

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/elentok/gx/check"
	"github.com/elentok/gx/testutil/agentfake/judgeplay"
	"github.com/elentok/gx/tickets/schema"
)

// WorkerConfigFile is read from the agent's working directory (the iteration
// worktree, so it must be committed in the repo). The server launches the
// agent with fixed args and no env, so this file is the worker's only knob.
const WorkerConfigFile = ".agentfake-worker.json"

// UncommittedFile is the file BehaviourWriteAsk leaves untracked in the worktree.
const UncommittedFile = "uncommitted-note.txt"

// StartedSuffix names the marker file (Hold + StartedSuffix) the worker creates
// once it has received a prompt, so tests can wait on the prompt arriving
// instead of on a terminal state.
const StartedSuffix = ".started"

// ExitedSuffix names the marker file (Hold + ExitedSuffix) the TUI fake creates
// as it exits after its asking turn (ExitAfterAsk), so a test can wait for the
// agent to be gone before it answers.
const ExitedSuffix = ".exited"

// WorkerConfig tells WorkTicket how to finish a ticket.
type WorkerConfig struct {
	// ExitAfterAsk makes the TUI fake exit once the turn that asked is over, as
	// an agent that is gone by the time its question is answered.
	ExitAfterAsk bool     `json:"exit_after_ask,omitempty"`
	Gx           string   `json:"gx"`             // gx binary used to report the iteration finished
	Env          []string `json:"env,omitempty"`  // KEY=VALUE entries gx runs with (XDG dirs)
	Hold         string   `json:"hold,omitempty"` // while this file exists the agent stays "working"
	// HoldTimeout is a Go duration after which the hold is ignored, so a flow
	// that forgets to release it cannot hang; empty means no limit.
	HoldTimeout string `json:"hold_timeout,omitempty"`
	// Behaviour maps a ticket address to what the worker does with it:
	// BehaviourFinish (the default), BehaviourAsk, BehaviourFail or BehaviourPermission.
	Behaviour map[string]string `json:"behaviour,omitempty"`
	// RateLimitReset is a Go duration: how far ahead of now a BehaviourRateLimit
	// error puts its reset clock. Empty means DefaultRateLimitReset.
	RateLimitReset string `json:"ratelimit_reset,omitempty"`
	// RateLimitFromUsage makes the TUI fake's BehaviourRateLimit message name no
	// clock time, so the reset comes from the Usage windows (Unix seconds)
	// instead of a message that only has minute resolution.
	RateLimitFromUsage bool `json:"ratelimit_from_usage,omitempty"`
	// Design scripts the design agent's turns, one DesignTurn* kind per prompt
	// in order. Empty means today's behaviour: a round per /gx-design prompt,
	// the run-end message for any other text.
	Design []string `json:"design,omitempty"`
	// DesignHold makes the first design turn stay busy, with no reply, while the
	// Hold file exists. WorkTicket's hold never reaches a design turn.
	DesignHold bool `json:"design_hold,omitempty"`
	// DesignByMap scripts the turns of one map's design session, by the map's
	// address; it wins over Design for a /gx-design prompt naming that address.
	DesignByMap map[string][]string `json:"design_by_map,omitempty"`
	// DesignTextByMap is the text of a DesignTurnScripted turn, by the map's
	// address: the whole assistant message, played as is. It is tied to the
	// DesignByMap entry of the same address; a scripted turn without text panics.
	DesignTextByMap map[string]string `json:"design_text_by_map,omitempty"`
	// Judge scripts the TUI fake's judge launches. Nil plays none: other tests
	// launch judge args whose MCP command is a test binary with no dispatch.
	Judge *judgeplay.Config `json:"judge,omitempty"`
	// Chat makes a plain prompt a chat turn: the person message and a scripted
	// reply land in the transcript and the turn ends. Off, a plain prompt only
	// sets the fake busy.
	Chat bool `json:"chat,omitempty"`
	// Transcript makes a ticket's skill prompt land in the session transcript, as
	// real Claude records it, so the run counts as having a transcript.
	Transcript bool `json:"transcript,omitempty"`
	// Usage is the rate-limit usage the TUI fake reports to the statusLine
	// command after each turn. Nil leaves rate_limits out, like an API-key account.
	Usage *UsageConfig `json:"usage,omitempty"`
	// CodexUsage is the weekly window the Codex fake writes into its rollout as a
	// token_count sample when it gets a ticket prompt. Nil writes none.
	CodexUsage *UsageWindow `json:"codex_usage,omitempty"`
}

// UsageConfig is one account's rate-limit windows. ResetsAt is Unix seconds.
type UsageConfig struct {
	FiveHour UsageWindow `json:"five_hour"`
	SevenDay UsageWindow `json:"seven_day"`
}

type UsageWindow struct {
	UsedPercentage float64 `json:"used_percentage"`
	ResetsAt       int64   `json:"resets_at"`
}

// What a worker does with a ticket.
const (
	// BehaviourFinish commits and reports the iteration finished.
	BehaviourFinish = "finish"
	// BehaviourAsk pauses the ticket with a question and commits nothing.
	BehaviourAsk = "ask"
	// BehaviourAskOptions is BehaviourAsk with a lettered options question whose
	// options carry consequences.
	BehaviourAskOptions = "ask-options"
	// BehaviourAskPermission asks like BehaviourAskOptions, then blocks on a Bash
	// permission prompt once the ticket is paused; allowing it leaves the agent
	// idle. Only the Claude TUI fake blocks.
	BehaviourAskPermission = "ask-permission"
	// BehaviourWriteAsk leaves an uncommitted file in the worktree and asks. A
	// relaunch that still sees the file finishes the ticket instead, so the
	// worktree's survival is what lets it end.
	BehaviourWriteAsk = "write-ask"
	// BehaviourRefuseAsk commits, reports finished without running `gx check` so
	// the finish guard refuses, then pauses the ticket with a question.
	BehaviourRefuseAsk = "refuse-ask"
	// BehaviourFail commits and reports nothing. The TUI fake then exits non-zero,
	// which the server reads as a failed run.
	BehaviourFail = "fail"
	// BehaviourAskEmptyFinish asks on its first run. A relaunch that sees the
	// file that ask left reports finished with no commit, which the server
	// pauses as zero-commit, then commits and reports finished again once the
	// Hold file is gone: a late finish a flow times by releasing the hold.
	BehaviourAskEmptyFinish = "ask-empty-finish"
	// BehaviourPermission blocks the TUI fake on a Bash permission prompt, which
	// only the pty runner can approve. WorkTicket itself does nothing for it.
	BehaviourPermission = "permission"
	// BehaviourRateLimit makes the TUI fake answer its prompt with a rate-limit
	// API error and go idle; the next prompt finishes the ticket.
	BehaviourRateLimit = "ratelimit"
	// BehaviourQuestionMenu blocks the TUI fake on a question menu, which is not
	// an approvable dialog; Esc leaves it and the next prompt finishes the ticket.
	BehaviourQuestionMenu = "question-menu"
	// BehaviourStall makes the TUI fake run its first prompt as an empty turn:
	// no work, no report, then idle. The next prompt finishes the ticket, so it
	// takes the server's stall nudge to get the ticket done.
	BehaviourStall = "stall"
	// BehaviourStallNoRecord is BehaviourStall for a session whose transcript
	// has no user record once the turn ends (the launch proof saw one first).
	BehaviourStallNoRecord = "stall-no-record"
	// BehaviourError makes the Codex fake end its first prompt with a non-usage
	// error (a model Codex rejects) and no rate-limit sample; the next prompt
	// finishes the ticket.
	BehaviourError = "error"
	// BehaviourNotes finishes like BehaviourFinish, after writing what a verify
	// or summary agent leaves in its ticket: a "## Verified" entry and an
	// "## Iteration summaries" entry.
	// BehaviourPRText writes a usable Resolution on a pr-text ticket and finishes it.
	BehaviourPRText = "pr-text"
	BehaviourNotes  = "notes"
	// BehaviourBackgroundTask makes the agent start a background task and end
	// its turn with the task still running: it never reports. The Claude fake
	// gives the task an output file and a real child process; the Codex fake
	// shows its background-terminal title.
	BehaviourBackgroundTask = "background-task"
	// BehaviourBackgroundDirty is BehaviourBackgroundTask that also leaves an
	// uncommitted file in the worktree.
	BehaviourBackgroundDirty = "background-dirty"
	// BehaviourStorm makes the agent fork StormDescendants processes and keep
	// working, as a test command that forks out of control would. It never
	// reports, so only a kill ends it.
	BehaviourStorm = "storm"
	// BehaviourBurst forks BurstDescendants processes for BurstHold, as a test
	// run that forks a lot and ends, then finishes. Under the default watchdog
	// limits nothing kills it.
	BehaviourBurst = "burst"
	// BehaviourUncheckedFinish is a verify agent that commits and reports
	// finished with no "## Verified" entries. Told which units are unchecked
	// (FinishBlockPrefix), it records them and reports finished again.
	BehaviourUncheckedFinish = "unchecked-finish"
	// BehaviourUncheckedForever is BehaviourUncheckedFinish that never records:
	// each block message gets another finished report.
	BehaviourUncheckedForever = "unchecked-forever"
)

// FinishBlockPrefix starts the message the server types when it refuses a
// verify finish that leaves units unchecked.
const FinishBlockPrefix = "You reported finished, but these units have no ## Verified entry"

// UncheckedAddress is the ticket whose behaviour is one of the unchecked-finish
// ones, for a block message that names no address.
func UncheckedAddress(cfg WorkerConfig) (string, bool) {
	for address, b := range cfg.Behaviour {
		if b == BehaviourUncheckedFinish || b == BehaviourUncheckedForever {
			return address, true
		}
	}
	return "", false
}

// uncheckedTurn is the unchecked-finish behaviours' turn. The first one commits
// and reports finished with nothing recorded; a later one (the committed file
// is the sign of the first) answers the block message.
func uncheckedTurn(cfg WorkerConfig, address string) error {
	if !FileExists(doneFileName(address)) {
		if err := commitWork(address); err != nil {
			return err
		}
		return reportFinished(cfg, address, true)
	}
	if cfg.Behaviour[address] == BehaviourUncheckedFinish {
		if err := writeNotes(cfg, address); err != nil {
			return err
		}
	}
	return reportFinished(cfg, address, true)
}

// StormDescendants is how many processes BehaviourStorm forks. A scenario sets
// its watchdog threshold below it.
const StormDescendants = 20

// BurstDescendants and BurstHold are the size and length of a BehaviourBurst
// tree. The hold spans more than one default watchdog poll.
const (
	BurstDescendants = 240
	BurstHold        = 13 * time.Second
)

// stormHold bounds how long a storming agent lingers if nothing kills it.
const stormHold = 5 * time.Minute

// StartsBackgroundTask reports whether a worker behaviour ends its turn on a
// running background task.
func StartsBackgroundTask(behaviour string) bool {
	return behaviour == BehaviourBackgroundTask || behaviour == BehaviourBackgroundDirty
}

// CodexModelError is the message the Codex fake ends a BehaviourError turn with,
// as recorded in docs/specs/codex-support-fixtures/rollouts/error-bad-model.jsonl.
const CodexModelError = "The 'gx-no-such-model' model is not supported when using Codex with a ChatGPT account."

// DefaultRateLimitReset is how far ahead a BehaviourRateLimit error puts the
// reset clock when WorkerConfig.RateLimitReset is empty.
const DefaultRateLimitReset = time.Minute

const askBody = "## Question\nWhich option should the fake worker take?\n\n## Handoff\nNo files touched; the fake worker waits for an answer.\n"

// askOptionsBody is askBody with an options block whose options carry
// consequences.
const askOptionsBody = "## Question\nWhich option should the fake worker take?\n\n" +
	"```gx-question\ntype: options\nrecommended: a\noptions:\n" +
	"  - id: a\n    label: Keep the cache\n    consequence: Reuses the warm cache and finishes sooner.\n" +
	"  - id: b\n    label: Rebuild it\n    consequence: Starts clean and takes longer.\n```\n\n" +
	"## Handoff\nNo files touched; the fake worker waits for an answer.\n"

// LoadWorkerConfig reads WorkerConfigFile from dir.
func LoadWorkerConfig(dir string) (WorkerConfig, error) {
	var cfg WorkerConfig
	raw, err := os.ReadFile(filepath.Join(dir, WorkerConfigFile))
	if err != nil {
		return cfg, err
	}
	return cfg, json.Unmarshal(raw, &cfg)
}

// WorkTicket does one ticket's work in the current directory as cfg says: it
// marks the prompt received, holds the finish while the Hold file exists, then
// finishes, asks or fails.
func WorkTicket(cfg WorkerConfig, address string) error {
	if address == ResolveConflictAddress {
		return ResolveConflict(cfg)
	}
	if cfg.Hold != "" {
		if err := os.WriteFile(cfg.Hold+StartedSuffix, nil, 0o644); err != nil {
			return err
		}
	}
	switch cfg.Behaviour[address] {
	case BehaviourFail:
		return nil
	case BehaviourConflict:
		WaitHold(cfg)
		return conflictWork(cfg, address)
	case BehaviourUncheckedFinish, BehaviourUncheckedForever:
		return uncheckedTurn(cfg, address)
	case BehaviourLoginTurns:
		// The launch turn already committed.
		return reportFinished(cfg, address, true)
	case BehaviourAsk:
		return askQuestion(cfg, address, askBody)
	case BehaviourAskOptions, BehaviourAskPermission:
		return askQuestion(cfg, address, askOptionsBody)
	case BehaviourRefuseAsk:
		return refuseThenAsk(cfg, address)
	case BehaviourAskEmptyFinish:
		if !FileExists(UncommittedFile) {
			if err := os.WriteFile(UncommittedFile, []byte("asked\n"), 0o644); err != nil {
				return err
			}
			return askQuestion(cfg, address, askBody)
		}
		if err := reportFinished(cfg, address, false); err != nil {
			return err
		}
		go func() {
			WaitHold(cfg)
			_ = finishTicket(cfg, address)
		}()
		return nil
	case BehaviourWriteAsk:
		if !FileExists(UncommittedFile) {
			if err := os.WriteFile(UncommittedFile, []byte("kept\n"), 0o644); err != nil {
				return err
			}
			return askQuestion(cfg, address, askBody)
		}
	case BehaviourStorm:
		var tree DescendantTree
		if err := tree.Start(StormDescendants, 1); err != nil {
			return err
		}
		time.Sleep(stormHold)
		tree.Stop()
		return nil
	case BehaviourBurst:
		var tree DescendantTree
		if err := tree.Start(BurstDescendants, 1); err != nil {
			return err
		}
		time.Sleep(BurstHold)
		tree.Stop()
	case BehaviourBackgroundTask:
		return nil
	case BehaviourBackgroundDirty:
		return os.WriteFile(UncommittedFile, []byte("kept\n"), 0o644)
	}
	WaitHold(cfg)
	if cfg.Behaviour[address] == BehaviourPRText {
		if err := writeSection(cfg, address, "Resolution", "Title: Add ticket search\n\nBody:\nSearch tickets by title and body.\n"); err != nil {
			return err
		}
		return reportFinished(cfg, address, false, "--commitless", "true")
	}
	return finishTicket(cfg, address)
}

// PlayJudge plays one Judge turn from cfg's script against server and returns
// the script's behaviour, which an exit one asks the fake to act on.
func PlayJudge(cfg WorkerConfig, server judgeplay.Server) (string, error) {
	play, err := judgeplay.Start(context.Background(), *cfg.Judge, server)
	if err != nil {
		return "", err
	}
	behaviour := play.Behaviour()
	if behaviour == "" {
		err = play.Ready()
		if err == nil {
			err = play.Work(func() { WaitHold(cfg) })
		}
	}
	return behaviour, errors.Join(err, play.Close())
}

func WaitHold(cfg WorkerConfig) {
	limit, _ := time.ParseDuration(cfg.HoldTimeout)
	start := time.Now()
	for FileExists(cfg.Hold) && (limit <= 0 || time.Since(start) < limit) {
		time.Sleep(100 * time.Millisecond)
	}
}

// WaitTicketLeavesClaimed polls the ticket until it is no longer claimed (the
// server has adopted the agent's report) or limit passes.
func WaitTicketLeavesClaimed(cfg WorkerConfig, address string, limit time.Duration) {
	start := time.Now()
	for time.Since(start) < limit {
		cmd := exec.Command(cfg.Gx, "tickets", "show", address)
		cmd.Env = append(os.Environ(), cfg.Env...)
		if out, err := cmd.Output(); err == nil && !strings.Contains(string(out), "\nstatus: claimed\n") {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func askQuestion(cfg WorkerConfig, address, body string) error {
	cmd := exec.Command(cfg.Gx, "tickets", "ask", address, "--body", "-")
	cmd.Env = append(os.Environ(), cfg.Env...)
	cmd.Stdin = strings.NewReader(body)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("gx tickets ask: %w\n%s", err, out)
	}
	return nil
}

// refuseThenAsk commits, reports finished with no `gx check` run, expects the
// finish guard to refuse, then asks.
func refuseThenAsk(cfg WorkerConfig, address string) error {
	if err := commitWork(address); err != nil {
		return err
	}
	cmd := exec.Command(cfg.Gx, "tickets", "set", address, "--iteration-status", "finished")
	cmd.Env = append(os.Environ(), cfg.Env...)
	if out, err := cmd.CombinedOutput(); err == nil {
		return fmt.Errorf("gx tickets set: the finish guard accepted a finish with no check run\n%s", out)
	}
	return askQuestion(cfg, address, askBody)
}

func doneFileName(address string) string {
	return "done-" + strings.NewReplacer(":", "-", "/", "-").Replace(address) + ".txt"
}

func commitWork(address string) error {
	name := doneFileName(address)
	if err := os.WriteFile(name, []byte("done\n"), 0o644); err != nil {
		return err
	}
	for _, args := range [][]string{
		{"git", "add", name},
		{"git", "-c", "user.name=agentfake", "-c", "user.email=agentfake@example.com", "commit", "-m", "work on " + address},
	} {
		if out, err := exec.Command(args[0], args[1:]...).CombinedOutput(); err != nil {
			return fmt.Errorf("%s: %w\n%s", strings.Join(args, " "), err, out)
		}
	}
	return nil
}

// writeNotes leaves the entries a verify or summary agent writes: one verified
// story at the commit just made, and one iteration summary.
func writeNotes(cfg WorkerConfig, address string) error {
	head, err := exec.Command("git", "rev-parse", "--short", "HEAD").Output()
	if err != nil {
		return err
	}
	key := "Story 1: the fake story"
	show := exec.Command(cfg.Gx, "tickets", "show", address, "--section", schema.StoriesHeading)
	show.Env = append(os.Environ(), cfg.Env...)
	if out, err := show.Output(); err == nil {
		// The ticket owns its unit keys; a verify agent copies one.
		if units := schema.ParseStories(schema.SetSection("", schema.StoriesHeading, string(out))); len(units) > 0 {
			key = units[len(units)-1]
		}
	}
	verified := schema.AppendVerified("", schema.VerifiedEntry{Story: key, Verdict: "pass", Commit: strings.TrimSpace(string(head))})
	summary := schema.AppendIterationSummary("", schema.IterationSummary{
		SessionID: "fake-session", Time: time.Now(), Label: "agent",
		Did: "Verified the fake story.", WentWrong: "Nothing.", Decisions: "None.", Left: "Nothing.",
		RedFirst: "n/a: fake agent",
	})
	for _, s := range [][2]string{{schema.VerifiedHeading, verified}, {schema.IterationSummaryHeading, summary}} {
		if err := writeSection(cfg, address, s[0], schema.Section(s[1], s[0])); err != nil {
			return err
		}
	}
	return nil
}

func writeSection(cfg WorkerConfig, address, heading, content string) error {
	cmd := exec.Command(cfg.Gx, "tickets", "section", address, heading, "-")
	cmd.Env = append(os.Environ(), cfg.Env...)
	cmd.Stdin = strings.NewReader(content)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("gx tickets section %s: %w\n%s", heading, err, out)
	}
	return nil
}

// onBranch is false in a detached worktree or outside a repo, where the server
// runs a commitless ticket (ralphloop.PrepareCommitless).
func onBranch() bool {
	return exec.Command("git", "symbolic-ref", "-q", "HEAD").Run() == nil
}

// finishCommitless writes a fixed Result and reports a finish with no commit.
func finishCommitless(cfg WorkerConfig, address string) error {
	if err := writeSection(cfg, address, "Result", "The fake agent finished without a commit.\n"); err != nil {
		return err
	}
	return reportFinished(cfg, address, false, "--commitless", "true")
}

func finishTicket(cfg WorkerConfig, address string) error {
	if !onBranch() {
		return finishCommitless(cfg, address)
	}
	if err := commitWork(address); err != nil {
		return err
	}
	if cfg.Behaviour[address] == BehaviourNotes {
		if err := writeNotes(cfg, address); err != nil {
			return err
		}
	}
	return reportFinished(cfg, address, true)
}

// reportFinished runs `gx check` and reports the iteration finished. The
// finish guard refuses a branch with commits and no passing check run, so
// withCheck can be false only for a finish with no commits.
func reportFinished(cfg WorkerConfig, address string, withCheck bool, extra ...string) error {
	steps := [][]string{append([]string{"tickets", "set", address, "--iteration-status", "finished"}, extra...)}
	if withCheck {
		steps = append([][]string{{"check"}}, steps...)
	}
	for _, args := range steps {
		cmd := exec.Command(cfg.Gx, args...)
		cmd.Env = append(os.Environ(), cfg.Env...)
		out, err := cmd.CombinedOutput()
		var exit *exec.ExitError
		if errors.As(err, &exit) && args[0] == "check" && exit.ExitCode() == check.ExitNone {
			continue // nothing applies to the fixture repo, which the guard accepts
		}
		if err != nil {
			return fmt.Errorf("gx %s: %w\n%s", args[0], err, out)
		}
	}
	return nil
}

func FileExists(path string) bool {
	if path == "" {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
}
