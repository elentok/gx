package ticketmigrate

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/slices"
)

// MarkMapDone is the rule that a Design is done once every Slice of its list
// that exists in the store has merged. slicePath is the directory of the Slice
// that just merged. The map takes the latest merged_at of its Slices and
// status done. An epic that is no Slice, a Design with an unmerged Slice, or a
// map that is already done with a merged_at changes nothing. With dryRun it
// reports the change without writing.
func MarkMapDone(slicePath string, dryRun bool) (*tickets.MigrationChange, error) {
	projectDir := filepath.Dir(slicePath)
	if filepath.Base(projectDir) == filepath.Base(tickets.ArchiveDir("")) {
		projectDir = filepath.Dir(projectDir)
	}
	designs := []slices.Design{}
	byPath := map[string]tickets.Epic{}
	for _, dir := range []struct {
		path     string
		archived bool
	}{{projectDir, false}, {tickets.ArchiveDir(projectDir), true}} {
		for _, e := range readTicketMDs(dir.path) {
			designs = append(designs, slices.Design{Name: filepath.Base(e.Path), Archived: dir.archived, IsMap: e.IsMap, Slices: e.Slices})
			byPath[e.Path] = e
		}
	}
	ix := slices.NewIndex(designs)
	claim, ok := ix.DesignOf(filepath.Base(slicePath))
	if !ok {
		return nil, nil
	}
	mapPath := filepath.Join(projectDir, claim.Design)
	if claim.Archived {
		mapPath = filepath.Join(tickets.ArchiveDir(projectDir), claim.Design)
	}
	m := byPath[mapPath]
	if !m.HasTicketMD || !m.IsMap || (m.Status == string(schema.StatusDone) && !m.MergedAt.IsZero()) {
		return nil, nil
	}
	var latest time.Time
	for _, entry := range ix.All(claim.Design) {
		s, ok := byPath[filepath.Join(filepath.Dir(mapPath), entry.Epic)]
		if !ok || !s.HasTicketMD {
			// Archived Slices of a live Design live in the archive.
			s, ok = byPath[filepath.Join(tickets.ArchiveDir(projectDir), entry.Epic)]
		}
		if !ok || !s.HasTicketMD {
			continue // broken data: a listed Slice with no epic does not count
		}
		if s.MergedAt.IsZero() {
			return nil, nil
		}
		if s.MergedAt.After(latest) {
			latest = s.MergedAt
		}
	}
	if latest.IsZero() {
		return nil, nil
	}
	if !dryRun {
		if err := epicstamp.OverwriteEpicFieldsInner(mapPath, map[string]any{"merged_at": latest, "status": string(schema.StatusDone)}); err != nil {
			return nil, err
		}
	}
	return &tickets.MigrationChange{
		Path:  filepath.Join(mapPath, "ticket.md"),
		Notes: []string{"merged_at copied from the last merged Slice, status done"},
	}, nil
}

// readTicketMDs reads the ticket.md of every epic directory directly under dir.
func readTicketMDs(dir string) []tickets.Epic {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []tickets.Epic
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		e := tickets.LoadEpicTicketMD(filepath.Join(dir, entry.Name()))
		if e.HasTicketMD {
			out = append(out, e)
		}
	}
	return out
}

// markMapDoneFrozen is the old rule of the migration step: a map is done once
// its literal <map>-impl epic has merged, for stores with no `slices:` list.
// implPath is the impl epic's directory.
func markMapDoneFrozen(implPath string, dryRun bool) (*tickets.MigrationChange, error) {
	mapName, ok := frozenImplDesign(filepath.Base(implPath))
	if !ok {
		return nil, nil
	}
	impl := tickets.LoadEpicTicketMD(implPath)
	if !impl.HasTicketMD || impl.MergedAt.IsZero() {
		return nil, nil
	}
	mapPath := filepath.Join(filepath.Dir(implPath), mapName)
	m := tickets.LoadEpicTicketMD(mapPath)
	if !m.HasTicketMD || !m.IsMap || (m.Status == string(schema.StatusDone) && !m.MergedAt.IsZero()) {
		return nil, nil
	}
	if !dryRun {
		if err := epicstamp.StampEpicFieldsInner(mapPath, map[string]any{"merged_at": impl.MergedAt}); err != nil {
			return nil, err
		}
		if err := epicstamp.OverwriteEpicFieldsInner(mapPath, map[string]any{"status": string(schema.StatusDone)}); err != nil {
			return nil, err
		}
	}
	return &tickets.MigrationChange{
		Path:  filepath.Join(mapPath, "ticket.md"),
		Notes: []string{"merged_at copied from " + frozenImplName(mapName) + ", status done"},
	}, nil
}

// MigrateMapDone applies the frozen rule to every <map>-impl epic under root. A
// rerun changes nothing.
func MigrateMapDone(root string, dryRun bool) ([]tickets.MigrationChange, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var changes []tickets.MigrationChange
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		change, err := markMapDoneFrozen(filepath.Join(root, entry.Name()), dryRun)
		if err != nil {
			return changes, err
		}
		if change != nil {
			changes = append(changes, *change)
		}
	}
	return changes, nil
}
