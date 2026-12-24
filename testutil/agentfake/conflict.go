package agentfake

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// BehaviourConflict makes a ticket's work clash with its epic: the worker
// commits conflict-<epic>.txt with one text in its own worktree and another in
// the epic's feature worktree, then finishes. The server's cherry-pick onto the
// feature branch then stops on a conflict and starts the merge-conflict agent.
const BehaviourConflict = "conflict"

// ConflictSkill is the skill the merge-conflict agent is prompted with.
const ConflictSkill = "gx-resolving-merge-conflicts"

// ResolveConflictAddress stands in for a ticket address on a conflict prompt,
// which names none.
const ResolveConflictAddress = "resolve-conflict"

var gitIdentity = []string{"-c", "user.name=agentfake", "-c", "user.email=agentfake@example.com"}

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w\n%s", strings.Join(args, " "), err, out)
	}
	return string(out), nil
}

// conflictWork is BehaviourConflict's turn, run in the ticket's worktree.
func conflictWork(cfg WorkerConfig, address string) error {
	_, rest, _ := strings.Cut(address, ":")
	epic, _, _ := strings.Cut(rest, "/")
	name := "conflict-" + epic + ".txt"
	listing, err := git(".", "worktree", "list", "--porcelain")
	if err != nil {
		return err
	}
	feature := ""
	var dir string
	for line := range strings.SplitSeq(listing, "\n") {
		switch {
		case strings.HasPrefix(line, "worktree "):
			dir = strings.TrimPrefix(line, "worktree ")
		case line == "branch refs/heads/"+epic:
			feature = dir
		}
	}
	if feature == "" {
		return fmt.Errorf("agentfake: no worktree on branch %s", epic)
	}
	for _, c := range [][2]string{{feature, "feature"}, {".", "ticket"}} {
		if err := os.WriteFile(filepath.Join(c[0], name), []byte(c[1]+"\n"), 0o644); err != nil {
			return err
		}
		for _, args := range [][]string{{"add", name}, append(append([]string{}, gitIdentity...), "commit", "-m", "conflict "+c[1])} {
			if _, err := git(c[0], args...); err != nil {
				return err
			}
		}
	}
	return finishTicket(cfg, address)
}

// The merge-conflict agent's behaviours, set in WorkerConfig.Behaviour under
// ResolveKey of a branch. BehaviourResolveFail leaves that branch's conflict in
// place and exits non-zero; BehaviourResolveHold resolves it only once the Hold
// file is gone, so a rebase stays running on a screen.
const (
	BehaviourResolveFail = "resolve-fail"
	BehaviourResolveHold = "resolve-hold"
)

// ResolveKey is the Behaviour key for the conflict on branch (the feature
// branch, or a ticket's iteration branch).
func ResolveKey(branch string) string { return ResolveConflictAddress + ":" + branch }

// rebaseStopDir returns the rebase state directory of the current directory's
// worktree, or "" when no rebase is stopped.
func rebaseStopDir() string {
	for _, name := range []string{"rebase-merge", "rebase-apply"} {
		out, err := git(".", "rev-parse", "--git-path", name)
		if err != nil {
			continue
		}
		dir := strings.TrimSpace(out)
		if _, err := os.Stat(dir); err == nil {
			return dir
		}
	}
	return ""
}

// ResolvingConflict reports whether text prompts the merge-conflict skill (with
// the "/" or "$" prefix) while a cherry-pick or rebase is stopped in the
// current directory. Any other state keeps the fake's ordinary handling of the
// prompt.
func ResolvingConflict(text string) bool {
	skill := strings.TrimLeft(strings.TrimSpace(text), "/$")
	if skill != ConflictSkill {
		return false
	}
	if _, err := git(".", "rev-parse", "-q", "--verify", "CHERRY_PICK_HEAD"); err == nil {
		return true
	}
	return rebaseStopDir() != ""
}

// stoppedBranch is the branch the current directory's stop is on: HEAD is
// detached during a rebase, so that case reads the rebase's head-name.
func stoppedBranch() string {
	if out, err := git(".", "symbolic-ref", "-q", "--short", "HEAD"); err == nil {
		return strings.TrimSpace(out)
	}
	if dir := rebaseStopDir(); dir != "" {
		if raw, err := os.ReadFile(filepath.Join(dir, "head-name")); err == nil {
			return strings.TrimPrefix(strings.TrimSpace(string(raw)), "refs/heads/")
		}
	}
	return ""
}

// ResolveConflict is the merge-conflict agent's turn: it fails or waits when cfg
// says so for the stopped branch, then resolves a stopped rebase or cherry-pick.
func ResolveConflict(cfg WorkerConfig) error {
	branch := stoppedBranch()
	switch cfg.Behaviour[ResolveKey(branch)] {
	case BehaviourResolveFail:
		return fmt.Errorf("agentfake: told to leave the conflict on %s unresolved", branch)
	case BehaviourResolveHold:
		WaitHold(cfg)
	}
	if rebaseStopDir() != "" {
		return resolveRebase()
	}
	return ResolveCherryPick()
}

// resolveRebase resolves each conflicted file and continues the rebase until it
// is done.
func resolveRebase() error {
	for range 10 {
		if rebaseStopDir() == "" {
			return nil
		}
		files, err := git(".", "diff", "--name-only", "--diff-filter=U")
		if err != nil {
			return err
		}
		for f := range strings.FieldsSeq(files) {
			if err := os.WriteFile(f, []byte("resolved\n"), 0o644); err != nil {
				return err
			}
			if _, err := git(".", "add", f); err != nil {
				return err
			}
		}
		args := append(append([]string{"-c", "core.editor=true"}, gitIdentity...), "rebase", "--continue")
		if _, err := git(".", args...); err != nil && rebaseStopDir() == "" {
			return err
		}
	}
	return fmt.Errorf("agentfake: rebase still stopped after 10 steps")
}

// ResolveCherryPick resolves each conflicted file and continues the cherry-pick
// until it is done.
func ResolveCherryPick() error {
	for range 10 {
		if _, err := git(".", "rev-parse", "-q", "--verify", "CHERRY_PICK_HEAD"); err != nil {
			return nil
		}
		files, err := git(".", "diff", "--name-only", "--diff-filter=U")
		if err != nil {
			return err
		}
		for f := range strings.FieldsSeq(files) {
			if err := os.WriteFile(f, []byte("resolved\n"), 0o644); err != nil {
				return err
			}
			if _, err := git(".", "add", f); err != nil {
				return err
			}
		}
		args := append(append([]string{"-c", "core.editor=true"}, gitIdentity...), "cherry-pick", "--continue")
		if _, err := git(".", args...); err != nil {
			return err
		}
	}
	return fmt.Errorf("agentfake: cherry-pick still stopped after 10 steps")
}

// IsHeadlessClaude reports whether args launch the stream-json agent: a
// session flag with --input-format. The commands probe has no session flag.
func IsHeadlessClaude(args []string) bool {
	return slices.Contains(args, "--input-format") &&
		(slices.Contains(args, "--session-id") || slices.Contains(args, "--resume"))
}
