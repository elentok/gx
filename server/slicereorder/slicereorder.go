// Package slicereorder sets a new order of a Design's Slices: the `slices:` list
// and the epic blocked_by chain, under the locks that keep a Slice from
// starting meanwhile.
package slicereorder

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicwrite"
	"github.com/elentok/gx/tickets/schema"
	designslices "github.com/elentok/gx/tickets/slices"
	"github.com/elentok/gx/tickets/ticketgit"
)

// Reorderer is the reorder write and what it needs of the server.
type Reorderer struct {
	Projects *projects.Registry
	Queue    *queue.Queue
	// LockBlockers is epics.Epics.LockBlockers: it keeps a blocker click from
	// writing an older blocked_by list over this one.
	LockBlockers func() (unlock func())
	// Refresh re-reads the store and returns when that is done. Rescan is the
	// full rescan, which can write the queue, so it runs after the unlock.
	Refresh func() error
	Rescan  func()
	Kick    func()
	// ReorderHeld is a test hook, called under the locks after the checks and
	// before the first write.
	ReorderHeld func()
}

// Started reports whether a Slice has begun: its epic is archived or merged, its
// branch exists in repo ("" has none), or one of its tickets has left open.
// Every question of "can this Slice move" asks this one function.
func Started(e tickets.Epic, archived bool, repo, branch string) bool {
	if archived || !e.MergedAt.IsZero() {
		return true
	}
	if repo != "" && branch != "" && ticketgit.BranchExists(repo, branch) {
		return true
	}
	return slices.ContainsFunc(e.Tickets, func(t tickets.Ticket) bool {
		return t.Status != string(schema.StatusOpen) && t.Status != string(schema.StatusDraft)
	})
}

// refusal is a check's "no", which Order answers as a result and not an error.
type refusal struct{ res wire.QueueResult }

func (f refusal) Error() string { return f.res.Message }

func refuse(reason, msg string) error {
	return refusal{queue.Refusal(reason, msg)}
}

// Order applies req.
func (r *Reorderer) Order(req ops.SliceOrderRequest) (wire.QueueResult, error) {
	var (
		wrote bool
		err   error
	)
	func() {
		defer r.LockBlockers()()
		defer r.Queue.LockClaims()()
		wrote, err = r.orderLocked(req)
	}()
	if wrote {
		if r.Rescan != nil {
			r.Rescan()
		}
		if r.Kick != nil {
			r.Kick()
		}
	}
	var ref refusal
	if errors.As(err, &ref) {
		return ref.res, nil
	}
	return wire.QueueResult{}, err
}

// state is what the check reads, once, under the locks.
type state struct {
	project, design, dir, designPath string
	list                             []designslices.Entry
	live                             map[string]tickets.Epic
	all                              []tickets.Epic
	archived                         map[string]bool
	started                          []bool
}

// orderLocked reports whether it wrote, which can be true beside an error.
func (r *Reorderer) orderLocked(req ops.SliceOrderRequest) (bool, error) {
	st, err := r.read(req)
	if err != nil {
		return false, err
	}
	old := make([]string, len(st.list))
	for i, e := range st.list {
		old[i] = e.Epic
	}
	if err := st.judge(old, req.Epics); err != nil {
		return false, err
	}
	if slices.Equal(old, req.Epics) {
		return false, nil
	}
	if err := r.judgeLinks(st, req.Epics); err != nil {
		return false, err
	}
	if r.ReorderHeld != nil {
		r.ReorderHeld()
	}
	if err := st.write(old, req.Epics); err != nil {
		return false, err
	}
	// Under the lock, so a queue add that waited sees the new order.
	return true, r.Refresh()
}

func (r *Reorderer) read(req ops.SliceOrderRequest) (*state, error) {
	st := &state{}
	var ok bool
	st.project, st.design, ok = tickets.ParseEpicAddress(req.Design)
	if !ok {
		return nil, refuse(wire.ReasonInvalidAddress, req.Design+" is not an epic address (want project:epic)")
	}
	dir, err := r.Projects.Dir(st.project)
	if err != nil {
		return nil, refuse(tickets.CodeUnknownProject, "no project "+st.project)
	}
	// A project with no repo has no branches.
	_, repo, _ := r.Projects.Of(st.project)
	st.dir = dir
	st.designPath = filepath.Join(dir, st.design)
	if _, err := os.Stat(st.designPath); err != nil {
		if _, aerr := os.Stat(filepath.Join(tickets.ArchiveDir(dir), st.design)); aerr == nil {
			return nil, refuse(ops.ReasonSliceReorderDesign, req.Design+" is archived")
		}
		return nil, refuse(tickets.CodeUnknownEpic, "no epic "+req.Design)
	}
	st.list = tickets.LoadEpicTicketMD(st.designPath).Slices
	if len(st.list) < 2 {
		return nil, refuse(ops.ReasonSliceReorderDesign, req.Design+" lists fewer than 2 Slices")
	}
	all, err := tickets.LoadResolved(st.project, dir)
	if err != nil {
		return nil, err
	}
	archived, err := tickets.ArchivedEpicNames(dir)
	if err != nil {
		return nil, err
	}
	st.all, st.archived = all, archived
	st.live = map[string]tickets.Epic{}
	for _, e := range all {
		st.live[e.Name] = e
	}
	for _, entry := range st.list {
		e, live := st.live[entry.Epic]
		switch {
		case live && e.Status == string(schema.StatusDraft):
			return nil, refuse(ops.ReasonSliceReorderDesign, req.Design+" is not published yet: "+entry.Epic+" is a draft")
		case !live && !archived[entry.Epic]:
			return nil, refuse(ops.ReasonSliceReorderDesign, req.Design+" is not published yet: "+entry.Epic+" is missing")
		}
		st.started = append(st.started, Started(e, !live, repo, entry.Branch))
	}
	return st, nil
}

// Movable says, per Slice, whether it may move up or down. The first Slice, the
// started ones and everything before the last started one keep their place; up
// also needs a free Slice above it, and down needs a Slice below. The reorder
// check and the Slice row's arrows both ask this one function.
func Movable(started []bool) (up, down []bool) {
	up, down = make([]bool, len(started)), make([]bool, len(started))
	last := -1
	for i, v := range started {
		if v {
			last = i
		}
	}
	for i := 1; i < len(started); i++ {
		if i <= last {
			continue
		}
		up[i] = i-1 > last && i >= 2
		down[i] = i < len(started)-1
	}
	return up, down
}

// judge refuses an order that is not a permutation of the list, or that moves
// the first Slice, a started one, or any Slice past a started one.
func (st *state) judge(old, next []string) error {
	if len(next) != len(old) || !sameSet(old, next) {
		return refuse(ops.ReasonSliceReorderSet, st.project+":"+st.design+" lists "+strings.Join(old, ", ")+"; the order must hold each of them exactly once")
	}
	last := -1
	for i, v := range st.started {
		if v {
			last = i
		}
	}
	up, down := Movable(st.started)
	for i := range old {
		if old[i] == next[i] {
			continue
		}
		switch {
		case i == 0:
			return refuse(ops.ReasonSliceReorderPlace, old[0]+" is the first Slice and keeps its place")
		case !up[i] && !down[i]:
			named := old[last]
			if st.started[i] {
				named = old[i]
			}
			return refuse(ops.ReasonSliceReorderPlace, named+" has started, so it and the Slices before it keep their place")
		}
	}
	return nil
}

func sameSet(a, b []string) bool {
	x, y := slices.Clone(a), slices.Clone(b)
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(x, y)
}

// write rewrites the list, then each Slice's blocked_by. A failure puts every
// earlier write back.
func (st *state) write(old, next []string) error {
	var undo []func()
	rollback := func() {
		for _, f := range slices.Backward(undo) {
			f()
		}
	}
	if err := designslices.Reorder(st.designPath, next); err != nil {
		return err
	}
	undo = append(undo, func() { _ = designslices.Reorder(st.designPath, old) })
	listed := map[string]bool{}
	for _, e := range next {
		listed[e] = true
	}
	for i, epic := range next {
		e, live := st.live[epic]
		if !live {
			continue // archived: it has started and is left alone
		}
		want := chain(st.project, e.BlockedBy, listed, prev(next, i))
		if slices.Equal(want, e.BlockedBy) {
			continue
		}
		path := filepath.Join(e.Path, "ticket.md")
		before := slices.Clone(e.BlockedBy)
		if before == nil {
			before = []string{}
		}
		if err := epicwrite.UpdateEpicFields(path, epicwrite.EpicUpdate{BlockedBy: &want}); err != nil {
			rollback()
			return err
		}
		undo = append(undo, func() { _ = epicwrite.UpdateEpicFields(path, epicwrite.EpicUpdate{BlockedBy: &before}) })
	}
	return nil
}

func prev(order []string, i int) string {
	if i == 0 {
		return ""
	}
	return order[i-1]
}

// chain is refs with the blockers between the Design's Slices replaced by the
// one before: every other ref stays where it is. A ref that already is that
// one blocker is kept as written.
func chain(project string, refs []string, listed map[string]bool, before string) []string {
	isSlice := func(ref string) (string, bool) {
		p, e, ok := tickets.BlockedByEpicRef(project, ref)
		return e, ok && p == project && listed[e]
	}
	var between []string
	for _, ref := range refs {
		if e, ok := isSlice(ref); ok {
			between = append(between, e)
		}
	}
	if (before == "" && len(between) == 0) || (before != "" && len(between) == 1 && between[0] == before) {
		return refs
	}
	out := []string{}
	for _, ref := range refs {
		if _, ok := isSlice(ref); !ok {
			out = append(out, ref)
		}
	}
	if before != "" {
		out = append(out, before)
	}
	return out
}

// Routes lists POST /v1/epics/slices-order. The getter is called per request.
func Routes(get func() *Reorderer) []wire.Route {
	return []wire.Route{{Pattern: "POST /v1/epics/slices-order", Web: wire.WebWrite, Handler: func(w http.ResponseWriter, r *http.Request) {
		var req ops.SliceOrderRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		res, err := get().Order(req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		wire.WriteJSON(w, res)
	}}}
}
