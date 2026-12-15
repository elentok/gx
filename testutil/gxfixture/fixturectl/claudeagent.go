package fixturectl

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/claudefake"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/tickets"
)

// These actions steer one ticket agent of the fixture; their target is the
// ticket's address. `turn` also takes a session (claudesession.go).

const (
	// turnTimeout covers the successful turn, which runs `gx check`.
	turnTimeout = time.Minute
	agentPoll   = 100 * time.Millisecond
)

// agentReadyTimeout covers a just-started agent. A var so a test of the
// refusal does not wait it out.
var agentReadyTimeout = 10 * time.Second

// ticketAgent is the claudeAction of an action whose value is one ticket.
func ticketAgent(run func(output.Output, string) error) claudeAction {
	return claudeAction{parse: func(ticket string) (func(output.Output) error, error) {
		if ticket == "" {
			return nil, errors.New("needs a ticket")
		}
		return func(info output.Output) error { return run(info, ticket) }, nil
	}}
}

func parseAgentFail(value string) (func(output.Output) error, error) {
	fields := strings.Fields(value)
	if len(fields) != 2 || (fields[1] != "on" && fields[1] != "off") {
		return nil, fmt.Errorf("wants <ticket> on|off, got %q", value)
	}
	ticket, on := fields[0], fields[1] == "on"
	return func(info output.Output) error {
		if _, err := findAgent(info, ticket); err != nil {
			return err
		}
		return claudefake.Edit(info.ClaudeLogin.StateDir, func(s *claudefake.State) { s.SetAgentFail(ticket, on) })
	}, nil
}

// findAgent reads the launch record of the agent working on ticket.
func findAgent(info output.Output, ticket string) (nativerunner.Meta, error) {
	var m nativerunner.Meta
	addr, err := tickets.ParseAddress(ticket, tickets.AddressContext{})
	if err != nil {
		return m, err
	}
	path := filepath.Join(nativerunner.AgentsRoot(info.StateDir, addr.Project), runs.IterationLabel(ticket), nativerunner.MetaFile)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return m, fmt.Errorf("no agent for %s", ticket)
	}
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return m, fmt.Errorf("%s: %w", path, err)
	}
	return m, nil
}

func processUp(pid int) bool { return syscall.Kill(pid, 0) == nil }

// turnAgent makes the busy agent run its next turn and returns once it ended.
func turnAgent(info output.Output, ticket string) error {
	m, err := findAgent(info, ticket)
	if err != nil {
		return err
	}
	home := harness.LookupEnv(info.Env, "HOME")
	busy := func() bool {
		status, _ := agentfake.PidStatusFor(info.Env, m.SessionID)
		return status == agentfake.StatusBusy
	}
	var markerErr error
	if !testutil.Poll(agentReadyTimeout, agentPoll, func() bool {
		_, markerErr = os.Stat(agentfake.LoginTicketPath(home, m.SessionID))
		return markerErr == nil && busy()
	}) {
		if markerErr != nil {
			return fmt.Errorf("the agent of %s has no login-turns marker: %w", ticket, markerErr)
		}
		// An idle fake would answer with no status change to wait on.
		return fmt.Errorf("the agent of %s is not in a turn", ticket)
	}
	control := agentfake.Control{Action: agentfake.ActionTurn}
	if err := agentfake.SendControl(agentfake.TUIControlPath(home, m.SessionID), control); err != nil {
		return err
	}
	if !testutil.Poll(turnTimeout, agentPoll, func() bool { return !busy() || !processUp(m.PID) }) {
		return fmt.Errorf("the turn of %s did not end within %s", ticket, turnTimeout)
	}
	return nil
}

func killAgent(info output.Output, ticket string) error {
	m, err := findAgent(info, ticket)
	if err != nil {
		return err
	}
	// A zero pid would signal our own process group.
	if m.PID <= 0 || !processUp(m.PID) {
		return fmt.Errorf("the agent of %s is not running", ticket)
	}
	if err := syscall.Kill(m.PID, syscall.SIGKILL); err != nil {
		return fmt.Errorf("kill the agent of %s: %w", ticket, err)
	}
	if !testutil.Poll(agentReadyTimeout, agentPoll, func() bool {
		return errors.Is(syscall.Kill(m.PID, 0), syscall.ESRCH)
	}) {
		return fmt.Errorf("the agent of %s (pid %d) is still there", ticket, m.PID)
	}
	return nil
}
