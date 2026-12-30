package projects

import (
	"os"
	"path/filepath"
	"slices"

	"github.com/elentok/gx/check/checklock"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/gocachegate"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/projectlock"
	"github.com/elentok/gx/tickets"
)

// CodexRoots are the dirs every Codex launch from fromProject may write besides
// its own: the project lock dir, which this creates, and the follow-ups epic of
// every project, so an agent can file one anywhere. An epic that does not exist
// yet is listed too, so the first follow-up can create it. Agents also get the
// Go caches, the check and brief data directories and the docs folder, which
// this creates too. A dir that does not resolve is left out; the verb then
// fails with its own error.
func (p *Registry) CodexRoots(fromProject string, envOverrides ...string) []string {
	var roots []string
	if stateDir, err := p.LockStateDir(); err == nil {
		locks := projectlock.Dir(stateDir)
		if err := os.MkdirAll(locks, 0o700); err == nil {
			roots = append(roots, locks)
		}
	}
	env := slices.Concat(p.cfg().Env, envOverrides)
	dirs := config.DirsFrom(env)
	if stateDir, err := dirs.StateDir(); err == nil {
		if err := gocachegate.EnsureLock(stateDir); err != nil && p.log != nil {
			p.log.Warn("prepare Go build cache lock for Codex", "err", err)
		}
		if err := checklock.EnsureFullLockFiles(stateDir); err != nil {
			if p.log != nil {
				p.log.Warn("prepare check lock files for Codex", "err", err)
			}
		} else {
			roots = append(roots, checklock.WaitingDir(stateDir))
		}
	}
	roots = append(roots, goCacheRoots(dirs)...)
	if dataDir, err := dirs.DataDir(); err == nil {
		roots = append(roots, harness.VerificationWritableRoots(dataDir)...)
		// Not the docs repo's .git: only the server commits.
		docs := config.DocsDir(dataDir)
		if err := os.MkdirAll(docs, 0o700); err == nil {
			roots = append(roots, docs)
		}
	}
	if dirs, err := p.cache().Dirs(); err == nil {
		for _, dir := range dirs {
			roots = append(roots, filepath.Join(dir, tickets.FollowUpsEpic))
		}
	}
	// The recovery setting can send follow-ups to another epic.
	project, epic := p.settings.Load().FollowUpsTarget(fromProject)
	if dir, err := p.Dir(project); err == nil {
		roots = append(roots, filepath.Join(dir, epic))
	}
	return roots
}
