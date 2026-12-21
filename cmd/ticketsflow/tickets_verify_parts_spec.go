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

// writeVerifyPartFiles writes one body file per draft plus index.yaml into
// dir and prints one line per part. It writes nothing when a file exists.
func writeVerifyPartFiles(dir string, drafts []verifyPartDraft, w io.Writer) error {
	index := make([]verifyPartIndexEntry, len(drafts))
	files := map[string]string{"index.yaml": ""}
	for i, dr := range drafts {
		name := dr.Slug + ".md"
		index[i] = verifyPartIndexEntry{dr.Slug, dr.Type, dr.ExpectedContextWindow, dr.BlockedBy, name}
		files[name] = dr.Body
	}
	for name := range files {
		if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
			return fmt.Errorf("%s already exists in %s; nothing written", name, dir)
		}
	}
	data, err := yaml.Marshal(index)
	if err != nil {
		return err
	}
	files["index.yaml"] = string(data)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			return err
		}
	}
	for _, e := range index {
		fmt.Fprintf(w, "%s %s %d %s %s\n", e.Slug, e.Type, e.ExpectedContextWindow,
			cmp.Or(strings.Join(e.BlockedBy, ","), "-"), filepath.Join(dir, e.BodyFile))
	}
	return nil
}
