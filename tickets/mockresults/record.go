// Package mockresults records and reads the "## Mock results" section of a
// ticket: one line per mock file, state, width and part, written only by gx.
package mockresults

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
)

// Heading is the section the result lines live in. Lines it does not recognise
// are kept as they are.
const Heading = "Mock results"

const (
	// webKind binds a result to the webui/src tree, treeKind to the whole tree
	// (a terminal mock).
	webKind  = "web"
	treeKind = "tree"
)

// Result is one recorded line.
type Result struct {
	File, State, Width, Part string
	Verdict                  string
	Binding                  string // "web:<tree id>" or "tree:<tree id>"
	MockHash                 string
	Note                     string
}

func (r Result) sameUnit(o Result) bool {
	return r.File == o.File && r.State == o.State && r.Width == o.Width && r.Part == o.Part
}

// Line is r as a section line. The note comes last, so it may hold anything.
func (r Result) Line() string {
	return fmt.Sprintf("- %s | %s | %s | %s | %s | %s | %s | %s",
		r.File, r.State, r.Width, r.Part, r.Verdict, r.Binding, r.MockHash, strings.ReplaceAll(strings.TrimSpace(r.Note), "\n", "; "))
}

// ParseLine reads a line written by Line; ok is false for any other line.
func ParseLine(line string) (Result, bool) {
	// A line with an empty note has lost its trailing space to the section trim.
	f := strings.SplitN(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "-"))+" ", " | ", 8)
	if len(f) != 8 {
		return Result{}, false
	}
	return Result{f[0], f[1], f[2], f[3], f[4], f[5], f[6], strings.TrimSpace(f[7])}, true
}

// Fresh reports whether r still has the tree id it was recorded on and the
// content hash of its mock file.
func (r Result) Fresh(ids IDs, mockHash string) bool {
	return r.MockHash == mockHash && r.Binding == binding(strings.HasPrefix(r.Binding, treeKind+":"), ids)
}

// IDs are the tree ids a result binds to.
type IDs struct {
	Web   string // the webui/src subtree
	Whole string // the whole worktree
}

// CurrentIDs reads the tree ids of the worktree at dir, uncommitted and
// untracked files counted. Web is empty when the worktree has no webui/src.
func CurrentIDs(dir string) (IDs, error) {
	root, err := git.Toplevel(dir)
	if err != nil {
		return IDs{}, err
	}
	whole, err := history.TreeID(root)
	if err != nil {
		return IDs{}, err
	}
	ids := IDs{Whole: whole}
	if web, err := git.RevParse(root, whole+":webui/src"); err == nil {
		ids.Web = web
	}
	return ids, nil
}

// MockHash is the content hash of a mock file, or "" when it cannot be read.
func MockHash(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// binding is what a result of this kind rests on in ids.
func binding(terminal bool, ids IDs) string {
	if terminal {
		return treeKind + ":" + ids.Whole
	}
	return webKind + ":" + ids.Web
}

// Resolve is resolve for callers outside the package.
func Resolve(projectDir, mock string) string { return resolve(projectDir, mock) }

// resolve makes a mock reference absolute, relative to projectDir.
func resolve(projectDir, mock string) string {
	if filepath.IsAbs(mock) {
		return filepath.Clean(mock)
	}
	return filepath.Join(projectDir, mock)
}
