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

// judgeScripts is the judge config the launch prompt runs on, nil when this
// prompt is not a scripted Judge's. Later prompts are plain ones.
func (t *tui) judgeScripts() *judgeplay.Config {
	if t.opts.prompt == "" || t.opts.judge == nil {
		return nil
	}
	cfg, _ := LoadWorkerConfig(t.pid.Cwd)
	return cfg.Judge
}

// judgeTurn plays the Judge's script against the launch's MCP server, then ends
// the turn.
func (t *tui) judgeTurn(text string, cfg judgeplay.Config) error {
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
		if err := playJudge(cfg, server); err != nil {
			fmt.Fprintln(os.Stderr, "fakeclaude judge:", err)
		}
		time.Sleep(DesignTurnTime)
		_ = SendControl(t.ctlPath, Control{Action: ActionFinish})
	}()
	return nil
}

func playJudge(cfg judgeplay.Config, server judgeplay.Server) error {
	play, err := judgeplay.Start(context.Background(), cfg, server)
	if err != nil {
		return err
	}
	err = play.Ready()
	if err == nil {
		err = play.Work()
	}
	return errors.Join(err, play.Close())
}
