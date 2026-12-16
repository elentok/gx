package queue

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"slices"
	"strings"
)

// persistedSet is a set of strings kept in a JSON file beside the queue file.
type persistedSet struct{ path string }

func (p persistedSet) load() (map[string]bool, error) {
	set := map[string]bool{}
	data, err := os.ReadFile(p.path)
	if errors.Is(err, os.ErrNotExist) {
		return set, nil
	}
	if err != nil {
		return nil, err
	}
	var keys []string
	if err := json.Unmarshal(data, &keys); err != nil {
		return nil, err
	}
	for _, k := range keys {
		set[k] = true
	}
	return set, nil
}

// save writes through a rename, like the queue file.
func (p persistedSet) save(set map[string]bool) error {
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	data, err := json.Marshal(keys)
	if err != nil {
		return err
	}
	tmp := p.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p.path)
}

func (p persistedSet) saveIfChanged(prev, next map[string]bool) error {
	if maps.Equal(prev, next) {
		return nil
	}
	return p.save(next)
}

// with is cur plus key, saved. On a failed save it returns cur, so the caller keeps its set.
func (p persistedSet) with(cur map[string]bool, key string) (map[string]bool, error) {
	next := cloneSet(cur)
	next[key] = true
	if err := p.save(next); err != nil {
		return cur, err
	}
	return next, nil
}

// without is cur minus key, saved. On a failed save it returns cur, so the caller keeps its set.
func (p persistedSet) without(cur map[string]bool, key string) (map[string]bool, error) {
	next := cloneSet(cur)
	delete(next, key)
	if err := p.save(next); err != nil {
		return cur, err
	}
	return next, nil
}

// sortRoots sorts roots by their string form.
func sortRoots(roots []RootRef) []RootRef {
	slices.SortFunc(roots, func(a, b RootRef) int { return strings.Compare(a.String(), b.String()) })
	return roots
}
