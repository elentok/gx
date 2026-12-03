package designs

import (
	"os"
	"path/filepath"
	"sync"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketspec"
)

// DraftProgressStep returns the rescan step that publishes a ticket change for
// every map whose drafts progress file differs from the last run's. The store
// watcher ignores the file, so `draft` and `draft submit` ping for a rescan.
func (s *Designs) DraftProgressStep() func() {
	// seen maps an epic address to its progress file at the last run.
	seen := map[string]string{}
	var mu sync.Mutex
	return func() {
		mu.Lock()
		defer mu.Unlock()
		dirs, err := tickets.ProjectDirs(s.ticketStore)
		if err != nil {
			return
		}
		for _, dir := range dirs {
			epics, _ := s.idx.EpicsOf(dir)
			for _, e := range epics {
				if !e.IsMap {
					continue
				}
				manifest := filepath.Join(e.Path, ticketspec.DraftsDir, ticketspec.DraftManifestName)
				// A missing file compares as empty, so the first draft is a change.
				data, _ := os.ReadFile(ticketspec.ProgressPath(manifest))
				addr := tickets.ProjectName(dir) + ":" + filepath.Base(e.Path)
				// A map first seen by this run is not a change.
				if prev, loaded := seen[addr]; loaded && prev != string(data) {
					s.events.Publish(wire.EventTicketChanged, addr)
				}
				seen[addr] = string(data)
			}
		}
	}
}
