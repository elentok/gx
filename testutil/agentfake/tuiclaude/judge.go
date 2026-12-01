package tuiclaude

import . "github.com/elentok/gx/testutil/agentfake"

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/elentok/gx/testutil/agentfake/judgeplay"
)

// judgeServer reads the gx_judge server of an inline --mcp-config value, nil
// when it names none.
func judgeServer(mcpConfig string) *judgeplay.Server {
	var cfg struct {
		MCPServers map[string]judgeplay.Server `json:"mcpServers"`
	}
	if json.Unmarshal([]byte(mcpConfig), &cfg) != nil {
		return nil
	}
	s, ok := cfg.MCPServers["gx_judge"]
	if !ok {
		return nil
	}
	return &s
}

// judgeConfig is the worker config the launch prompt plays a Judge from, nil when
// this prompt is not a scripted Judge's. Later prompts are plain ones.
func judgeConfig(t *tui) *WorkerConfig {
	if t.opts.prompt == "" || t.opts.judge == nil {
		return nil
	}
	cfg, _ := LoadWorkerConfig(t.pid.Cwd)
	if cfg.Judge == nil {
		return nil
	}
	return &cfg
}

// judgeTurn plays the Judge's script against the launch's MCP server, then ends
// the turn, or the agent when the script says so.
func judgeTurn(t *tui, text string, cfg WorkerConfig) error {
	t.prompt = text
	path, err := t.transcriptPath()
	if err != nil {
		return err
	}
	// The launch proof reads this record.
	if err := AppendMessage(path, "user", text); err != nil {
		return err
	}
	if err := t.setStatus(StatusBusy, ""); err != nil {
		return err
	}
	server := *t.opts.judge
	go func() {
		behaviour, err := playJudge(cfg, server)
		if err != nil {
			fmt.Fprintln(os.Stderr, "fakeclaude judge:", err)
		}
		if behaviour == judgeplay.BehaviourExit {
			// Long enough for the launch proof to see the turn.
			time.Sleep(stallTurnLength)
			_ = SendControl(t.ctlPath, Control{Action: ActionExit, Code: 1})
			return
		}
		time.Sleep(DesignTurnTime)
		_ = SendControl(t.ctlPath, Control{Action: ActionFinish})
	}()
	return nil
}

// playJudge plays one turn and returns the script's behaviour.
func playJudge(cfg WorkerConfig, server judgeplay.Server) (string, error) {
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
