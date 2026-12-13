package serverctl

import (
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/herdr"
)

// LiveProbe asks the real machine. herdr.Ping has no timeout of its own, so it
// is raced against one; a ping that loses keeps running until herdr answers.
var LiveProbe = agentrunner.Probe{
	LookPath: exec.LookPath,
	PingHerdr: func(timeout time.Duration) error {
		done := make(chan error, 1)
		go func() { done <- herdr.Ping() }()
		select {
		case err := <-done:
			return err
		case <-time.After(timeout):
			return fmt.Errorf("herdr did not answer within %v", timeout)
		}
	},
}

// preflightAgentRunner resolves the agent-runner setting before the server
// starts. The server log is only opened inside server.New, so the outcome is
// appended to logPath directly; on error the caller exits without serving.
// deprecated is config.AgentRunnerDeprecated: the file said herdr. A PATH among
// agentVars (the global list's variables) is where claude and codex are looked
// up, as at a launch.
func preflightAgentRunner(setting string, deprecated bool, defaultHarness string, agentVars []string, p agentrunner.Probe, logPath string) (agentrunner.Choice, error) {
	if slices.ContainsFunc(agentVars, func(kv string) bool { return strings.HasPrefix(kv, "PATH=") }) {
		p.LookPath = func(program string) (string, error) { return brief.LookPath(agentVars, program) }
	}
	choice, err := agentrunner.Select(setting, defaultHarness, p)
	_ = os.MkdirAll(filepath.Dir(logPath), 0o700)
	if f, ferr := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); ferr == nil {
		log := slog.New(slog.NewJSONHandler(f, nil))
		if deprecated {
			log.Warn(agentrunner.HerdrRemovedWarning)
		}
		if err != nil {
			log.Error("agent-runner preflight failed", "setting", setting, "err", err)
		} else {
			log.Info("agent-runner selected", "setting", setting, "runner", string(choice))
		}
		_ = f.Close()
	}
	if err != nil {
		return "", fmt.Errorf("gx server cannot start: %w", err)
	}
	return choice, nil
}
