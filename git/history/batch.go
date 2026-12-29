package history

import (
	"bytes"
	"errors"
	"strings"

	"github.com/elentok/gx/git/internal/run"
)

// The batch calls below let a caller judge every branch of a repo with a fixed
// number of git processes. They take and return full commit ids, so a ref that
// moves while the caller works changes nothing.

// comparableDiff keeps `log -p` and `diff` on one patch text, whatever the
// repo's diff settings are, so their patch ids can be compared.
var comparableDiff = []string{
	"--full-index", "--no-renames", "--no-textconv", "--no-ext-diff", "--no-color",
	"--submodule=short", "--ignore-submodules=none",
}

// BranchTips maps every local branch to the commit id at its tip.
func BranchTips(dir string) (map[string]string, error) {
	out, _, err := run.Exec(dir, []string{"for-each-ref", "--format=%(objectname) %(refname)", "refs/heads"})
	if err != nil {
		return nil, err
	}
	tips := map[string]string{}
	for line := range strings.SplitSeq(out, "\n") {
		if id, ref, ok := strings.Cut(line, " "); ok {
			tips[strings.TrimPrefix(ref, "refs/heads/")] = id
		}
	}
	return tips, nil
}

// GraphCommit is one commit of CommitGraph.
type GraphCommit struct {
	ID      string
	Parents []string
}

// CommitGraph lists the commits reachable from tips and not from exclude
// ("" excludes nothing).
func CommitGraph(dir string, tips []string, exclude string) ([]GraphCommit, error) {
	revs := strings.Join(tips, "\n") + "\n"
	if exclude != "" {
		revs += "^" + exclude + "\n"
	}
	out, err := pipe(dir, []byte(revs), "rev-list", "--parents", "--stdin")
	if err != nil {
		return nil, err
	}
	commits := []GraphCommit{}
	for line := range strings.SplitSeq(string(out), "\n") {
		if ids := strings.Fields(line); len(ids) > 0 {
			commits = append(commits, GraphCommit{ID: ids[0], Parents: ids[1:]})
		}
	}
	return commits, nil
}

// OctopusMergeBase returns a common ancestor of all commits, or "" when they
// have none.
func OctopusMergeBase(dir string, commits []string) (string, error) {
	out, _, err := run.Exec(dir, append([]string{"merge-base", "--octopus"}, commits...))
	var runErr *run.RunError
	if errors.As(err, &runErr) && runErr.Code == 1 {
		return "", nil
	}
	return out, err
}

// CommitPatchIDs maps each of commits to its verbatim patch id, which is "" for
// a commit that changes no file. commits must hold no merge commit.
func CommitPatchIDs(dir string, commits []string) (map[string]string, error) {
	args := append([]string{"log", "-p", "--root", "--no-show-signature", "--format=%H", "--no-walk=unsorted", "--stdin"}, comparableDiff...)
	patches, err := pipe(dir, []byte(strings.Join(commits, "\n")+"\n"), args...)
	if err != nil {
		return nil, err
	}
	found, err := patchIDs(dir, patches, "--verbatim")
	if err != nil {
		return nil, err
	}
	ids := make(map[string]string, len(commits))
	for _, c := range commits {
		ids[c] = ""
	}
	for _, p := range found {
		ids[p.commit] = p.id
	}
	return ids, nil
}

// DiffPatchID returns the verbatim patch id of the whole base..tip diff, the
// shape a squash merge of it has, or "" when the two trees are equal.
func DiffPatchID(dir, base, tip string) (string, error) {
	args := append(append([]string{"diff"}, comparableDiff...), base, tip)
	diff, err := pipe(dir, nil, args...)
	if err != nil {
		return "", err
	}
	found, err := patchIDs(dir, diff, "--verbatim")
	if err != nil || len(found) != 1 {
		return "", err
	}
	return found[0].id, nil
}

// MergesWithOwnChange returns those of merges that may hold a change none of
// their parents has: a hand resolution or an extra edit. merges must hold
// two-parent merges only, because git skips the re-merge diff of larger ones.
func MergesWithOwnChange(dir string, merges []string) (map[string]bool, error) {
	own := make(map[string]bool, len(merges))
	for _, m := range merges {
		own[m] = true
	}
	// A custom merge driver runs during the re-merge and can produce the hand
	// resolution itself, which hides it.
	_, _, err := run.Exec(dir, []string{"config", "--get-regexp", `^merge\..*\.driver$`})
	if err == nil {
		return own, nil
	}
	var runErr *run.RunError
	if !errors.As(err, &runErr) || runErr.Code != 1 {
		return nil, err
	}

	out, err := pipe(dir, []byte(strings.Join(merges, "\n")+"\n"), "log", "--no-walk=unsorted", "--stdin",
		"--diff-merges=remerge", "--name-only", "--no-renames", "--ignore-submodules=none",
		"--no-show-signature", "--no-color", "--format=%x01%H")
	if err != nil {
		return nil, err
	}
	// Only a record that lists no file clears a merge: git can fail to re-merge,
	// print no record and still exit 0.
	for record := range strings.SplitSeq(string(out), "\x01") {
		if fields := strings.Fields(record); len(fields) == 1 {
			delete(own, fields[0])
		}
	}
	return own, nil
}

// pipe runs git with stdin and returns its stdout byte-exact: a verbatim patch
// id changes when trailing blank lines of a patch are trimmed.
func pipe(dir string, stdin []byte, args ...string) ([]byte, error) {
	var out bytes.Buffer
	o := run.RunOptions{Stdout: &out}
	if stdin != nil {
		o.Stdin = bytes.NewReader(stdin)
	}
	_, _, err := run.RunWith(dir, run.NonInteractiveEnv(), o, args...)
	return out.Bytes(), err
}
