// Package mock is `gx mock`: the verbs on stored mock files.
package mock

import (
	"github.com/spf13/cobra"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/mockcapture"
)

// Deps is the runtime context of every command in this package.
type Deps struct {
	cmdbase.Env
	// Run runs playwright-cli; nil means the real one.
	Run mockcapture.Runner
	// StartFixture starts the project fixture; nil means the real one.
	StartFixture mockcapture.FixtureStarter
}

// browser is the caller's playwright-cli session, run in the project launch env.
func (d Deps) browser(dir, session string) (mockcapture.Browser, error) {
	var cfg config.Config
	if d.LoadConfig != nil {
		var err error
		if cfg, err = d.LoadConfig(); err != nil {
			return mockcapture.Browser{}, err
		}
	}
	env := mockcapture.LaunchEnv(d.Env.Env, cfg, dir)
	return mockcapture.Browser{Run: d.Run, Env: env, Dir: dir, Session: session}, nil
}

// New builds `gx mock`.
func New(d Deps) *cobra.Command {
	cmd := &cobra.Command{Use: "mock", Short: "work with stored mock files"}
	cmd.AddCommand(newSave(d), newShot(d), newLook(d), newReviewCheck(d))
	return cmd
}
