package servertest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/ralphloop"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/deps"
	rlmerge "github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/ralphloop/ticketops"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/tickets"
)

// Target names the ticket a leftover iteration is staged for, as WriteTicket
// and SetProjectRepo made it.
type Target struct {
	Project, Epic, Ticket string
}

// Address is the ticket's address, e.g. "proj:epic-a/01".
func (tg Target) Address() string { return tg.Project + ":" + tg.Epic + "/" + tg.Ticket }

// Run is a claimed ticket and its iteration worktree.
type Run struct {
	Ticket   tickets.Ticket
	Worktree ralphloop.IterationWorktree
}

// LeaveRun stages what a server that died mid-iteration leaves behind: a
// claimed ticket, its worktree, and a runs.json entry. work is what the agent
// did in its worktree (nil leaves an empty claim). handle returns the entry's
// runner-specific fields (runner, session, pane, ...); LeaveRun adds the rest.
// It returns the worktree path and the ticket file.
func (h *Harness) LeaveRun(t *testing.T, store, repo string, tg Target, work func(wtPath string), handle func(Run) map[string]any) (wtPath, ticketPath string) {
	t.Helper()
	var workFn func(string) error
	if work != nil {
		workFn = func(wt string) error { work(wt); return nil }
	}
	wtPath, ticketPath, err := StageLeftover(h.StateDir, store, repo, tg, workFn, handle)
	if err != nil {
		t.Fatal(err)
	}
	return wtPath, ticketPath
}

// StageLeftover is LeaveRun without a testing.T: it writes runs.json under
// stateDir and returns an error instead of failing a test.
func StageLeftover(stateDir, store, repo string, tg Target, work func(wtPath string) error, handle func(Run) map[string]any) (wtPath, ticketPath string, err error) {
	epics, err := tickets.Load(filepath.Join(store, tg.Project))
	if err != nil {
		return "", "", err
	}
	var tk tickets.Ticket
	found := false
	for _, e := range epics {
		if e.Name != tg.Epic {
			continue
		}
		for _, c := range e.Tickets {
			if c.Identifier == tg.Ticket {
				tk, found = c, true
			}
		}
	}
	if !found {
		return "", "", fmt.Errorf("no ticket %s in %s", tg.Ticket, store)
	}
	if err := ticketops.Claim(tk.Path); err != nil {
		return "", "", err
	}
	wt, err := ralphloop.PrepareIteration(deps.DefaultDeps(), ralphloop.OneIteration{
		RepoDir: repo, Epic: tg.Epic, ScratchDir: store, Agent: agent.AgentClaude, Ticket: tk,
	})
	if err != nil {
		return "", "", err
	}
	if work != nil {
		if err := work(wt.Path); err != nil {
			return "", "", err
		}
	}

	entry := handle(Run{Ticket: tk, Worktree: wt})
	for k, v := range map[string]any{
		"address": tg.Address(), "agent": "claude", "root": tg.Project + ":" + tg.Epic,
		"repo": repo, "base": wt.Base(), "ticket_path": tk.Path,
	} {
		entry[k] = v
	}
	data, err := json.Marshal([]map[string]any{entry})
	if err != nil {
		return "", "", err
	}
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return "", "", err
	}
	if err := os.WriteFile(filepath.Join(stateDir, "runs.json"), data, 0o600); err != nil {
		return "", "", err
	}
	return wt.Path, tk.Path, nil
}

// LeaveRecordedRun is LeaveRun for a run whose runs.json handle names runner,
// with pane p1, tab t1 and workspace w1. The runner need not exist: a leftover
// test uses it to stage a run recorded under a removed runner such as "herdr".
func (h *Harness) LeaveRecordedRun(t *testing.T, store, repo string, tg Target, runner string, work func(wtPath string)) (wtPath, ticketPath string) {
	t.Helper()
	return h.LeaveRun(t, store, repo, tg, work, func(Run) map[string]any {
		return map[string]any{"runner": runner, "pane": "p1", "tab": "t1", "workspace": "w1"}
	})
}

// StartPtyAgent starts a live agent on project's pty runner, as an earlier
// server's launch would have. Starts does not count it.
func (h *Harness) StartPtyAgent(t *testing.T, project string, opts agentrunner.StartOptions) agentrunner.Session {
	t.Helper()
	// The embedded Pty is what keeps the launch out of Starts.
	session, err := h.cfg.RunnerFor("pty", project).(*ptyRunner).Pty.Start(opts)
	if err != nil {
		t.Fatal(err)
	}
	return session
}

// LeavePtyRun stages a leftover iteration of tg on the pty runner. The next
// Restart reclaims it.
//
// work is what the agent did in its worktree; nil leaves an empty claim. A live
// run is a real holder and TUI fake the reclaim reattaches to. A dead run is an
// agent directory whose holder and agent are gone.
func (h *Harness) LeavePtyRun(t *testing.T, store, repo string, tg Target, live bool, work func(wtPath string)) (wtPath, ticketPath string) {
	t.Helper()
	return h.LeaveRun(t, store, repo, tg, work, func(r Run) map[string]any {
		wt := r.Worktree
		label, _, _ := worktree.IterationIdentity(tg.Epic, r.Ticket.Identifier, "")
		session := agentrunner.Session{Label: label, ID: label, SessionID: "dead-session"}
		if live {
			session = h.StartPtyAgent(t, tg.Project, agentrunner.StartOptions{
				Label: label, Epic: tg.Epic, Cwd: wt.Path, Kind: agentrunner.Kind("claude"),
			})
		} else {
			dir := filepath.Join(nativerunner.AgentsRoot(h.StateDir, tg.Project), label)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			meta := nativerunner.Meta{
				Runner: "pty", PID: deadPID, PIDStart: "gone", HolderPID: deadPID, HolderPIDStart: "gone",
				SessionID: "dead-session", Label: label, Epic: tg.Epic, Cwd: wt.Path,
			}
			if err := nativerunner.WriteMeta(dir, meta); err != nil {
				t.Fatal(err)
			}
		}
		return map[string]any{"runner": "pty", "session": session}
	})
}

// deadPID is a pid no process table lists.
const deadPID = 1<<31 - 2

// OrphanMergeLock leaves the lock a merge of epic's ticket 01 that died
// mid-flight would: a dead owner, no marker. It returns the lock's directory.
func (h *Harness) OrphanMergeLock(t *testing.T, epic string) string {
	t.Helper()
	// The lock root is the server's config's, not the process's.
	stateDir := filepath.Join(h.Env("XDG_STATE_HOME"), "gx")
	dir, err := rlmerge.MergeLockDirIn(stateDir, filepath.Join(h.TicketStore, "proj", epic))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	owner, _ := json.Marshal(rlmerge.MergeLockOwner{PID: deadPID, Time: time.Now().UTC(), Epic: epic, Ticket: "01"})
	if err := os.WriteFile(filepath.Join(dir, "land.lock"), owner, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}
