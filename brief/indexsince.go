package brief

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// indexTailBytes is the first read from the index end; it doubles until the
// wanted line is inside.
const indexTailBytes = 64 << 10

// IndexMark is a position at the end of the index: its last complete line. A
// byte offset would not do, because every run's sweep rewrites the index
// without its old lines, which moves all later ones.
type IndexMark []byte

// MarkIndex marks the current end of the index under dataDir. The mark is empty
// when the index has no line or cannot be read.
func MarkIndex(dataDir string) IndexMark {
	var mark IndexMark
	_ = scanIndexTail(dataDir, func(buf []byte, whole bool) bool {
		end := bytes.LastIndexByte(buf, '\n')
		if end < 0 {
			return false
		}
		start := bytes.LastIndexByte(buf[:end], '\n')
		if start < 0 && !whole {
			return false
		}
		mark = bytes.Clone(buf[start+1 : end+1])
		return true
	})
	return mark
}

// ReadIndexSince is ReadIndex for the lines appended after mark, reading only
// the end of the index. With an empty mark, or one swept away since, that is
// every line.
func ReadIndexSince(dataDir string, mark IndexMark) ([]IndexEntry, error) {
	var entries []IndexEntry
	err := scanIndexTail(dataDir, func(buf []byte, whole bool) bool {
		if len(mark) > 0 {
			if at := bytes.LastIndex(buf, mark); at >= 0 {
				entries = parseIndex(buf[at+len(mark):])
				return true
			}
		}
		if whole {
			entries = parseIndex(buf)
		}
		return false
	})
	return entries, err
}

// scanIndexTail hands found ever longer ends of the index, until it returns
// true or has seen the whole file. A missing index is never handed over.
func scanIndexTail(dataDir string, found func(buf []byte, whole bool) bool) error {
	f, err := os.Open(filepath.Join(dataDir, "brief", indexName))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	size, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	for n := int64(indexTailBytes); ; n *= 2 {
		start := max(size-n, 0)
		buf := make([]byte, size-start)
		if _, err := f.ReadAt(buf, start); err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		if found(buf, start == 0) || start == 0 {
			return nil
		}
	}
}
