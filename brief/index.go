package brief

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/brief/filelock"
)

// The index has one file per UTC day under brief/index/, so old lines go away
// by deleting files. It can hold hundreds of MB: read it line by line.
const (
	indexDirName, indexDayName, indexExt = "index", "2006-01-02", ".jsonl"
	// legacyIndexName is the single file older gx builds write. It is read as
	// the oldest part of the index until it ages out.
	legacyIndexName = "index" + indexExt
)

// lockIndex takes the lock appenders share, so two long lines never mix.
func lockIndex(logDir string) (unlock func(), err error) {
	return filelock.Lock(filepath.Join(logDir, "index.lock"))
}

// dayFiles are the paths of the day files, oldest first.
func dayFiles(logDir string) ([]string, error) {
	dir := filepath.Join(logDir, indexDirName)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var files []string
	for _, e := range entries { // ReadDir sorts by name, so by day
		if strings.HasSuffix(e.Name(), indexExt) {
			files = append(files, filepath.Join(dir, e.Name()))
		}
	}
	return files, nil
}

// indexFiles are all the files of the index, oldest first.
func indexFiles(logDir string) ([]string, error) {
	files, err := dayFiles(logDir)
	if err != nil {
		return nil, err
	}
	legacy := filepath.Join(logDir, legacyIndexName)
	if _, err := os.Stat(legacy); err == nil {
		files = append([]string{legacy}, files...)
	}
	return files, nil
}

// scanFile calls fn with each line of path from byte from, none if swept away.
func scanFile(path string, from int64, fn func(line []byte)) error {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Seek(from, io.SeekStart); err != nil {
		return err
	}
	// No bufio.Scanner: its line cap would cut off the rest of the index.
	rd := bufio.NewReaderSize(f, 1<<20)
	for {
		line, err := rd.ReadBytes('\n')
		if len(line) > 0 {
			fn(line)
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func decodeLine(line []byte, fn func(IndexEntry)) {
	var e IndexEntry
	if json.Unmarshal(line, &e) == nil {
		fn(e)
	}
}

// scanEntries calls fn with each entry of path from byte from.
func scanEntries(path string, from int64, fn func(IndexEntry)) error {
	return scanFile(path, from, func(line []byte) { decodeLine(line, fn) })
}

// ScanIndexLines calls fn with each raw line under dataDir, oldest first.
func ScanIndexLines(dataDir string, fn func(line []byte)) error {
	files, err := indexFiles(filepath.Join(dataDir, "brief"))
	if err != nil {
		return err
	}
	for _, path := range files {
		if err := scanFile(path, 0, fn); err != nil {
			return err
		}
	}
	return nil
}

// ScanIndex calls fn with the entry of each line that contains the text, oldest
// first. Lines without it are not decoded; an empty text matches every line.
func ScanIndex(dataDir, contains string, fn func(IndexEntry)) error {
	want := []byte(contains)
	return ScanIndexLines(dataDir, func(line []byte) {
		if bytes.Contains(line, want) {
			decodeLine(line, fn)
		}
	})
}

// ReadIndex returns every entry, oldest first. It holds the whole index in
// memory, so only tests use it.
func ReadIndex(dataDir string) ([]IndexEntry, error) {
	var entries []IndexEntry
	err := ScanIndex(dataDir, "", func(e IndexEntry) { entries = append(entries, e) })
	return entries, err
}

// LastIndexEntry is the newest entry that match accepts. It reads the newest
// files first and stops at the first one that has a match.
func LastIndexEntry(dataDir string, match func(IndexEntry) bool) (last IndexEntry, found bool, err error) {
	files, err := indexFiles(filepath.Join(dataDir, "brief"))
	if err != nil {
		return last, false, err
	}
	for _, path := range slices.Backward(files) {
		err := scanEntries(path, 0, func(e IndexEntry) {
			if match(e) {
				last, found = e, true
			}
		})
		if err != nil || found {
			return last, found, err
		}
	}
	return last, false, nil
}

// IndexMark is a position at the end of the index; zero is before every line.
type IndexMark struct {
	file string
	size int64
}

// MarkIndex marks the end of the index under dataDir.
func MarkIndex(dataDir string) IndexMark {
	logDir := filepath.Join(dataDir, "brief")
	// The lock keeps the mark off the middle of a line being written.
	if unlock, err := lockIndex(logDir); err == nil {
		defer unlock()
	}
	files, err := dayFiles(logDir)
	if err != nil || len(files) == 0 {
		return IndexMark{}
	}
	info, err := os.Stat(files[len(files)-1])
	if err != nil {
		return IndexMark{}
	}
	return IndexMark{file: files[len(files)-1], size: info.Size()}
}

// ReadIndexSince returns the lines appended to the day files after mark.
func ReadIndexSince(dataDir string, mark IndexMark) ([]IndexEntry, error) {
	files, err := dayFiles(filepath.Join(dataDir, "brief"))
	if err != nil {
		return nil, err
	}
	var entries []IndexEntry
	for _, path := range files {
		if path < mark.file {
			continue
		}
		var from int64
		if path == mark.file {
			from = mark.size
		}
		if err := scanEntries(path, from, func(e IndexEntry) { entries = append(entries, e) }); err != nil {
			return nil, err
		}
	}
	return entries, nil
}

// appendIndex adds e to the file of today.
func appendIndex(logDir string, e indexEntry) error {
	line, err := json.Marshal(e)
	if err != nil {
		return err
	}
	unlock, err := lockIndex(logDir)
	if err != nil {
		return err
	}
	defer unlock()
	dir := filepath.Join(logDir, indexDirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// Taken under the lock, so a later append never lands in an earlier day.
	name := time.Now().UTC().Format(indexDayName) + indexExt
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(line, '\n'))
	return err
}

// sweepIndex deletes the index files that are all older than cutoff.
func sweepIndex(logDir string, cutoff time.Time) {
	files, err := dayFiles(logDir)
	if err != nil {
		return
	}
	for _, path := range files {
		day, err := time.Parse(indexDayName, strings.TrimSuffix(filepath.Base(path), indexExt))
		if err == nil && !day.AddDate(0, 0, 1).After(cutoff) {
			_ = os.Remove(path)
		}
	}
	legacy := filepath.Join(logDir, legacyIndexName)
	if info, err := os.Stat(legacy); err == nil && info.ModTime().Before(cutoff) {
		_ = os.Remove(legacy)
	}
}
