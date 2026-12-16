package harness

import "sync"

// PathMemo remembers, for one claim pass, whether a program was found on a PATH.
// Every held judge of a pass asks, and each ask stats every PATH dir. Build a new
// one per pass and never keep it: it never expires. A nil PathMemo remembers
// nothing.
type PathMemo struct {
	mu      sync.Mutex
	entries map[pathKey]bool
}

type pathKey struct{ program, path string }

// NewPathMemo starts an empty memo for one pass.
func NewPathMemo() *PathMemo { return &PathMemo{} }

// missing is whether lookPath fails for program. path names the PATH lookPath
// searches ("" for the server's own), so a project's own PATH has its own entry.
func (m *PathMemo) missing(program, path string, lookPath func(string) (string, error)) bool {
	if m == nil {
		_, err := lookPath(program)
		return err != nil
	}
	key := pathKey{program, path}
	m.mu.Lock()
	missing, ok := m.entries[key]
	m.mu.Unlock()
	if ok {
		return missing
	}
	_, err := lookPath(program)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.entries == nil {
		m.entries = map[pathKey]bool{}
	}
	m.entries[key] = err != nil
	return err != nil
}
