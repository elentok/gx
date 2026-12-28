package agent

import (
	"context"
	"encoding/json"
	"time"

	"github.com/elentok/gx/nativerunner/holder"
	wireprogress "github.com/elentok/gx/server/wire/progress"
	"github.com/spf13/cobra"
)

// sessionStartTimeout is how long a harness's hook waits for the server.
const sessionStartTimeout = 5 * time.Second

// newAgentSessionStartCmd is `gx agent session-start`, a harness's SessionStart
// hook. A hook that prints or fails disturbs the conversation it starts, so it
// does neither, whatever goes wrong. --json, which no hook passes, prints the
// server's answer.
func newAgentSessionStartCmd(d Deps, timeout time.Duration) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "session-start",
		Short: "report a harness's SessionStart hook payload (read from stdin) for this gx chat",
		Args:  cobra.ArbitraryArgs,
		Run: func(c *cobra.Command, _ []string) {
			var payload struct {
				SessionID string `json:"session_id"`
				Source    string `json:"source"`
			}
			id := d.Getenv(holder.AgentSessionEnv)
			if id == "" || json.NewDecoder(c.InOrStdin()).Decode(&payload) != nil {
				return
			}
			client, err := d.Dial()()
			if err != nil {
				return
			}
			ctx, cancel := context.WithTimeout(ctxOrBackground(c.Context()), timeout)
			defer cancel()
			res, err := client.Sessions.SessionStart(ctx, wireprogress.SessionStartRequest{
				ID: id, ConversationID: payload.SessionID, Source: payload.Source,
			})
			if err == nil && jsonOut {
				// A refusal comes back as an error here, which a hook must not show.
				_ = printSessionResult(c.OutOrStdout(), jsonOut, res, nil)
			}
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the server's answer as JSON")
	return cmd
}
