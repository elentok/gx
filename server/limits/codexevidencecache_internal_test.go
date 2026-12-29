package limits

import (
	"maps"
	"testing"

	"github.com/elentok/gx/spendcollect"
)

// countingBuilder is an evidence builder that counts its calls.
type countingBuilder struct{ calls int }

func (b *countingBuilder) build() (map[string]string, spendcollect.ProjectEvidence) {
	b.calls++
	return map[string]string{"live": "stored", "old": "stored"}, spendcollect.ProjectEvidence{}
}

func TestCodexEvidenceCache_ChangedSignatureBuildsAndLiveGroupsWin(t *testing.T) {
	t.Parallel()
	var cache codexEvidenceCache
	var b countingBuilder

	ev, changed := cache.Refresh("sig", map[string]string{"live": "running"}, b.build)

	want := map[string]string{"live": "running", "old": "stored"}
	if !changed || b.calls != 1 || !maps.Equal(ev.groups, want) {
		t.Errorf("Refresh = %v, changed %v, %d builds, want %v, changed, 1 build", ev.groups, changed, b.calls, want)
	}
}

func TestCodexEvidenceCache_CommittedSignatureIsNotBuiltAgain(t *testing.T) {
	t.Parallel()
	var cache codexEvidenceCache
	var b countingBuilder
	first, _ := cache.Refresh("sig", nil, b.build)
	cache.Commit(first)

	ev, changed := cache.Refresh("sig", nil, b.build)

	if changed || b.calls != 1 || !maps.Equal(ev.groups, first.groups) {
		t.Errorf("Refresh = %v, changed %v, %d builds, want %v, unchanged, 1 build", ev.groups, changed, b.calls, first.groups)
	}
}

func TestCodexEvidenceCache_RefreshWithoutCommitBuildsAgain(t *testing.T) {
	t.Parallel()
	var cache codexEvidenceCache
	var b countingBuilder
	cache.Refresh("sig", nil, b.build)

	_, changed := cache.Refresh("sig", nil, b.build)

	if !changed || b.calls != 2 {
		t.Errorf("Refresh changed %v, %d builds, want changed, 2 builds", changed, b.calls)
	}
}

func TestCodexEvidenceCache_NoTicketStoreGivesTheLiveGroups(t *testing.T) {
	t.Parallel()
	var cache codexEvidenceCache
	live := map[string]string{"live": "running"}

	ev, changed := cache.Refresh("sig", live, nil)

	if !changed || !maps.Equal(ev.groups, live) {
		t.Errorf("Refresh = %v, changed %v, want %v, changed", ev.groups, changed, live)
	}
}
