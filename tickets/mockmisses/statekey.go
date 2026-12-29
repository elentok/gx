package mockmisses

import "strings"

// StateKey names one mock state of one mock file.
type StateKey struct{ File, State string }

// String is "<file>|<state>", the form tickets store. A key with no state is the
// bare file, so a stored line without "|" reads back unchanged.
func (k StateKey) String() string {
	if k.State == "" {
		return k.File
	}
	return k.File + "|" + k.State
}

// ParseStateKey reads a String result. It splits on the last "|", as a file path
// may hold one.
func ParseStateKey(s string) StateKey {
	i := strings.LastIndex(s, "|")
	if i < 0 {
		return StateKey{File: s}
	}
	return StateKey{File: s[:i], State: s[i+1:]}
}

// Key is the state u belongs to.
func (u Unit) Key() StateKey { return StateKey{u.File, u.State} }
