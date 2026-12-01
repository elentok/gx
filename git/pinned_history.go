package git

import (
	"errors"
	"fmt"

	"github.com/elentok/gx/git/internal/run"
)

// ErrOutsideHistory says a commit is not the pinned commit or one before it.
var ErrOutsideHistory = errors.New("commit is not in the pinned history")

// HistoryQuery reads the history that ends at Tip. Tip and Commit must be commit
// hashes and Paths relative pathspecs: the caller checks them, as git would take
// one that starts with "-" for an option.
type HistoryQuery struct {
	Tip string
	// Commit, when set, is shown instead of listing commits.
	Commit string
	Paths  []string
	Patch  bool
	// Limit is how many commits a list holds.
	Limit int
}

// PinnedHistory runs q in dir, for a reader that must not leave Tip's history or
// make the repo's config start a program. It is empty when no commit matches.
func PinnedHistory(dir string, q HistoryQuery) (string, error) {
	args := []string{"log", "--oneline", "--no-show-signature", fmt.Sprintf("-n%d", q.Limit), q.Tip}
	if q.Commit != "" {
		_, err := pinned(dir, "merge-base", "--is-ancestor", q.Commit, q.Tip)
		var runErr *run.RunError
		if errors.As(err, &runErr) && runErr.Code == 1 {
			return "", ErrOutsideHistory
		}
		if err != nil {
			return "", err
		}
		args = []string{"show", "--no-show-signature", "--stat=200", "--no-renames",
			"--no-ext-diff", "--no-textconv", "--diff-merges=first-parent"}
		if q.Patch {
			args = append(args, "--patch")
		}
		args = append(args, q.Commit)
	}
	return pinned(dir, append(append(args, "--"), q.Paths...)...)
}

// pinned runs git so that it writes nothing, follows no replace ref, and starts
// neither an fsmonitor nor a fetch of a missing object.
func pinned(dir string, args ...string) (string, error) {
	env := append(run.NonInteractiveEnv(), "GIT_NO_LAZY_FETCH=1")
	global := []string{"--no-pager", "--no-optional-locks", "--no-replace-objects", "-c", "core.fsmonitor=false"}
	out, _, err := run.Run(dir, env, append(global, args...)...)
	return out, err
}
