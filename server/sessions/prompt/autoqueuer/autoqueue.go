package autoqueuer

import (
	"fmt"
	"slices"
	"strings"

	"github.com/elentok/gx/ralphloop"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	sliceslist "github.com/elentok/gx/tickets/slices"
)

// EpicQueue is the part of the Queue the auto-queue code uses: the Epic
// page's Queue button operation, and the queued check.
type EpicQueue interface {
	Add(wire.QueueRequest) (wire.QueueResult, error)
	RootQueued(queue.RootRef) bool
}

// sliceState is what the readiness rules read about one Slice's epic.
type sliceState struct {
	epic   tickets.Epic
	queued bool
	ran    bool
}

// epicState is what the readiness rules read about a map and its Slices.
type epicState struct {
	step   tickets.DesignStep
	held   bool
	slices []sliceState
}

// notReady returns the first failing condition as text, or "" when the map is
// ready to be queued. Slices are checked in list order.
func (s epicState) notReady() string {
	switch {
	case s.step != tickets.StepBranch:
		return fmt.Sprintf("the design is at %q, not at the Branch step", string(s.step))
	case s.held:
		return "the design is held"
	}
	for _, sl := range s.slices {
		e := sl.epic
		switch {
		case e.Status == string(schema.StatusDraft):
			return e.Name + " is a draft"
		case e.QueueRefusal() == tickets.QueueRefusalFollowUps:
			return e.Name + " is a follow-ups epic"
		case e.QueueRefusal() == tickets.QueueRefusalNotOpen:
			return e.Name + " is not open"
		case sl.queued:
			return e.Name + " is already queued"
		case sl.ran:
			return e.Name + " has already run"
		}
	}
	return ""
}

// queueOrder is the order the Slices queue in: repeatedly the first Slice in
// list order whose in-list blockers are all taken. Slices left over wait on a
// cycle or behind one; cycle is the ones on a cycle, in list order. A ref that
// names no Slice is ignored, and a ref may be a bare name or `project:epic`.
func queueOrder(project string, list []tickets.Epic) (order, cycle []string) {
	blockers := make([][]int, len(list))
	for i, e := range list {
		for _, ref := range e.BlockedBy {
			proj, name, hasProj := strings.Cut(ref, ":")
			if !hasProj {
				name = ref
			} else if proj != project {
				continue
			}
			if j := slices.IndexFunc(list, func(o tickets.Epic) bool { return o.Name == name }); j >= 0 {
				blockers[i] = append(blockers[i], j)
			}
		}
	}
	taken := make([]bool, len(list))
	for len(order) < len(list) {
		next := -1
		for i := range list {
			if !taken[i] && !slices.ContainsFunc(blockers[i], func(j int) bool { return !taken[j] }) {
				next = i
				break
			}
		}
		if next < 0 {
			break
		}
		taken[next] = true
		order = append(order, list[next].Name)
	}
	onCycle := func(start int) bool {
		seen := map[int]bool{}
		stack := slices.Clone(blockers[start])
		for len(stack) > 0 {
			n := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if n == start {
				return true
			}
			if !seen[n] {
				seen[n] = true
				stack = append(stack, blockers[n]...)
			}
		}
		return false
	}
	for i, e := range list {
		if !taken[i] && onCycle(i) {
			cycle = append(cycle, e.Name)
		}
	}
	return order, cycle
}

// slicesOf is the epic name of each Slice of the Design.
func slicesOf(m tickets.Epic) []string {
	return sliceslist.EpicsOf(m.Name, m.Slices, m.Planned)
}

// autoQueuePlan decides whether the Design map `project:mapName` may be
// auto-queued. When ready, reason is "" and order is the Slices in queue order.
func (q *AutoQueuer) autoQueuePlan(project, mapName string) (reason string, order []string, err error) {
	epics, err := q.projects.Epics(project)
	if err != nil {
		return "", nil, err
	}
	mapIdx := slices.IndexFunc(epics, func(e tickets.Epic) bool { return e.Name == mapName })
	if mapIdx < 0 {
		return "", nil, fmt.Errorf("no map %s:%s", project, mapName)
	}
	s := epicState{step: tickets.DesignStep(epics[mapIdx].DesignStep)}
	dir, dirErr := q.projects.Dir(project)
	var list []tickets.Epic
	for _, name := range slicesOf(epics[mapIdx]) {
		i := slices.IndexFunc(epics, func(e tickets.Epic) bool { return e.Name == name })
		if i < 0 {
			return "there is no " + name + " epic", nil, nil
		}
		list = append(list, epics[i])
		s.slices = append(s.slices, sliceState{
			epic:   epics[i],
			queued: q.queue != nil && q.queue.RootQueued(queue.RootRef{Project: project, Epic: name}),
		})
	}
	s.held = q.held != nil && q.held(project+":"+mapName)
	if dirErr != nil {
		return "", nil, dirErr
	}
	for i := range s.slices {
		s.slices[i].ran = ralphloop.EpicHasRun(dir, s.slices[i].epic.Name)
	}
	if reason := s.notReady(); reason != "" {
		return reason, nil, nil
	}
	// The queue takes Slices first to last, so the order is the list's; the
	// blockers only decide whether a cycle makes the Design unready.
	if _, cycle := queueOrder(project, list); len(cycle) > 0 {
		return "blocked_by cycle among the Slices: " + strings.Join(cycle, ", "), nil, nil
	}
	order = make([]string, len(list))
	for i, e := range list {
		order[i] = e.Name
	}
	return "", order, nil
}

// AutoQueueNotReady decides whether the Design map `project:mapName` may be
// auto-queued. It returns "" when ready, else the failing condition.
func (q *AutoQueuer) AutoQueueNotReady(project, mapName string) (string, error) {
	reason, _, err := q.autoQueuePlan(project, mapName)
	return reason, err
}

// QueueEpic queues `project:epic` through the Queue's Add, as the Epic page's
// Queue button does. A refusal comes back in the result.
func (q *AutoQueuer) QueueEpic(project, epic string) (wire.QueueResult, error) {
	if q.queue == nil {
		return wire.QueueResult{}, fmt.Errorf("no queue")
	}
	return q.queue.Add(wire.QueueRequest{Address: project + ":" + epic})
}

// NewestDesignSession finds the session whose auto-queue switch counts for a
// map: the newest live Design session, else the newest exited one. It mirrors
// designSession in webui/src/design/view.ts.
func (q *AutoQueuer) NewestDesignSession(project, mapName string) (wire.SessionInfo, bool, error) {
	metas, err := q.sessions.ListSessionMetas()
	if err != nil {
		return wire.SessionInfo{}, false, err
	}
	var live, exited []wire.SessionInfo
	for _, m := range metas {
		epic, _, _ := strings.Cut(m.Ticket, "/")
		if !m.IsDesign() || epic != project+":"+mapName {
			continue
		}
		if info := m.Info(); info.Status.State == wire.SessionExited {
			exited = append(exited, info)
		} else {
			live = append(live, info)
		}
	}
	if len(live) > 0 {
		return slices.MaxFunc(live, func(a, b wire.SessionInfo) int { return a.RunStartedAt.Compare(b.RunStartedAt) }), true, nil
	}
	if len(exited) > 0 {
		return slices.MaxFunc(exited, func(a, b wire.SessionInfo) int { return a.StatusChangedAt.Compare(b.StatusChangedAt) }), true, nil
	}
	return wire.SessionInfo{}, false, nil
}
