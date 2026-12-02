package transcript

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
)

// Index is FindByID for a caller that looks up many ids: it lists the project
// folders once instead of globbing them all per id. A transcript written after
// that listing is not seen.
type Index struct {
	projectsDir string
	// list is a test seam.
	list func(dir string) ([]os.DirEntry, error)

	once  sync.Once
	paths map[string][]string
	err   error
}

// NewIndex returns the index of home's transcripts. Nothing is read until the
// first Find.
func NewIndex(home string) *Index {
	return &Index{projectsDir: filepath.Join(home, ".claude", "projects"), list: os.ReadDir}
}

// Find returns what FindByID returns for sessionID, except that a folder that
// cannot be listed is an error rather than a folder with no match.
func (x *Index) Find(sessionID string) ([]string, error) {
	x.once.Do(func() { x.paths, x.err = x.build() })
	if x.err != nil {
		return nil, x.err
	}
	return slices.Clone(x.paths[sessionID]), nil
}

func (x *Index) build() (map[string][]string, error) {
	folders, err := x.list(x.projectsDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	paths := map[string][]string{}
	for _, folder := range folders {
		// A symlink may point at a folder, as the glob follows it.
		if !folder.IsDir() && folder.Type()&fs.ModeSymlink == 0 {
			continue
		}
		dir := filepath.Join(x.projectsDir, folder.Name())
		files, err := x.list(dir)
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			if id, ok := strings.CutSuffix(f.Name(), ".jsonl"); ok {
				paths[id] = append(paths[id], filepath.Join(dir, f.Name()))
			}
		}
	}
	for _, p := range paths {
		slices.Sort(p)
	}
	return paths, nil
}
