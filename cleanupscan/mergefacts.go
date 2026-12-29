package cleanupscan

import (
	"errors"
	"maps"
	"sync"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
)

type commitPair struct{ a, b string }

// mergeFacts caches what never changes for a commit id. It holds no verdict and
// no ancestry: trunk and epic branches move and get rewritten.
type mergeFacts struct {
	mu       sync.Mutex
	patchIDs map[string]string     // by commit
	bases    map[commitPair]string // "" when the two share no history
	squashes map[commitPair]string // by merge base and tip
}

// factsByRepo is per repo, because a repo's diff settings shape its patch ids.
var factsByRepo sync.Map

func factsFor(root string) *mergeFacts {
	facts, _ := factsByRepo.LoadOrStore(root, &mergeFacts{
		patchIDs: map[string]string{},
		bases:    map[commitPair]string{},
		squashes: map[commitPair]string{},
	})
	return facts.(*mergeFacts)
}

// mergeBases returns the merge base of each pair. A pair git fails on has none,
// so its branch is not proven merged; only a real answer is cached.
func (f *mergeFacts) mergeBases(dir string, pairs []commitPair) map[commitPair]string {
	result, missing := lookup(f, f.bases, pairs)
	found := make([]string, len(missing))
	known := make([]bool, len(missing))
	inParallel(len(missing), func(i int) {
		base, err := git.MergeBase(dir, missing[i].a, missing[i].b)
		var runErr *git.RunError
		if err == nil {
			found[i], known[i] = base, true
		} else if errors.As(err, &runErr) && runErr.Code == 1 {
			known[i] = true
		}
	})
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, pair := range missing {
		result[pair] = found[i]
		if known[i] {
			f.bases[pair] = found[i]
		}
	}
	return result
}

func (f *mergeFacts) commitPatchIDs(dir string, commits []string) (map[string]string, error) {
	result, missing := lookup(f, f.patchIDs, commits)
	if len(missing) == 0 {
		return result, nil
	}
	found, err := history.CommitPatchIDs(dir, missing)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	maps.Copy(f.patchIDs, found)
	maps.Copy(result, found)
	return result, nil
}

func (f *mergeFacts) squashPatchIDs(dir string, pairs []commitPair) (map[commitPair]string, error) {
	result, missing := lookup(f, f.squashes, pairs)
	found := make([]string, len(missing))
	errs := make([]error, len(missing))
	inParallel(len(missing), func(i int) {
		found[i], errs[i] = history.DiffPatchID(dir, missing[i].a, missing[i].b)
	})
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, pair := range missing {
		result[pair], f.squashes[pair] = found[i], found[i]
	}
	return result, nil
}

// lookup splits keys into the cached values and the keys still to compute.
func lookup[K comparable](f *mergeFacts, cache map[K]string, keys []K) (hits map[K]string, missing []K) {
	f.mu.Lock()
	defer f.mu.Unlock()
	hits = map[K]string{}
	asked := map[K]bool{}
	for _, key := range keys {
		if value, ok := cache[key]; ok {
			hits[key] = value
		} else if !asked[key] {
			asked[key] = true
			missing = append(missing, key)
		}
	}
	return hits, missing
}
