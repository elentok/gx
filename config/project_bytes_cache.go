package config

import (
	"os"
	"sync"
	"time"
)

type projectBytes struct {
	mtime time.Time
	size  int64
	data  []byte
}

// projectBytesCache holds the raw bytes of each project.json by path. The claim
// pass reads the file several times per Judge, so a stat replaces the read; an
// edit changes the mtime or size. Only bytes are shared: every call parses its
// own ProjectFile, so callers never share pointer fields.
var projectBytesCache sync.Map

func readProjectBytes(path string) ([]byte, error) {
	fi, err := os.Stat(path)
	if err != nil {
		projectBytesCache.Delete(path)
		return nil, err
	}
	if v, ok := projectBytesCache.Load(path); ok {
		if c := v.(projectBytes); c.mtime.Equal(fi.ModTime()) && c.size == fi.Size() {
			return c.data, nil
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		projectBytesCache.Delete(path)
		return nil, err
	}
	projectBytesCache.Store(path, projectBytes{mtime: fi.ModTime(), size: fi.Size(), data: data})
	return data, nil
}
