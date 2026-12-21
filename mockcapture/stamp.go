package mockcapture

import (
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

// readStamp returns the stamp's fields, or "" for a mock saved without one.
func readStamp(src []byte) string {
	if m := stampComment.FindSubmatch(src); m != nil {
		return string(m[1])
	}
	return ""
}
