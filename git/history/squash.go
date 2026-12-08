package history

import (
	"fmt"
	"strings"

	"github.com/elentok/gx/git/internal/run"
)

// CommitTreeOnto writes a commit with tip's tree, the given parent and message
// msg, and returns its SHA. No ref and no working tree changes.
func CommitTreeOnto(dir, tip, parent, msg string) (string, error) {
	out, _, err := run.RunWith(dir, run.NonInteractiveEnv(), run.RunOptions{Stdin: strings.NewReader(msg)},
		"commit-tree", tip+"^{tree}", "-p", parent, "-F", "-")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// RevList lists the commits revs select (a "^" rev excludes), newest first with
// no parent before its child.
func RevList(dir string, revs ...string) ([]string, error) {
	out, _, err := run.Exec(dir, append(append([]string{"rev-list", "--topo-order"}, revs...), "--"))
	if err != nil {
		return nil, err
	}
	return strings.Fields(out), nil
}

// RefsContaining lists the refs under prefix that hold any of commits, which
// must not be empty. New is each ref's value.
func RefsContaining(dir, prefix string, commits []string) ([]RefUpdate, error) {
	args := []string{"for-each-ref", "--format=%(refname) %(objectname)"}
	for _, c := range commits {
		args = append(args, "--contains="+c)
	}
	out, _, err := run.Exec(dir, append(args, prefix))
	if err != nil {
		return nil, err
	}
	var refs []RefUpdate
	for line := range strings.SplitSeq(out, "\n") {
		if ref, sha, ok := strings.Cut(strings.TrimSpace(line), " "); ok {
			refs = append(refs, RefUpdate{Ref: ref, New: sha})
		}
	}
	return refs, nil
}

// RefUpdate moves Ref to New. A non-empty Old must be Ref's current value.
type RefUpdate struct{ Ref, New, Old string }

// UpdateRefs applies updates as one transaction: when any of them fails, no ref
// changes.
func UpdateRefs(dir string, updates []RefUpdate) error {
	var stdin strings.Builder
	for _, u := range updates {
		fmt.Fprintf(&stdin, "update %s %s %s\n", u.Ref, u.New, u.Old)
	}
	_, _, err := run.RunWith(dir, run.NonInteractiveEnv(), run.RunOptions{Stdin: strings.NewReader(stdin.String())},
		"update-ref", "--stdin")
	return err
}
