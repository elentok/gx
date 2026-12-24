package mockcapture

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/testutil/mockcheck"
	"github.com/elentok/gx/tickets/mockresults"
)

// stampComment records which tree a mock was saved from, so a later reader can
// tell a mock that predates a change from one that is wrong.
var stampComment = regexp.MustCompile(`<!-- gx-mock-stamp: ([^>]*?) -->`)

// saveStamp returns the stamp line for a mock saved from the worktree at dir,
// or "" when dir has no webui/src to stamp (any other app). It refuses a stale
// web build: a mock saved from one shows styles that the source no longer has.
// It does not see a server that serves an older build than webui/dist.
func saveStamp(dir string, now time.Time) (string, error) {
	root, err := git.Toplevel(dir)
	if err != nil {
		return "", nil
	}
	ids, err := mockresults.CurrentIDs(root)
	if err != nil || ids.Web == "" {
		return "", nil
	}
	if reason := mockcheck.StaleBuildReason(filepath.Join(root, "webui")); reason != "" {
		return "", fmt.Errorf("refusing to save a mock from a stale web build: %s; run `gx brief web-build` and restart the app that serves it", reason)
	}
	commit, _ := git.RevParse(root, "HEAD")
	return fmt.Sprintf("<!-- gx-mock-stamp: commit=%s web-src=%s saved=%s -->\n",
		strings.TrimSpace(commit), ids.Web, now.UTC().Format(time.RFC3339)), nil
}

// checkBehindTrunk refuses the worktree at dir while trunk has web changes that
// its branch lacks: a mock saved there shows styles that trunk already replaced.
// It compares with both the local and the origin trunk, because either can be the
// newer one.
func checkBehindTrunk(dir string) error {
	trunk, refs, err := TrunkRefs(dir)
	if err != nil {
		return fmt.Errorf("cannot check for a stale branch: %w", err)
	}
	behind, err := git.HeadLacksChanges(dir, "webui/src", refs...)
	if err != nil {
		return fmt.Errorf("cannot check for a stale branch: %w", err)
	}
	if behind {
		return fmt.Errorf("refusing to save a mock from a stale branch: %s has webui/src commits that this branch lacks; update the branch, build (`gx brief web-build`) and save again", trunk)
	}
	return nil
}

// TrunkRefs names the trunk of the repo at dir and the refs that hold it: the
// origin one and the local one, when they exist.
func TrunkRefs(dir string) (trunk string, refs []string, err error) {
	repo, err := git.FindRepo(dir)
	if err != nil {
		return "", nil, err
	}
	trunk = git.RemoteDefaultBranch(repo.Root)
	ref := git.TrunkBaseRef(repo.Root, trunk)
	if ref == "" {
		return trunk, nil, fmt.Errorf("no %q branch", trunk)
	}
	refs = []string{ref}
	if _, err := git.RevParse(repo.Root, "refs/heads/"+trunk); err == nil && ref != trunk {
		refs = append(refs, trunk)
	} else if err != nil && !errors.Is(err, git.ErrRefNotFound) {
		return trunk, nil, err
	}
	return trunk, refs, nil
}

// readStamp returns the stamp's fields, or "" for a mock saved without one.
func readStamp(src []byte) string {
	if m := stampComment.FindSubmatch(src); m != nil {
		return string(m[1])
	}
	return ""
}
