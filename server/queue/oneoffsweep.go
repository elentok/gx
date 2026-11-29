package queue

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/projectlock"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
	"github.com/elentok/gx/tickets/ticketmove"
)

// Sweep ages out one-offs: 30 days after a one-off finished, it moves into the
// aged-out folder of the month it was created. It runs after each rescan, so a
// move cut short by a crash is finished by the first rescan of the next server.
func (o *OneOffs) Sweep() { o.SweepAt(time.Now()) }

const oneOffAge = 30 * 24 * time.Hour

const (
	sweepBackoffBase = time.Minute
	sweepBackoffCap  = time.Hour
)

// sweepBackoff is one stuck family's retry state.
type sweepBackoff struct {
	failures int
	retryAt  time.Time
}

// SweepAt is Sweep with the clock supplied, so a test can walk the back-off.
// A family that failed is retried after 1 minute, doubling up to a 1 hour cap,
// so one stuck ticket does not cost its failure on every rescan. Only the first
// failure logs at warn; the retries stay quiet. The state is in memory and ends
// when the family succeeds or leaves the store.
func (o *OneOffs) SweepAt(now time.Time) {
	if o.TicketStore == "" {
		return
	}
	o.sweepMu.Lock()
	defer o.sweepMu.Unlock()
	if o.backoff == nil {
		o.backoff = map[string]*sweepBackoff{}
	}
	seen := map[string]bool{}
	listed := true
	defer func() {
		if !listed {
			return // a project that failed to load may still hold its stuck tickets
		}
		for key := range o.backoff {
			if !seen[key] {
				delete(o.backoff, key)
			}
		}
	}()

	dirs, err := tickets.ProjectDirs(o.TicketStore)
	if err != nil {
		listed = false
		o.Log.Warn("sweep one-offs", "err", err)
		return
	}
	changed := false
	for _, dir := range dirs {
		live, archived, err := tickets.LoadOneOffs(dir)
		if err != nil {
			listed = false
			o.Log.Warn("sweep one-offs", "dir", dir, "err", err)
			continue
		}
		for _, epic := range []tickets.Epic{live, archived} {
			for _, fam := range families(epic) {
				key := tickets.Address{Project: tickets.ProjectName(dir), Epic: epic.Name, ID: fam[0].Identifier}.String()
				seen[key] = true
				b := o.backoff[key]
				if b != nil && now.Before(b.retryAt) {
					continue
				}
				wrote, err := o.ageOut(dir, epic.Name, fam, now)
				changed = changed || wrote
				if err != nil {
					if b == nil {
						b = &sweepBackoff{}
						o.backoff[key] = b
						o.Log.Warn("age out one-off", "ticket", key, "err", err)
					} else {
						o.Log.Debug("age out one-off retry failed", "ticket", key, "err", err)
					}
					b.failures++
					b.retryAt = now.Add(min(sweepBackoffBase<<(b.failures-1), sweepBackoffCap))
					continue
				}
				delete(o.backoff, key)
			}
		}
	}
	if changed {
		if err := o.Index.Refresh(); err != nil {
			o.Log.Warn("refresh after one-off sweep", "err", err)
		}
	}
	for _, dir := range dirs {
		o.dequeueIdleOneOffs(dir)
	}
}

// dequeueIdleOneOffs takes the project's one-offs root off the queue once no
// live one-off is left; the next submit queues it again. A submit writes its
// ticket before it looks at the queue, so the disk check under the queue lock
// either sees that ticket (root stays) or the submit finds the root gone and
// queues it afresh.
func (o *OneOffs) dequeueIdleOneOffs(dir string) {
	root := RootRef{Project: tickets.ProjectName(dir), Epic: OneOffsEpic}
	removed, err := o.Queue.removeRootIf(root, func() bool {
		return !o.oneOffsLive(dir, root)
	})
	if err != nil {
		o.Log.Warn("dequeue idle one-offs", "root", root, "err", err)
	} else if removed {
		o.Events.Publish(wire.EventQueueChanged, root.String())
	}
}

// oneOffsLive reports whether a one-off is still pending, or its run is tracked.
// Failed, paused and needs-* tickets are not terminal, so they count.
func (o *OneOffs) oneOffsLive(dir string, root RootRef) bool {
	live, _, err := tickets.LoadOneOffs(dir)
	if err != nil {
		return true
	}
	for _, t := range live.Tickets {
		addr := tickets.Address{Project: root.Project, Epic: OneOffsEpic, ID: t.Identifier}
		if _, tracked := o.Registry.Tracked(addr.String()); tracked {
			return true
		}
		if !tickets.IsTerminalStatus(t.Status) {
			return true
		}
	}
	return false
}

// families groups e's tickets by their topmost ancestor, which comes first; the
// rest follow from shallowest to deepest.
func families(e tickets.Epic) [][]tickets.Ticket {
	forks := e.ForkParents()
	depth := map[string]int{}
	byRoot := map[string][]tickets.Ticket{}
	var roots []string
	for _, t := range e.Tickets {
		root, d := t, 0
		for p, ok := forks.Of(root); ok; p, ok = forks.Of(root) {
			root, d = p, d+1
		}
		depth[t.Identifier] = d
		if _, ok := byRoot[root.Identifier]; !ok {
			roots = append(roots, root.Identifier)
		}
		byRoot[root.Identifier] = append(byRoot[root.Identifier], t)
	}
	out := make([][]tickets.Ticket, 0, len(roots))
	for _, id := range roots {
		fam := byRoot[id]
		slices.SortStableFunc(fam, func(a, b tickets.Ticket) int { return depth[a.Identifier] - depth[b.Identifier] })
		out = append(out, fam)
	}
	return out
}

// ageOut stamps missing finish times, then moves the family if all of it is due.
// It writes nothing, not even a lock file, when there is nothing to do: any
// write wakes the watcher, which runs the sweep again.
func (o *OneOffs) ageOut(dir, epic string, fam []tickets.Ticket, now time.Time) (wrote bool, err error) {
	for i, t := range fam {
		if tickets.IsTerminalStatus(t.Status) && finishTime(schema.Status(t.Status), t.DoneAt, t.CancelledAt).IsZero() {
			if err := stampFinished(&fam[i], now); err != nil {
				return wrote, err
			}
			wrote = true
		}
	}
	if !o.familyDue(dir, epic, fam, now) {
		return wrote, nil
	}
	unlock, err := ticketmove.LockEpics(filepath.Join(dir, epic))
	if err != nil {
		return wrote, err
	}
	defer unlock()

	// A fork may have joined since the listing.
	live, archived, err := tickets.LoadOneOffs(dir)
	if err != nil {
		return wrote, err
	}
	current := live
	if epic == OneOffsArchivedEpic {
		current = archived
	}
	for _, f := range families(current) {
		if f[0].Identifier != fam[0].Identifier || !o.familyDue(dir, epic, f, now) {
			continue
		}
		// Deepest first, so a ticket that stays never loses its parent.
		for _, t := range slices.Backward(f) {
			moved, err := moveAgedOut(dir, t.Path, now)
			wrote = wrote || moved
			if err != nil || !moved {
				return wrote, err
			}
		}
	}
	return wrote, nil
}

// familyDue reports whether every member may move. A tracked run keeps its
// ticket: the run's post-merging steps (retro stamp, result, follow-up) still
// read it at its address.
func (o *OneOffs) familyDue(dir, epic string, fam []tickets.Ticket, now time.Time) bool {
	for _, t := range fam {
		addr := tickets.Address{Project: tickets.ProjectName(dir), Epic: epic, ID: t.Identifier}
		if _, tracked := o.Registry.Tracked(addr.String()); tracked {
			return false
		}
		status := schema.Status(t.Status)
		if !due(status, finishTime(status, t.DoneAt, t.CancelledAt), now) {
			return false
		}
	}
	return true
}

func due(status schema.Status, finished, now time.Time) bool {
	return tickets.IsTerminalStatus(string(status)) && !finished.IsZero() && now.Sub(finished) >= oneOffAge
}

func finishTime(status schema.Status, doneAt, cancelledAt time.Time) time.Time {
	if status == schema.StatusCancelled {
		return cancelledAt
	}
	return doneAt
}

// stampFinished writes the finish time a terminal ticket lacks. A done ticket
// keeps its completed_at, so an old one does not look finished today.
func stampFinished(t *tickets.Ticket, now time.Time) error {
	return schema.UpdateTicket(t.Path, func(s *schema.Ticket) {
		switch {
		case s.Status == schema.StatusCancelled && s.CancelledAt.IsZero():
			s.CancelledAt = now.UTC()
		case s.Status == schema.StatusDone && s.DoneAt.IsZero():
			s.DoneAt = s.CompletedAt
			if s.DoneAt.IsZero() {
				s.DoneAt = now.UTC()
			}
		}
		t.DoneAt, t.CancelledAt = s.DoneAt, s.CancelledAt
	})
}

// moveAgedOut moves one ticket and its log, unchanged, into the aged-out
// folder. The source goes last, so an interrupted move is found and finished.
// moved is false, with no error, when the ticket on disk is no longer due.
func moveAgedOut(dir, path string, now time.Time) (moved bool, err error) {
	unlockProject, err := projectlock.Shared(path)
	if err != nil {
		return false, err
	}
	defer unlockProject()
	unlock, err := schema.LockTicket(path)
	if err != nil {
		return false, err
	}
	defer unlock()

	raw, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	tk, err := schema.ParseTicketFromRaw(string(raw), path)
	if err != nil {
		return false, err
	}
	finished := finishTime(tk.Status, tk.DoneAt, tk.CancelledAt)
	if !due(tk.Status, finished, now) {
		return false, nil
	}
	month := tk.CreatedAt
	if month.IsZero() {
		month = finished
	}
	source := filepath.Base(filepath.Dir(filepath.Dir(path)))
	dst := tickets.AgedOutPath(dir, month, source, filepath.Base(path))
	srcLog, dstLog := ticketlog.LogPath(path), ticketlog.LogPath(dst)

	// Both destinations are checked before either is written: a clash changes no file.
	copied, err := sameOrAbsent(dst, raw)
	if err != nil {
		return false, err
	}
	log, err := os.ReadFile(srcLog)
	hasLog := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	if hasLog {
		if _, err := sameOrAbsent(dstLog, log); err != nil {
			return false, err
		}
	} else if !copied {
		// A log with no source log is ours only after the ticket copy.
		if _, err := os.Stat(dstLog); !errors.Is(err, fs.ErrNotExist) {
			return false, errors.Join(fmt.Errorf("%s already exists", dstLog), err)
		}
	}

	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return false, err
	}
	if !copied {
		if err := fsutil.WriteFileAtomic(dst, raw); err != nil {
			return false, err
		}
	}
	if hasLog {
		if err := os.Rename(srcLog, dstLog); err != nil {
			return false, err
		}
	}
	if err := os.Remove(path); err != nil {
		return false, err
	}
	return true, nil
}

// sameOrAbsent reports whether path already holds want. Any other content is a
// clash.
func sameOrAbsent(path string, want []byte) (same bool, err error) {
	got, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !bytes.Equal(got, want) {
		return false, fmt.Errorf("%s already exists with other content", path)
	}
	return true, nil
}
