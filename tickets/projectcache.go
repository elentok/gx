package tickets

import (
	"path/filepath"
	"sync"

	"github.com/elentok/gx/config"
)

// ProjectCache holds a store's project dirs, names and project files for one
// store generation. The generation counter moves on every store rescan, so
// between rescans (or an Invalidate) a page refresh reads the cache and not
// every project.json.
type ProjectCache struct {
	// Read is the project.json read; tests swap it to count reads. Nil means
	// config.ReadProjectFile.
	Read func(dir string) (config.ProjectFile, error)

	store string
	gen   func() uint64

	mu    sync.Mutex
	at    uint64
	built bool
	dirs  []string
	files map[string]config.ProjectFile
	// err is why the snapshot of generation at failed, kept so that one bad
	// project file does not cost a store scan on every read.
	err error
}

// NewProjectCache builds a cache of the store at storePath that drops its
// snapshot whenever gen changes. With a nil gen it keeps no snapshot and reads
// the disk each time, for a caller with no store scan to follow.
func NewProjectCache(storePath string, gen func() uint64) *ProjectCache {
	return &ProjectCache{store: storePath, gen: gen}
}

func (c *ProjectCache) read(dir string) (config.ProjectFile, error) {
	if c.Read != nil {
		return c.Read(dir)
	}
	return config.ReadProjectFile(dir)
}

// scan reads every project in the store.
func (c *ProjectCache) scan() (dirs []string, files map[string]config.ProjectFile, err error) {
	files = map[string]config.ProjectFile{}
	err = forEachProjectRead(c.store, c.read, func(dir string, pf config.ProjectFile) bool {
		dirs = append(dirs, dir)
		files[dir] = pf
		return false
	})
	if err != nil {
		return nil, nil, err
	}
	return dirs, files, nil
}

// snapshot builds the current generation's files on a miss. Callers hold c.mu.
func (c *ProjectCache) snapshot() error {
	if g := c.gen(); !c.built || c.at != g {
		c.dirs, c.files, c.err = c.scan()
		c.built, c.at = true, g
	}
	return c.err
}

// Invalidate drops the snapshot, for a writer of a project.json that must be
// seen before the next scan.
func (c *ProjectCache) Invalidate() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.built = false
}

// Dirs is ProjectDirs for the cached generation.
func (c *ProjectCache) Dirs() ([]string, error) {
	if c.gen == nil {
		dirs, _, err := c.scan()
		return dirs, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.snapshot(); err != nil {
		return nil, err
	}
	return append([]string(nil), c.dirs...), nil
}

// File is config.ReadProjectFile for the cached generation. A dir the snapshot
// does not hold, and every dir after a failed scan, goes to disk and is not
// cached.
func (c *ProjectCache) File(dir string) (config.ProjectFile, error) {
	if c.gen != nil {
		c.mu.Lock()
		// A failed scan holds no files, so its error needs no check here.
		_ = c.snapshot()
		pf, ok := c.files[dir]
		c.mu.Unlock()
		if ok {
			return pf, nil
		}
	}
	return c.read(dir)
}

// Name is ProjectName for the cached generation.
func (c *ProjectCache) Name(dir string) string {
	if pf, err := c.File(dir); err == nil && pf.Name != nil && *pf.Name != "" {
		return *pf.Name
	}
	return filepath.Base(dir)
}
