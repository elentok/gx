package codex

import (
	"fmt"
	"os"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/agentfake/judgeplay"
)

// judgeServerKey is the -c key of a Judge's MCP server.
const judgeServerKey = "mcp_servers.gx_judge"

// exitDelay is how long a failing Judge's turn stays busy, long enough for the
// launch proof to see it.
const exitDelay = 1500 * time.Millisecond

// parseJudgeServer reads the inline table of `-c mcp_servers.gx_judge=<table>`.
func parseJudgeServer(value string) (*judgeplay.Server, error) {
	var doc struct {
		Server struct {
			Command string
			Args    []string
			Env     map[string]string
		}
	}
	if _, err := toml.Decode("server = "+value, &doc); err != nil {
		return nil, fmt.Errorf("fakecodex: judge server %q: %w", value, err)
	}
	s := &judgeplay.Server{Command: doc.Server.Command, Args: doc.Server.Args}
	for k, v := range doc.Server.Env {
		s.Env = append(s.Env, k+"="+v)
	}
	return s, nil
}

// judgeConfig is the worker config this prompt plays a Judge from, nil when it
// is not a scripted Judge's.
func (c *codexFake) judgeConfig() *agentfake.WorkerConfig {
	if c.judge == nil {
		return nil
	}
	cfg, _ := agentfake.LoadWorkerConfig(c.cwd)
	if cfg.Judge == nil {
		return nil
	}
	return &cfg
}

// judgeTurn starts the turn and plays the Judge's script against its MCP
// server, then finishes the turn, or ends the agent when the script says so.
func (c *codexFake) judgeTurn(text string, cfg agentfake.WorkerConfig) error {
	if err := c.startTurn(text); err != nil {
		return err
	}
	server := *c.judge
	go func() {
		behaviour, err := agentfake.PlayJudge(cfg, server)
		if err != nil {
			fmt.Fprintln(os.Stderr, "fakecodex judge:", err)
		}
		if behaviour == judgeplay.BehaviourExit {
			time.Sleep(exitDelay)
			_ = agentfake.SendControl(c.ctlPath, agentfake.Control{Action: agentfake.ActionExit, Code: 1})
			return
		}
		time.Sleep(agentfake.DesignTurnTime)
		_ = agentfake.SendControl(c.ctlPath, agentfake.Control{Action: agentfake.ActionFinish})
	}()
	return nil
}
