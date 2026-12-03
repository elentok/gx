package agentlog

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/nativerunner/proctable"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/server/judges"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/transcript"
)

var (
	// ErrNoAgent: the ticket has no native agent directory.
	ErrNoAgent = errors.New("no agent log")

	errNoHome = errors.New("home directory unknown")
)

// transcriptPath is where claude keeps the transcript of the session started
// in cwd, "" when the home is unknown.
func (l Locator) transcriptPath(cwd, sessionID string) string {
	if l.Home == "" {
		return ""
	}
	return transcript.PathIn(l.Home, cwd, sessionID)
}

// codexHomeOf is where a's Codex agent keeps its rollouts: a judge's saved home,
// else CodexHome.
func (l Locator) codexHomeOf(a tickets.Address) (string, error) {
	home, err := judges.New(judges.Deps{StateDir: l.StateDir}).Records.SavedCodexHome(a)
	if err != nil {
		return "", err
	}
	if home = cmp.Or(home, l.CodexHome); home == "" {
		return "", errNoHome
	}
	return home, nil
}

// Log is where one agent's log lives.
type Log struct {
	// Path is the JSONL file to read from Offset: out.jsonl for a headless
	// agent, the claude transcript for a pty one. Empty when Pruned.
	Path   string
	Offset int64
	// Ended reports whether the agent is gone, so follow knows to stop.
	Ended func() bool
	// Pruned: retention removed the native log. Transcript still names the
	// claude transcript, which claude keeps on its own schedule.
	Pruned     bool
	Transcript string
	// PtyDir is a pty agent's directory, which holds its holder.sock,
	// screen.txt and raw.log. Empty for any other agent.
	PtyDir string
	// Render renders this log's lines; nil means Render.
	Render func([]byte) []string
}

// Locator finds an agent's log in the native agent directory.
type Locator struct {
	StateDir string
	// Home is the user's home, where claude keeps its transcripts. Empty means
	// unknown: a native claude agent then has no transcript path.
	Home string
	// CodexHome is the person's Codex home, which keeps their rollouts. Empty
	// means unknown.
	CodexHome string
	// Procs overrides the process table native liveness checks use.
	Procs proctable.ProcessTable
}

// AgentLog finds the log of a's agent.
func (l Locator) AgentLog(ctx context.Context, a tickets.Address) (Log, error) {
	label, _, _ := worktree.IterationIdentity(a.Epic, a.ID, "")
	path := filepath.Join(nativerunner.AgentsRoot(l.StateDir, a.Project), label)
	d, err := nativerunner.OpenDir(path)
	switch {
	case err == nil:
		var ptyDir string
		if d.PTY() {
			ptyDir = path
		}
		if d.Pruned() {
			return Log{Pruned: true, Transcript: l.transcriptPath(d.Meta.Cwd, d.Meta.SessionID), PtyDir: ptyDir}, nil
		}
		ended := func() bool {
			d, err := nativerunner.OpenDir(path)
			if err != nil {
				return false
			}
			live, err := d.Alive(l.Procs)
			return err == nil && !live
		}
		if d.ReadsTranscript() && string(d.Meta.Harness) == string(agent.AgentCodex) {
			home, err := l.codexHomeOf(a)
			if err != nil {
				return Log{}, err
			}
			id := cmp.Or(harness.ReadCodexSessionID(path), d.Meta.SessionID)
			p, ok, err := codexsession.RolloutPathIn(home, id)
			if err != nil {
				return Log{}, err
			}
			if !ok {
				return Log{}, fmt.Errorf("%w for %s: codex has no rollout yet", ErrNoAgent, a)
			}
			return Log{Path: p, Ended: ended, PtyDir: ptyDir, Render: RenderCodex}, nil
		}
		if d.ReadsTranscript() {
			if l.Home == "" {
				return Log{}, errNoHome
			}
			p := l.transcriptPath(d.Meta.Cwd, d.Meta.SessionID)
			return Log{Path: transcript.Resolve(p), Ended: ended, PtyDir: ptyDir}, nil
		}
		return Log{Path: d.Log(), Offset: d.Meta.Offset, Ended: ended}, nil
	case !errors.Is(err, agentrunner.ErrNotFound):
		return Log{}, err
	}

	return Log{}, fmt.Errorf("%w for %s", ErrNoAgent, a)
}
