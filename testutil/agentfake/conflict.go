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

// ResolvingConflict reports whether text prompts the merge-conflict skill (with
// the "/" or "$" prefix) while a cherry-pick is stopped in the current
// directory. Any other state keeps the fake's ordinary handling of the prompt.
func ResolvingConflict(text string) bool {
	skill := strings.TrimLeft(strings.TrimSpace(text), "/$")
	if skill != ConflictSkill {
		return false
	}
	_, err := git(".", "rev-parse", "-q", "--verify", "CHERRY_PICK_HEAD")
	return err == nil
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
