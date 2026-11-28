package servertest

import (
	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/server"
)

// WithRunner makes r the configured runner and the runner for every pair.
func WithRunner(r agentrunner.Runner) func(*server.Config) {
	return WithRunnerFor(r, func(string, string) agentrunner.Runner { return r })
}

// WithRunnerFor makes configured the configured runner and fn the runner for
// each pair. A config left with no runner runs on the harness's PTY default.
func WithRunnerFor(configured agentrunner.Runner, fn func(name, dir string) agentrunner.Runner) func(*server.Config) {
	return func(c *server.Config) { c.Runner, c.RunnerFor = configured, fn }
}
