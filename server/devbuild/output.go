package devbuild

import (
	"bytes"
	"crypto/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// maxLines is how many output lines a read carries.
const maxLines = 500

const logPrefix, logSuffix = "build-", ".log"

// output is where make's stdout and stderr go: the raw bytes to the build's log
// file, and the last lines to memory.
type output struct {
	// onWrite is called after each write, with no lock held.
	onWrite func()

	mu      sync.Mutex
	f       *os.File
	lines   []string // complete lines, cleaned
	partial []byte   // the unfinished line, raw
}

// openOutput creates a new log file in dir.
func openOutput(dir string, onWrite func()) (*output, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	name := logPrefix + time.Now().UTC().Format("20060102T150405") + "-" + rand.Text() + logSuffix
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	return &output{onWrite: onWrite, f: f}, nil
}

// Write never fails: an error would break make's pipe, and a full disk must not
// change what the build does.
func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	_, _ = o.f.Write(p)
	data := append(o.partial, p...)
	for {
		i := bytes.IndexByte(data, '\n')
		if i < 0 {
			break
		}
		o.lines = append(o.lines, cleanLine(data[:i]))
		data = data[i+1:]
	}
	// A progress line redrawn with CR alone would otherwise grow without end.
	if i := bytes.LastIndexByte(bytes.TrimRight(data, "\r"), '\r'); i >= 0 {
		data = data[i+1:]
	}
	o.partial = slices.Clone(data)
	if extra := len(o.lines) - maxLines; extra > 0 {
		o.lines = slices.Delete(o.lines, 0, extra)
	}
	o.mu.Unlock()
	o.onWrite()
	return len(p), nil
}

// tail is the last lines, the unfinished one included.
func (o *output) tail() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	lines := slices.Clone(o.lines)
	if len(o.partial) > 0 {
		lines = append(lines, cleanLine(o.partial))
	}
	return lines[max(0, len(lines)-maxLines):]
}

func (o *output) close() { _ = o.f.Close() }

// cleanLine is what a terminal would leave of a line: the text after the last
// redraw, without colour codes. A CR at the end belongs to the line end.
func cleanLine(raw []byte) string {
	line := strings.TrimRight(string(raw), "\r")
	return ansi.Strip(line[strings.LastIndexByte(line, '\r')+1:])
}
