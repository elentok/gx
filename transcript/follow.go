package transcript

import (
	"bufio"
	"io"
	"os"
	"sync"
	"time"
)

// FollowState is what one reader keeps about one followed file.
type FollowState[T any] interface {
	// Add takes the next complete line, newline included. It must not keep the
	// slice.
	Add(line []byte)
	// Snapshot returns a copy that later calls of Add do not change.
	Snapshot() T
}

// Follower reads only the new lines of growing files into a state per path. A
// file rewritten in place that did not shrink is not detected, on purpose. A
// path not read within IdleLimit is read from its start again.
type Follower[T any] struct {
	// Clock times the idle limit; nil means time.Now. Set it before the first Read.
	Clock func() time.Time

	newState func() FollowState[T]
	// entries has its own lock, apart from each entry's, so one slow read delays
	// only its own file.
	entries Idle[*followed[T]]
}

type followed[T any] struct {
	mu     sync.Mutex // held over a read; guards the fields below
	state  FollowState[T]
	info   os.FileInfo
	offset int64 // just past the last line given to state
	line   []byte
}

// NewFollower builds a Follower; newState is called whenever a file is read
// from its start.
func NewFollower[T any](newState func() FollowState[T]) *Follower[T] {
	return &Follower[T]{newState: newState}
}

// Read feeds the complete lines appended to path since the last call into its
// state and returns the state's snapshot. A missing file is an os.IsNotExist
// error.
func (f *Follower[T]) Read(path string) (T, error) {
	e := f.entries.Get(path, f.Clock, func() *followed[T] { return &followed[T]{} })
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.catchUp(path, f.newState); err != nil {
		var zero T
		return zero, err
	}
	return e.state.Snapshot(), nil
}

// catchUp moves offset one line at a time, so a failed read leaves it in step
// with state.
func (e *followed[T]) catchUp(path string, newState func() FollowState[T]) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if e.state == nil || !os.SameFile(e.info, info) || info.Size() < e.offset {
		e.state, e.offset = newState(), 0
	}
	e.info = info
	if info.Size() == e.offset {
		return nil
	}
	if _, err := file.Seek(e.offset, io.SeekStart); err != nil {
		return err
	}
	reader := bufio.NewReaderSize(file, 64*1024)
	e.line = e.line[:0]
	for {
		part, err := reader.ReadSlice('\n')
		e.line = append(e.line, part...)
		switch err {
		case nil:
			e.state.Add(e.line)
			e.offset += int64(len(e.line))
			e.line = e.line[:0]
		case bufio.ErrBufferFull:
		case io.EOF:
			return nil
		default:
			return err
		}
	}
}
