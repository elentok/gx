package ticketsflow

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/tickets/ticketspec"
)

// readFollowOnSpec returns the first spec that exists, in the order the
// verify-parts help lists, with the path to write into the part bodies.
func readFollowOnSpec(cwd string, target verifyTarget) ([]byte, string, error) {
	epic := target.epic
	if epic == "" || epic == "." || epic == ".." || strings.ContainsAny(epic, "/:\\") {
		return nil, "", fmt.Errorf("invalid epic name %q", epic)
	}
	repoPath := ticketspec.SpecPath(cmp.Or(target.design, epic))
	tried := []string{repoPath}
	spec, err := os.ReadFile(filepath.Join(cwd, repoPath))
	if !errors.Is(err, os.ErrNotExist) {
		return spec, repoPath, err
	}
	trackerPaths := []string{filepath.Join(target.projectDir, epic, "spec.md")}
	if target.design != "" {
		trackerPaths = []string{filepath.Join(target.projectDir, target.design, "spec.md"), trackerPaths[0]}
	}
	for _, p := range trackerPaths {
		tried = append(tried, p)
		spec, err = os.ReadFile(p)
		if !errors.Is(err, os.ErrNotExist) {
			return spec, p, err
		}
	}
	trees := otherWorktrees(cwd)
	for _, tree := range trees {
		p := filepath.Join(tree, repoPath)
		tried = append(tried, p)
		spec, err = os.ReadFile(p)
		if !errors.Is(err, os.ErrNotExist) {
			return spec, p, err
		}
	}
	searched := "none"
	if len(trees) > 0 {
		searched = strings.Join(trees, ", ")
	}
	return nil, "", fmt.Errorf("read verify spec (tried %s; worktrees searched: %s): %w",
		strings.Join(tried, ", "), searched, os.ErrNotExist)
}

// otherWorktrees lists the repository's worktrees except cwd's own. It is
// empty when git is missing or cwd is not a repository.
func otherWorktrees(cwd string) []string {
	repo, err := git.FindRepo(cwd)
	if err != nil {
		return nil
	}
	listed, err := git.ListWorktrees(*repo)
	if err != nil {
		return nil
	}
	self := repo.Root
	if info, err := git.IdentifyDir(cwd); err == nil && info.WorktreeRoot != "" {
		self = info.WorktreeRoot
	}
	self, _ = filepath.EvalSymlinks(self)
	var trees []string
	for _, wt := range listed {
		if real, err := filepath.EvalSymlinks(wt.Path); err == nil && real == self {
			continue
		}
		trees = append(trees, wt.Path)
	}
	return trees
}

type verifyPartIndexEntry struct {
	Slug                  string   `yaml:"slug"`
	Type                  string   `yaml:"type"`
	ExpectedContextWindow int      `yaml:"expected_context_window"`
	BlockedBy             []string `yaml:"blocked_by,omitempty"`
	BodyFile              string   `yaml:"body_file"`
}

type verifyPartFile struct {
	name string
	data []byte
}

// writeVerifyPartFiles writes one body file per draft plus index.yaml into
// dir and prints one line per part. It writes nothing when a file exists or two
// drafts share a slug, and a write error removes the files it wrote.
func writeVerifyPartFiles(dir string, drafts []verifyPartDraft, w io.Writer) error {
	index := make([]verifyPartIndexEntry, len(drafts))
	files := make([]verifyPartFile, len(drafts), len(drafts)+1)
	seen := map[string]bool{}
	for i, dr := range drafts {
		if seen[dr.Slug] {
			return fmt.Errorf("two parts have the slug %q; nothing written", dr.Slug)
		}
		seen[dr.Slug] = true
		name := dr.Slug + ".md"
		index[i] = verifyPartIndexEntry{dr.Slug, dr.Type, dr.ExpectedContextWindow, dr.BlockedBy, name}
		files[i] = verifyPartFile{name, []byte(dr.Body)}
	}
	data, err := yaml.Marshal(index)
	if err != nil {
		return err
	}
	// Last, so an index exists only when every body it names was written.
	files = append(files, verifyPartFile{"index.yaml", data})
	for _, f := range files {
		if _, err := os.Lstat(filepath.Join(dir, f.name)); err == nil {
			return fmt.Errorf("%s already exists in %s; nothing written", f.name, dir)
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for i, f := range files {
		if err := fsutil.WriteFileAtomic(filepath.Join(dir, f.name), f.data); err != nil {
			for _, written := range files[:i] {
				err = errors.Join(err, os.Remove(filepath.Join(dir, written.name)))
			}
			return err
		}
	}
	for _, e := range index {
		fmt.Fprintf(w, "%s %s %d %s %s\n", e.Slug, e.Type, e.ExpectedContextWindow,
			cmp.Or(strings.Join(e.BlockedBy, ","), "-"), filepath.Join(dir, e.BodyFile))
	}
	return nil
}
