package servertest

import (
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/claudelogin"
	"github.com/elentok/gx/testutil/claudefake"
)

// WithClaudeLogin turns the Claude login checks on, as on macOS, over fake's
// claude and security and with short intervals. Every other program is still
// found as Programs finds it.
func WithClaudeLogin(fake *claudefake.Fake) func(*server.Config) {
	return func(c *server.Config) {
		c.Env = append(c.Env, fake.Env()...)
		c.ClaudeLogin = claudelogin.Options{
			GOOS: "darwin", CheckInterval: 100 * time.Millisecond, BlockedCheckInterval: 100 * time.Millisecond,
			ProgramTimeout: 10 * time.Second,
		}
		others := &Programs{}
		c.LookPath = func(file string) (string, error) {
			if file == "claude" || file == "security" {
				return fake.LookPath(file)
			}
			return others.LookPath(file)
		}
	}
}
