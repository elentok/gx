package designstats

import (
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"sync"
	"time"

	"github.com/elentok/gx/transcript"
)

// unusedFor is how long the cache keeps a transcript nothing asks for.
const unusedFor = time.Hour

// Cache keeps what was parsed from Claude transcripts, so an unchanged one is
// not opened again and a grown one is read from where the last read ended. The
// zero value works, a nil Cache keeps nothing, and it is safe for concurrent
// use.
type Cache struct {
	// OnRead is a test hook called with each transcript read and the number of
	// bytes taken from it.
	OnRead func(path string, n int64)

	mu     sync.Mutex
	agents parsedFiles[*agentState]
	mains  parsedFiles[*mainState]
	swept  time.Time
	// now replaces time.Now in tests.
	now func() time.Time
}

// Scanner is NewScanner reading through the cache.
func (c *Cache) Scanner(homes Homes) *Scanner { return &Scanner{homes: homes, cache: c} }

// lineState is what the lines of one file have built.
type lineState[S any] interface {
	add(line []byte)
	clone() S
}

type parsedFile[S lineState[S]] struct {
	size    int64
	modTime time.Time
	used    time.Time
	// offset is the end of the last complete line, and kept what the lines up to
	// there built. all also counts an unterminated last line, which the next
	// read parses again.
	offset    int64
	kept, all S
}

type parsedFiles[S lineState[S]] map[string]*parsedFile[S]

// agent returns what the transcript at path shows, empty if it does not exist.
func (c *Cache) agent(path string) (agent, error) {
	if c == nil {
		c = &Cache{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	state, err := read(c, &c.agents, path, newAgentState)
	if err != nil {
		return agent{}, err
	}
	return state.agent(), nil
}

// main returns what telling the Design of the main transcript at path needs.
func (c *Cache) main(path string) (mainState, error) {
	if c == nil {
		c = &Cache{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	state, err := read(c, &c.mains, path, func() *mainState { return &mainState{} })
	if err != nil {
		return mainState{}, err
	}
	return *state.clone(), nil
}

// sweep drops the entries nothing has used for a while.
func (c *Cache) sweep(now time.Time) {
	if now.Sub(c.swept) < unusedFor/10 {
		return
	}
	c.swept = now
	maps.DeleteFunc(c.agents, func(_ string, f *parsedFile[*agentState]) bool { return now.Sub(f.used) >= unusedFor })
	maps.DeleteFunc(c.mains, func(_ string, f *parsedFile[*mainState]) bool { return now.Sub(f.used) >= unusedFor })
}

// read brings the entry of path up to date. c.mu is held, and what it returns
// is only good until it is released.
func read[S lineState[S]](c *Cache, files *parsedFiles[S], path string, empty func() S) (S, error) {
	now := time.Now
	if c.now != nil {
		now = c.now
	}
	at := now()
	c.sweep(at)

	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		delete(*files, path)
		return empty(), nil
	}
	if err != nil {
		return empty(), err
	}
	file := (*files)[path]
	if file != nil && file.size == info.Size() && file.modTime.Equal(info.ModTime()) {
		file.used = at
		return file.all, nil
	}

	f, err := os.Open(path)
	if err != nil {
		return empty(), err
	}
	defer f.Close()
	if file == nil || info.Size() < file.size || !endsLine(f, file.offset) {
		kept := empty()
		file = &parsedFile[S]{kept: kept, all: kept}
		if *files == nil {
			*files = parsedFiles[S]{}
		}
		(*files)[path] = file
	}
	file.used = at

	var taken int64
	var torn []byte
	err = transcript.ForEachLine(io.NewSectionReader(f, file.offset, info.Size()-file.offset), func(line []byte) {
		taken += int64(len(line))
		if line[len(line)-1] != '\n' {
			torn = append(torn, line...)
			return
		}
		file.kept.add(line)
		file.offset += int64(len(line))
	})
	if c.OnRead != nil {
		c.OnRead(path, taken)
	}
	if err != nil {
		// kept and offset still agree, so the next read goes on from there.
		file.size = -1
		return empty(), err
	}
	file.all = file.kept
	if len(torn) > 0 {
		file.all = file.kept.clone()
		file.all.add(torn)
	}
	file.size, file.modTime = info.Size(), info.ModTime()
	return file.all, nil
}

// endsLine reports whether a line of f ends right before offset.
func endsLine(f *os.File, offset int64) bool {
	if offset == 0 {
		return true
	}
	last := []byte{0}
	_, err := f.ReadAt(last, offset-1)
	return err == nil && last[0] == '\n'
}
