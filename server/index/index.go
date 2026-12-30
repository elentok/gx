// Package index is the server's in-memory view of the ticket store: the scan,
// the poll and watch loop that keeps it fresh, and the store reads.
package index

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/elentok/gx/server/broker"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
)

// indexedTicket is a wire.TicketInfo plus what the index keeps but the API does
// not carry.
type indexedTicket struct {
	wire.TicketInfo
	// agent is the ticket's frontmatter `agent:`, the resolver's top input.
	agent string
	// sum fingerprints the file the index read, so a claim can tell the file
	// moved on since.
	sum string
}

// Index is the server's in-memory view of the ticket store.
type Index struct {
	mu        sync.RWMutex
	events    *broker.Broker
	storePath string
	log       *slog.Logger
	list      []indexedTicket
	// loaded is each project's epics as the last scan read them, by project
	// dir. Treated as read-only: readers share it until the next scan.
	loaded map[string][]tickets.Epic

	// gen counts the scans; projCache drops its snapshot when it moves.
	gen       atomic.Uint64
	projCache *tickets.ProjectCache

	// rewatch is set by KeepFresh while it holds a live watch; Rescan reads it.
	rewatch atomic.Pointer[func()]
	// onRescan and ready are set once, before KeepFresh runs.
	onRescan []func()
	ready    func() bool

	// scan is the store read; tests swap it to count and delay scans.
	scan func(string) ([]indexedTicket, map[string][]tickets.Epic, error)
	// now times a Refresh; tests swap it to make one slow without waiting.
	now func() time.Time
	// newWatch starts KeepFresh's store watch; tests swap it to hold one back.
	newWatch func(string) (*StoreWatch, error)
	// flightMu guards running and pending, the single-flight state of Refresh.
	flightMu sync.Mutex
	running  bool
	pending  *flight
}

// Generation moves on every store scan.
func (i *Index) Generation() uint64 { return i.gen.Load() }

// ProjectCache is the store's project dirs, names and project files, valid
// until the next scan.
func (i *Index) ProjectCache() *tickets.ProjectCache { return i.projCache }

// OnRescan registers a step that runs after every store rescan, in
// registration order. Call it before KeepFresh starts.
func (i *Index) OnRescan(step func()) { i.onRescan = append(i.onRescan, step) }

// SetReady sets the gate a rescan waits on: while ready reports false (the
// start-up migrations are rewriting tickets) a rescan reads nothing. With no
// gate set a rescan always runs. Call it before KeepFresh starts.
func (i *Index) SetReady(ready func() bool) { i.ready = ready }

// scanStore reads every project in the ticket store. Always a full read of the
// files: the index never merges, so the file wins on every rescan.
func scanStore(storePath string) ([]indexedTicket, map[string][]tickets.Epic, error) {
	list := []indexedTicket{}
	loaded := map[string][]tickets.Epic{}
	if storePath == "" {
		return list, loaded, nil
	}
	dirs, err := tickets.ProjectDirs(storePath)
	if err != nil {
		return nil, nil, err
	}
	for _, dir := range dirs {
		project := tickets.ProjectName(dir)
		epics, err := tickets.LoadResolved(project, dir)
		if err != nil {
			return nil, nil, err
		}
		loaded[dir] = epics
		for _, e := range epics {
			for _, t := range e.Tickets {
				info := ticketInfo(project, filepath.Base(e.Path), t)
				info.RenderedStatus = e.RenderedStatus(t).Word()
				info.EpicMergedAt = e.MergedAt
				info.EpicIsMap = e.IsMap
				info.EpicStatus = e.Status
				list = append(list, info)
			}
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Address < list[j].Address })
	return list, loaded, nil
}

// New does the initial scan. A store the strict scan cannot read yet
// (old-shape tickets a migration is about to rewrite) gives an empty index:
// the scan is deferred to the first rescan after the migrations end. A nil log
// logs to the default logger.
func New(storePath string, events *broker.Broker, log *slog.Logger) *Index {
	if log == nil {
		log = slog.Default()
	}
	i := &Index{events: events, storePath: storePath, log: log, now: time.Now, newWatch: NewStoreWatch}
	i.projCache = tickets.NewProjectCache(storePath, i.gen.Load)
	list, loaded, err := scanStore(storePath)
	if err != nil {
		list, loaded = []indexedTicket{}, map[string][]tickets.Epic{}
	}
	i.list, i.loaded = list, loaded
	return i
}

// Seed sets one project's epics without a scan, for tests that need an index
// no store backs.
func (i *Index) Seed(dir string, epics []tickets.Epic) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.loaded[dir] = epics
}

// slowRefresh is the duration from which Refresh logs at Info. Faster ones log
// at Debug, so they do not bury the warnings in server.log.
const slowRefresh = 500 * time.Millisecond

// Refresh rescans the store and replaces the index, publishing one
// ticket-changed event per ticket that differs. Publishing happens under the
// lock so a snapshot's seq always matches the list it carries. Unlike Rescan
// it ignores the migration gate and runs no OnRescan step.
//
// Scans are single-flight: at most one runs at a time, and callers that arrive
// meanwhile share one trailing scan that starts after they called. Scans run
// one after another, so an older scan never installs over a newer one.
func (i *Index) Refresh() error {
	start := i.now()
	caller := "unknown"
	if pc, _, _, ok := runtime.Caller(1); ok {
		if fn := runtime.FuncForPC(pc); fn != nil {
			caller = fn.Name()
		}
	}
	err := i.refreshSingleFlight()
	duration := i.now().Sub(start)
	level := slog.LevelDebug
	if duration >= slowRefresh {
		level = slog.LevelInfo
	}
	i.log.Log(context.Background(), level, "Refresh", "duration", duration, "caller", caller)
	return err
}

// flight is one scan and the callers waiting on it.
type flight struct {
	done chan struct{}
	err  error
}

func (i *Index) refreshSingleFlight() error {
	i.flightMu.Lock()
	if i.running {
		if i.pending == nil {
			i.pending = &flight{done: make(chan struct{})}
		}
		f := i.pending
		i.flightMu.Unlock()
		<-f.done
		return f.err
	}
	i.running = true
	f := &flight{done: make(chan struct{})}
	i.flightMu.Unlock()
	own := f
	for {
		f.err = i.scanAndInstall()
		close(f.done)
		i.flightMu.Lock()
		f = i.pending
		i.pending = nil
		if f == nil {
			i.running = false
			i.flightMu.Unlock()
			return own.err
		}
		i.flightMu.Unlock()
	}
}

func (i *Index) scanAndInstall() error {
	scan := i.scan
	if scan == nil {
		scan = scanStore
	}
	// Bumped after the scan, even a failed one: a project.json edit made while
	// it ran must not be served from a snapshot built before it.
	defer i.gen.Add(1)
	list, loaded, err := scan(i.storePath)
	if err != nil {
		return err
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	for _, addr := range changedAddresses(i.list, list) {
		i.events.Publish(wire.EventTicketChanged, addr)
	}
	for _, addr := range changedEpicMeta(i.loaded, loaded) {
		i.events.Publish(wire.EventTicketChanged, addr)
	}
	i.list, i.loaded = list, loaded
	return nil
}

// changedEpicMeta lists, in address order, the epics that are new, removed or
// differ between two scans in any field of their own. An epic's ticket.md edit
// changes no TicketInfo, so without this a view of the epic stays stale. It
// compares the whole struct so a new field cannot be forgotten.
func changedEpicMeta(old, next map[string][]tickets.Epic) []string {
	meta := func(m map[string][]tickets.Epic) map[string]tickets.Epic {
		out := map[string]tickets.Epic{}
		for dir, epics := range m {
			project := tickets.ProjectName(dir)
			for _, e := range epics {
				// Drops the tickets, which changedAddresses covers, and the cache.
				out[project+":"+filepath.Base(e.Path)] = e.WithTickets(nil)
			}
		}
		return out
	}
	prev, cur := meta(old), meta(next)
	var changed []string
	for addr, epic := range cur {
		if before, ok := prev[addr]; !ok || !reflect.DeepEqual(before, epic) {
			changed = append(changed, addr)
		}
	}
	for addr := range prev {
		if _, ok := cur[addr]; !ok {
			changed = append(changed, addr)
		}
	}
	sort.Strings(changed)
	return changed
}

// EpicsOf is the project's epics as of the last scan.
func (i *Index) EpicsOf(dir string) ([]tickets.Epic, bool) {
	i.mu.RLock()
	defer i.mu.RUnlock()
	epics, ok := i.loaded[dir]
	return epics, ok
}

// Loaded is each project's epics by project dir as of the last scan. The map
// is shared and read-only: the next scan replaces it, never edits it.
func (i *Index) Loaded() map[string][]tickets.Epic {
	i.mu.RLock()
	defer i.mu.RUnlock()
	return i.loaded
}

// AllEpics is every project's epics as of the last scan.
func (i *Index) AllEpics() [][]tickets.Epic {
	i.mu.RLock()
	defer i.mu.RUnlock()
	out := make([][]tickets.Epic, 0, len(i.loaded))
	for _, es := range i.loaded {
		out = append(out, es)
	}
	return out
}

// ProjectEpics is the named project's directory and epics as of the last scan,
// with no store read. ok is false for a project the scan has not seen.
func (i *Index) ProjectEpics(project string) (dir string, epics []tickets.Epic, ok bool) {
	// Names are asked for without i.mu: the cache has its own lock and may read
	// the disk.
	loaded := i.Loaded()
	cache := i.ProjectCache()
	for d, es := range loaded {
		if cache.Name(d) == project {
			return d, es, true
		}
	}
	return "", nil, false
}

// changedAddresses lists, in address order, tickets added, removed or edited
// between two address-sorted lists.
func changedAddresses(old, next []indexedTicket) []string {
	byAddr := make(map[string]indexedTicket, len(old))
	for _, t := range old {
		byAddr[t.Address] = t
	}
	var changed []string
	for _, t := range next {
		prev, ok := byAddr[t.Address]
		if !ok || !reflect.DeepEqual(prev, t) {
			changed = append(changed, t.Address)
		}
		delete(byAddr, t.Address)
	}
	for addr := range byAddr {
		changed = append(changed, addr)
	}
	sort.Strings(changed)
	return changed
}

func ticketInfo(project, epic string, t tickets.Ticket) indexedTicket {
	addr := func(id string) string { return tickets.Address{Project: project, Epic: epic, ID: id}.String() }
	info := wire.TicketInfo{
		Address:   addr(t.DisplayNumber()),
		Title:     t.Title,
		Status:    t.LegacyStatus(),
		Type:      t.Type,
		BlockedBy: t.BlockedBy,
		File:      t.Path,

		ActualContextWindow:   t.ActualContextWindow,
		ExpectedContextWindow: t.ExpectedContextWindow,
		ElapsedTime:           t.ElapsedTime,
		ActualCost:            t.ActualCost,
		HadCodex:              t.HadCodex,
		Compactions:           t.Compactions,

		Category:   t.Category,
		ExportedAt: t.ExportedAt,
		Mutes:      t.Mutes,
	}
	if t.Parent != nil {
		info.Parent = addr(*t.Parent)
	}
	return indexedTicket{TicketInfo: info, agent: t.Agent, sum: t.Sum}
}

// FileSum fingerprints a ticket file's bytes. An unreadable file has no sum,
// which never equals a readable one's.
func FileSum(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return tickets.SumBytes(data), nil
}

// SumOf is the fingerprint the index holds for addr.
func (i *Index) SumOf(addr string) (string, bool) {
	i.mu.RLock()
	defer i.mu.RUnlock()
	n := sort.Search(len(i.list), func(n int) bool { return i.list[n].Address >= addr })
	if n < len(i.list) && i.list[n].Address == addr {
		return i.list[n].sum, true
	}
	return "", false
}

// Snapshot is every indexed ticket with the event seq it is current to.
func (i *Index) Snapshot() wire.Snapshot {
	snap, _ := i.SnapshotAgents()
	return snap
}

// SnapshotAgents is Snapshot plus each ticket's frontmatter agent, parallel to
// Snapshot.Tickets.
func (i *Index) SnapshotAgents() (wire.Snapshot, []string) {
	i.mu.RLock()
	defer i.mu.RUnlock()
	infos := make([]wire.TicketInfo, len(i.list))
	agents := make([]string, len(i.list))
	for n, t := range i.list {
		infos[n], agents[n] = t.TicketInfo, t.agent
	}
	return wire.Snapshot{Seq: i.events.CurrentSeq(), Tickets: infos}, agents
}
