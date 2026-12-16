// Package tailfile reads the end of a large file.
package tailfile

import (
	"bytes"
	"io"
	"os"
)

// Lines returns the whole lines in the last budget bytes of path, and how
// many bytes it read.
func Lines(path string, budget int64) (lines [][]byte, read int64) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0
	}
	defer f.Close()
	size, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return nil, 0
	}
	start := max(size-budget, 0)
	buf := make([]byte, size-start)
	if _, err := f.ReadAt(buf, start); err != nil && err != io.EOF {
		return nil, 0
	}
	lines = bytes.Split(buf, []byte("\n"))
	if start > 0 {
		lines = lines[1:] // the first line is probably cut
	}
	return lines, int64(len(buf))
}
