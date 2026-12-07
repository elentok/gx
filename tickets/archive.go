package tickets

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/config"
	sliceslist "github.com/elentok/gx/tickets/slices"
)

// ArchiveDir returns scratchDir's ".archive" subdirectory, the filesystem
// convention (see the gx-cleanup skill) for a fully-merged, fully-done epic
// moved out of the active tracker.
func ArchiveDir(scratchDir string) string {
	return filepath.Join(scratchDir, ".archive")
}

// CountArchivedEpics reports how many epics live under scratchDir's
// ".archive" directory via a flat, non-recursive directory listing — no
// ticket-file parsing. It's cheap enough to call unconditionally (e.g. every
// Tickets tab load and auto-refresh tick). A missing ".archive" directory is
// not an error: it reports zero, mirroring how Load handles a missing
// ".scratch/".
func CountArchivedEpics(scratchDir string) (int, error) {
	names, err := ArchivedEpicNames(scratchDir)
	return len(names), err
}

// ArchivedEpicNames is the set of epic names under scratchDir's ".archive"
// directory, from the same flat listing as CountArchivedEpics. A missing
// directory is an empty set.
func ArchivedEpicNames(scratchDir string) (map[string]bool, error) {
	entries, err := os.ReadDir(ArchiveDir(scratchDir))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	names := map[string]bool{}
	for _, entry := range entries {
		if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
			names[entry.Name()] = true
		}
	}
	return names, nil
}

// LoadArchived walks scratchDir's ".archive" directory the same way Load
// walks ".scratch/", reusing the same per-epic parsing (including malformed/
// unreadable ticket file handling). It's a separate entry point from Load,
// not a flag on it, since callers load it lazily and on a different cadence
// than the active tracker. A missing ".archive" directory is not an error:
// it returns a nil/empty slice, matching Load's handling of a missing
// ".scratch/".
func LoadArchived(scratchDir string) ([]Epic, error) {
	return Load(ArchiveDir(scratchDir))
}

// LoadArchivedResolved is LoadArchived with each ticket held as LoadResolved
// holds it, resolving refs against the archive and live, the project's loaded
// epics. Without it a whole-epic blocker reads as an error.
func LoadArchivedResolved(project, projectDir string, live []Epic) ([]Epic, error) {
	archived, err := LoadArchived(projectDir)
	if err != nil {
		return nil, err
	}
	names, err := ArchivedEpicNames(projectDir)
	if err != nil {
		return nil, err
	}
	// As in LoadResolved, an unreadable project.json fails closed.
	pf, _ := config.ReadProjectFile(projectDir)
	all := slices.Concat(archived, live)
	return resolveEpicHold(project, EpicReleaseOf(pf), all, names)[:len(archived)], nil
}

// LoadArchivedMeta is LoadArchived for a reader of entry-file fields only: the
// epics carry no Tickets, no ticket file is opened, and an unchanged entry file
// is parsed once. The archive only grows, so a request path must not read it
// whole.
func LoadArchivedMeta(scratchDir string) ([]Epic, error) {
	return LoadEpicsWith(ArchiveDir(scratchDir), loadEpicMeta)
}

// SliceIndex builds the Slice index over a project's live epics and its
// archived ones (LoadArchivedMeta reads the entry files only).
func SliceIndex(live, archived []Epic) *sliceslist.Index {
	return sliceslist.NewIndex(sliceDesigns(live, archived))
}

func sliceDesigns(live, archived []Epic) []sliceslist.Design {
	var designs []sliceslist.Design
	for i, es := range [][]Epic{live, archived} {
		for _, e := range es {
			designs = append(designs, sliceslist.Design{Name: e.Name, Archived: i == 1, IsMap: e.IsMap, Slices: e.Slices, Dir: e.Path})
		}
	}
	return designs
}

var epicMetaCache = NewStatCache(cloneEpicMeta)

func loadEpicMeta(scratchDir, name string) Epic {
	epicPath := filepath.Join(scratchDir, name)
	return epicMetaCache.Get(epicEntryPath(epicPath), func() Epic {
		epic := Epic{Name: name, Path: epicPath}
		_ = loadEpicTicketMD(&epic)
		return epic
	})
}

// cloneEpicMeta copies every reference an entry file can fill.
func cloneEpicMeta(e Epic) Epic {
	e.BlockedBy = slices.Clone(e.BlockedBy)
	e.MergeBlockFiles = slices.Clone(e.MergeBlockFiles)
	e.TrunkConflictFiles = slices.Clone(e.TrunkConflictFiles)
	e.FrontmatterErrs = slices.Clone(e.FrontmatterErrs)
	e.Slices = sliceslist.Clone(e.Slices)
	e.AutoMerge = clonePtr(e.AutoMerge)
	e.LinesAdded = clonePtr(e.LinesAdded)
	e.LinesRemoved = clonePtr(e.LinesRemoved)
	e.TotalTokens = clonePtr(e.TotalTokens)
	if e.Friction = clonePtr(e.Friction); e.Friction != nil {
		f := e.Friction
		f.PausesByReason = maps.Clone(f.PausesByReason)
		f.RunEvents = maps.Clone(f.RunEvents)
		f.PauseEndings = maps.Clone(f.PauseEndings)
		f.PersonPauseSecs = slices.Clone(f.PersonPauseSecs)
	}
	return e
}

func clonePtr[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}
