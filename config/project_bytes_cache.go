package config

import (
	"os"
	"sync"
)

type projectBytes struct {
	info os.FileInfo
	data []byte
}

// fresh says whether fi still names the file the bytes came from. SameFile
// catches a replace by rename that keeps the size and mtime. An in-place write
// of the same size within the mtime granularity goes unseen.
func (p projectBytes) fresh(fi os.FileInfo) bool {
	return os.SameFile(p.info, fi) && p.info.ModTime().Equal(fi.ModTime()) && p.info.Size() == fi.Size()
}

// projectBytesCache holds the raw bytes of each project.json by path. The claim
// pass reads the file several times per Judge, so a stat replaces the read. Only
// bytes are shared: every call parses its own ProjectFile, so callers never
// share pointer fields.
var (
	projectBytesMu    sync.Mutex
	projectBytesCache = map[string]projectBytes{}
	// projectBytesCap is a variable so a test can lower it.
	projectBytesCap = 256
)

func readProjectBytes(path string) ([]byte, error) {
	fi, err := os.Stat(path)
	if err != nil {
		dropProjectBytes(path)
		return nil, err
	}
	projectBytesMu.Lock()
	c, ok := projectBytesCache[path]
	projectBytesMu.Unlock()
	if ok && c.fresh(fi) {
		return c.data, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		dropProjectBytes(path)
		return nil, err
	}
	storeProjectBytes(path, projectBytes{info: fi, data: data})
	return data, nil
}

func storeProjectBytes(path string, entry projectBytes) {
	projectBytesMu.Lock()
	defer projectBytesMu.Unlock()
	if _, held := projectBytesCache[path]; !held && len(projectBytesCache) >= projectBytesCap {
		clear(projectBytesCache)
	}
	projectBytesCache[path] = entry
}

func dropProjectBytes(path string) {
	projectBytesMu.Lock()
	defer projectBytesMu.Unlock()
	delete(projectBytesCache, path)
}
