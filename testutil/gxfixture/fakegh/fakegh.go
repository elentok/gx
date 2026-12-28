// Package fakegh sets up a fixture's fake gh and its bare origin.
package fakegh

import (
	"os"
	"path/filepath"

	"github.com/elentok/gx/git/pr"
	"github.com/elentok/gx/server/prflow"
	"github.com/elentok/gx/testutil/ghfake"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

// GH is the fake gh and bare origin of the fixture at Root.
type GH struct {
	Root string
	// Git runs git in dir with the fixture's environment.
	Git func(dir string, args ...string) error
}

func (f GH) dir() string { return filepath.Join(f.Root, "gh") }

// State is the fake gh's state file, which a flow edits to change CI.
func (f GH) State() string { return filepath.Join(f.dir(), "state.json") }

// Origin is the bare repo the project repo's `origin` names; the path ends in
// the owner/repo the fake gh answers for.
func (f GH) Origin() string {
	return filepath.Join(f.Root, "origin", filepath.FromSlash(ghfake.Repo)+".git")
}

// Setup writes the fake gh's starting state and returns the env that points the
// server at its directory. The gh binary itself is the one installBinaries put
// in the bin dir.
func (f GH) Setup(sc *spec.FakeGH) ([]string, error) {
	if err := os.MkdirAll(f.dir(), 0o755); err != nil {
		return nil, err
	}
	env := []string{ghfake.DirEnv + "=" + f.dir()}
	if err := f.writeState(sc); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(f.Origin(), 0o755); err != nil {
		return nil, err
	}
	return env, f.Git(f.Origin(), "init", "--bare", "-q", "-b", "main")
}

// AddOrigin makes the bare origin the project repo's remote, with trunk pushed.
func (f GH) AddOrigin(repo string, sc *spec.FakeGH) error {
	for _, args := range [][]string{{"remote", "add", "origin", f.Origin()}, {"push", "-q", "origin", "main"}} {
		if err := f.Git(repo, args...); err != nil {
			return err
		}
	}
	if sc.OriginSetup != nil {
		if err := sc.OriginSetup(f.Git, repo); err != nil {
			return err
		}
		if err := f.writeState(sc); err != nil {
			return err
		}
	}
	if sc.MergedFile != "" {
		if err := f.mergeOnOrigin(repo, sc.MergedFile); err != nil {
			return err
		}
	}
	return ghfake.InstallPushLog(f.Origin(), sc.RefusePushes)
}

func (f GH) writeState(sc *spec.FakeGH) error {
	return ghfake.Locked(f.dir(), func(s *ghfake.State) error { *s = sc.State; return nil })
}

// mergeOnOrigin puts a commit adding file on origin's main, which local Trunk
// does not have, and leaves an uncommitted file of that name in Trunk.
func (f GH) mergeOnOrigin(repo, file string) error {
	if err := os.WriteFile(filepath.Join(repo, file), []byte("merged"), 0o644); err != nil {
		return err
	}
	for _, args := range [][]string{{"add", file}, {"commit", "-m", "merge PR"}, {"push", "-q", "origin", "main"}, {"reset", "-q", "--hard", "HEAD~1"}} {
		if err := f.Git(repo, args...); err != nil {
			return err
		}
	}
	return os.WriteFile(filepath.Join(repo, file), []byte("local"), 0o644)
}

// SeedPRFlow writes what the scenario's epic holds beyond tickets and frontmatter:
// ticket Resolutions, the activity log, and the forked ci-fix ticket.
func (f GH) SeedPRFlow(store string, sc spec.Scenario) error {
	e := sc.Epics[0]
	epicDir := filepath.Join(store, e.Project, e.Name)
	for _, tk := range e.Tickets {
		res, ok := sc.FakeGH.Resolutions[tk.ID]
		if !ok {
			continue
		}
		path := filepath.Join(epicDir, "issues", tk.ID+"-"+tk.Slug+".md")
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.WriteFile(path, append(body, []byte("\n## Resolution\n\n"+res+"\n")...), 0o644); err != nil {
			return err
		}
	}
	for _, en := range sc.FakeGH.Activity {
		if err := prflow.Append(epicDir, en); err != nil {
			return err
		}
	}
	if sc.FakeGH.FixCheck != "" {
		return forkFix(store, sc)
	}
	return nil
}

// forkFix forks the epic's ci-fix ticket for the scenario's failed check, as the
// watcher would, which also logs the "CI failed" entry.
func forkFix(store string, sc spec.Scenario) error {
	e := sc.Epics[0]
	_, _, err := prflow.ForkCIFix(filepath.Join(store, e.Project, e.Name), prflow.CIFixJob{
		Project: e.Project, Epic: e.Name, Number: spec.PRFlowNumber, URL: spec.PRFlowURL,
		HeadSHA: sc.FakeGH.State.PRs[0].HeadSHA, Check: pr.Check{Name: sc.FakeGH.FixCheck}, PerCheck: 3, PerPR: 10,
	})
	return err
}
