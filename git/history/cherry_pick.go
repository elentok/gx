package history

import (
	"bytes"
	"fmt"
	"slices"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/internal/run"
	"os"
	"path/filepath"
	"strings"
)

// TrailerLines sums the lines added and removed by the commits reachable from
// ref whose key trailer value satisfies match. Other commits in ref's history
// count for nothing.
func TrailerLines(dir, ref, key string, match func(value string) bool) (added, removed int, err error) {
	commits, err := TrailerCommitsIn(dir, ref, key)
	if err != nil {
		return 0, 0, err
	}
	for _, c := range commits {
		if !slices.ContainsFunc(c.Values, match) {
			continue
		}
		out, _, err := run.Exec(dir, []string{"show", "--numstat", "--format=", c.SHA})
		if err != nil {
			return 0, 0, err
		}
		a, r := git.SumNumstat(out)
		added += a
		removed += r
	}
	return added, removed, nil
}

// CherryPickRange cherry-picks the commit range fromExclusive..toInclusive
// (in order) onto dir's current branch via `git cherry-pick`. On a conflict,
// the returned error is a *run.RunError and dir is left mid-cherry-pick with
// conflict markers in place, same as running the command by hand.
func CherryPickRange(dir, fromExclusive, toInclusive string) error {
	_, _, err := run.Exec(dir, []string{"cherry-pick", fromExclusive + ".." + toInclusive})
	return err
}

// AbortCherryPick abandons the cherry-pick currently in progress in dir and
// restores the worktree to its pre-cherry-pick state. The source iteration
// branch remains untouched, so its commits can be landed again safely.
func AbortCherryPick(dir string) error {
	_, _, err := run.Exec(dir, []string{"cherry-pick", "--abort"})
	return err
}

// AbortRebase abandons the rebase currently in progress in dir and puts the
// branch back at its pre-rebase tip.
func AbortRebase(dir string) error {
	_, _, err := run.Exec(dir, []string{"rebase", "--abort"})
	return err
}

// PatchesApplied reports whether every commit in base..branch already has a
// patch-equivalent commit reachable from upstream (git cherry, which
// compares patch-id rather than commit hash). Unlike IsAncestor, this stays
// correct even after upstream was rebased/amended past the point where these
// commits originally landed, since rebasing rewrites hashes but not patch
// content. git cherry omits commits upstream already reaches, so a range
// that is itself on upstream (e.g. a landed commit's own X^..X) prints
// nothing yet is applied: it reports true. An empty range (branch has no
// commits ahead of base) reports false — there's nothing to compare, so
// callers must treat that as "unverified", not "confirmed landed".
func PatchesApplied(dir, upstream, base, branch string) (bool, error) {
	total, missing, err := cherry(dir, upstream, branch, base)
	if err != nil {
		return false, err
	}
	if len(missing) > 0 {
		return false, nil
	}
	if total > 0 {
		return true, nil
	}
	ahead, err := git.CommitsAhead(dir, base, branch)
	return ahead > 0, err
}

// SquashApplied reports whether the combined base..branch diff has the same
// patch id as a single commit in base..upstream — a squash merge of one or
// several commits, which `git cherry` cannot see because it compares commit by
// commit. An empty range reports false (nothing to compare).
func SquashApplied(dir, upstream, base, branch string) (bool, error) {
	ahead, err := git.CommitsAhead(dir, base, branch)
	if err != nil || ahead == 0 {
		return false, err
	}
	diff, _, err := run.RunRaw(dir, run.NonInteractiveEnv(), "diff", base, branch)
	if err != nil {
		return false, err
	}
	want, err := patchIDs(dir, diff)
	if err != nil || len(want) != 1 {
		return false, err
	}
	match, err := commitWithPatch(dir, base+".."+upstream, want[0].id)
	return match != "", err
}

// PatchMatch returns the newest commit in base..upstream with the same patch id
// as commit, or "" when none has it (also when commit changes nothing).
func PatchMatch(dir, upstream, base, commit string) (string, error) {
	patch, _, err := run.RunRaw(dir, run.NonInteractiveEnv(), "log", "-1", "-p", "--format=%H", commit, "--")
	if err != nil {
		return "", err
	}
	want, err := patchIDs(dir, patch)
	if err != nil || len(want) != 1 {
		return "", err
	}
	return commitWithPatch(dir, base+".."+upstream, want[0].id)
}

// commitWithPatch returns the newest commit of revRange with patch id id, or "".
func commitWithPatch(dir, revRange, id string) (string, error) {
	log, _, err := run.RunRaw(dir, run.NonInteractiveEnv(), "log", "-p", "--format=%H", revRange)
	if err != nil {
		return "", err
	}
	got, err := patchIDs(dir, log)
	if err != nil {
		return "", err
	}
	for _, p := range got {
		if p.id == id {
			return p.commit, nil
		}
	}
	return "", nil
}

// patchID is one line of `git patch-id` output. commit is all zeros for a patch
// that names no commit.
type patchID struct{ id, commit string }

// patchIDs pipes patch text through `git patch-id --stable` and returns the
// patch id of each patch in it.
func patchIDs(dir string, patch []byte) ([]patchID, error) {
	out, _, err := run.RunWith(dir, run.NonInteractiveEnv(), run.RunOptions{Stdin: bytes.NewReader(patch)}, "patch-id", "--stable")
	if err != nil {
		return nil, err
	}
	var ids []patchID
	for line := range strings.SplitSeq(out, "\n") {
		if id, commit, ok := strings.Cut(strings.TrimSpace(line), " "); ok {
			ids = append(ids, patchID{id: id, commit: commit})
		}
	}
	return ids, nil
}

// Trailer is one "key: value" commit-message trailer line, see
// AppendTrailers.
type Trailer struct {
	Key, Value string
}

// AppendTrailer amends HEAD's commit message to add a "key: value" trailer
// line, leaving the tree/index untouched (RewordHead). Unlike a diff or
// hash, a trailer survives a later rebase even when the commit is manually
// re-resolved during a conflict (which changes its patch-id) — it's the
// last-resort marker classifyDoneTicket falls back to once both hash- and
// patch-id-based presence checks can no longer prove a ticket's landed
// commit is still on the feature branch.
func AppendTrailer(dir, key, value string) error {
	return AppendTrailers(dir, Trailer{Key: key, Value: value})
}

// AppendTrailers amends HEAD's commit message to add one or more "key:
// value" trailer lines in a single rewrite, rather than one amend per
// trailer — see AppendTrailer for why a trailer survives what a diff/hash
// can't.
func AppendTrailers(dir string, trailers ...Trailer) error {
	msg, _, err := run.Exec(dir, []string{"log", "-1", "--format=%B", "HEAD"})
	if err != nil {
		return err
	}
	_, err = RewordHead(dir, withTrailers(msg, trailers))
	return err
}

func withTrailers(msg string, trailers []Trailer) string {
	var b strings.Builder
	b.WriteString(strings.TrimRight(msg, "\n"))
	b.WriteString("\n\n")
	for _, t := range trailers {
		b.WriteString(t.Key)
		b.WriteString(": ")
		b.WriteString(t.Value)
		b.WriteString("\n")
	}
	return b.String()
}

// StampTrailerRange adds the trailers to the message of every commit in
// start..HEAD, oldest first, and leaves the current branch at the rewritten
// tip. Each commit keeps its tree, author and committer (name, email, date);
// only the message and the parent chain change. The rewrite builds commit
// objects with plumbing and moves the branch once, compare-and-swap against
// the old tip, so a failure leaves the branch where it was. The index and
// worktree need no update: the new tip has the old tip's tree. A commit that
// already carries every one of the trailers is not restamped, so a repeat is
// safe; an empty range or nothing to stamp changes nothing. start must be an
// ancestor of HEAD on a linear history.
func StampTrailerRange(dir, start string, trailers ...Trailer) error {
	out, _, err := run.Exec(dir, []string{"rev-list", "--reverse", start + "..HEAD"})
	if err != nil {
		return err
	}
	shas := strings.Fields(out)
	if len(shas) == 0 {
		return nil
	}
	parent, _, err := run.Exec(dir, []string{"rev-parse", start})
	if err != nil {
		return err
	}
	parent = strings.TrimSpace(parent)
	changed := false
	for _, sha := range shas {
		msg, _, err := run.Exec(dir, []string{"log", "-1", "--format=%B", sha})
		if err != nil {
			return err
		}
		if !hasTrailers(msg, trailers) {
			msg = withTrailers(msg, trailers)
			changed = true
		}
		if !changed {
			parent = sha
			continue
		}
		parent, err = recommit(dir, sha, parent, msg)
		if err != nil {
			return err
		}
	}
	if !changed {
		return nil
	}
	_, _, err = run.Exec(dir, []string{"update-ref", "-m", "stamp trailers", "HEAD", parent, shas[len(shas)-1]})
	return err
}

func hasTrailers(msg string, trailers []Trailer) bool {
	lines := strings.Split(msg, "\n")
	for _, t := range trailers {
		if !slices.Contains(lines, t.Key+": "+t.Value) {
			return false
		}
	}
	return true
}

// recommit writes a copy of sha on top of parent with message msg.
func recommit(dir, sha, parent, msg string) (string, error) {
	meta, _, err := run.Exec(dir, []string{"log", "-1", "--date=raw", "--format=%T%x00%an%x00%ae%x00%ad%x00%cn%x00%ce%x00%cd", sha})
	if err != nil {
		return "", err
	}
	f := strings.Split(strings.TrimRight(meta, "\n"), "\x00")
	if len(f) != 7 {
		return "", fmt.Errorf("unexpected metadata for commit %s", sha)
	}
	env := append(run.NonInteractiveEnv(),
		"GIT_AUTHOR_NAME="+f[1], "GIT_AUTHOR_EMAIL="+f[2], "GIT_AUTHOR_DATE="+f[3],
		"GIT_COMMITTER_NAME="+f[4], "GIT_COMMITTER_EMAIL="+f[5], "GIT_COMMITTER_DATE="+f[6],
	)
	stdout, _, err := run.RunWith(dir, env, run.RunOptions{Stdin: strings.NewReader(msg)},
		"commit-tree", f[0], "-p", parent, "-F", "-")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(stdout), nil
}

// TrailerCommitExists reports whether any commit reachable from ref carries
// a "key: value" trailer line in its message (git log --grep), see
// AppendTrailer.
func TrailerCommitExists(dir, ref, key, value string) (bool, error) {
	out, _, err := run.Exec(dir, []string{"log", "--format=%H", "--grep=^" + key + ": " + value + "$", ref})
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) != "", nil
}

// TrailerPrefixCommit returns the newest commit reachable from ref whose
// message has a "key: <prefix>..." line for any of prefixes, or "" when none
// does. It stops at the first match, so a used prefix is cheap to find.
func TrailerPrefixCommit(dir, ref, key string, prefixes ...string) (string, error) {
	args := []string{"log", "-1", "--format=%H", "--fixed-strings"}
	for _, p := range prefixes {
		args = append(args, "--grep="+key+": "+p)
	}
	out, _, err := run.Exec(dir, append(args, ref))
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// TrailerMap parses every commit reachable from ref for a key trailer (git
// log --format='%H %(trailers:key=...,valueonly)') into a value→SHA map — a
// single shell-out replacing what would otherwise be one TrailerCommitExists
// call per value being looked up. A commit with no such trailer contributes
// nothing (the placeholder expands to an empty string, trimmed away here).
func TrailerMap(dir, ref, key string) (map[string]string, error) {
	commits, err := TrailerCommitsIn(dir, ref, key)
	if err != nil {
		return nil, err
	}
	result := make(map[string]string, len(commits))
	for _, c := range commits {
		for _, v := range c.Values {
			result[v] = c.SHA
		}
	}
	return result, nil
}

// CherryPickInProgress reports whether dir has a cherry-pick sequence
// currently stopped on a conflict or empty commit. This checks both
// CHERRY_PICK_HEAD and the on-disk sequencer directory: an abort that didn't
// run to completion (or was interrupted) can clear CHERRY_PICK_HEAD while
// leaving sequencer/todo behind, and git itself still refuses to start a new
// cherry-pick in that state ("cherry-pick is already in progress") even
// though a CHERRY_PICK_HEAD-only check reports nothing in progress.
func CherryPickInProgress(dir string) (bool, error) {
	_, _, err := run.Exec(dir, []string{"rev-parse", "-q", "--verify", "CHERRY_PICK_HEAD"})
	if err == nil {
		return true, nil
	}
	if _, ok := err.(*run.RunError); !ok {
		return false, err
	}

	gitDir, _, err := run.Exec(dir, []string{"rev-parse", "--git-dir"})
	if err != nil {
		return false, err
	}
	if !filepath.IsAbs(gitDir) {
		gitDir = filepath.Join(dir, gitDir)
	}
	if _, err := os.Stat(filepath.Join(gitDir, "sequencer", "todo")); err == nil {
		return true, nil
	} else if !os.IsNotExist(err) {
		return false, err
	}
	return false, nil
}

// RebaseInProgress reports whether dir's worktree is stopped mid-rebase, by
// either rebase backend.
func RebaseInProgress(dir string) (bool, error) {
	gitDir, _, err := run.Exec(dir, []string{"rev-parse", "--git-dir"})
	if err != nil {
		return false, err
	}
	if !filepath.IsAbs(gitDir) {
		gitDir = filepath.Join(dir, gitDir)
	}
	for _, state := range []string{"rebase-merge", "rebase-apply"} {
		if _, err := os.Stat(filepath.Join(gitDir, state)); err == nil {
			return true, nil
		} else if !os.IsNotExist(err) {
			return false, err
		}
	}
	return false, nil
}

// UnappliedPatches returns the commits of head whose patch is not in upstream
// (git cherry), oldest first. It compares patches, so a rebased upstream still
// counts its commits as applied.
func UnappliedPatches(dir, upstream, head string) ([]string, error) {
	_, missing, err := cherry(dir, upstream, head)
	return missing, err
}

// cherry runs git cherry with args (upstream, head and an optional limit) and
// returns how many commits it listed and the shas whose patch is not upstream.
func cherry(dir string, args ...string) (total int, missing []string, err error) {
	out, _, err := run.Exec(dir, append([]string{"cherry"}, args...))
	if err != nil {
		return 0, nil, err
	}
	for line := range strings.SplitSeq(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		total++
		if sha, ok := strings.CutPrefix(line, "+ "); ok {
			missing = append(missing, sha)
		}
	}
	return total, missing, nil
}
