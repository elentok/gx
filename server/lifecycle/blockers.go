package lifecycle

import (
	"cmp"
	"net/http"
	"slices"
	"strings"

	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
)

// Blockers lists the work a shutdown would wait for: the launches in flight,
// mock checks among them, and the merges. It reads memory only, so the web may
// poll it.
func Blockers(registry *runs.Registry, guards *runs.Guards) []ops.RestartBlocker {
	out := []ops.RestartBlocker{}
	for _, t := range registry.List() {
		// A login wait can last hours and does no work.
		if t.State != runs.Launching || t.LoginWaiting() {
			continue
		}
		kind := ops.RestartBlockerKindAgentStarting
		if t.LaunchStep == runs.StepCheckingMocks {
			kind = ops.RestartBlockerKindMockCheck
		}
		out = append(out, ops.RestartBlocker{Kind: kind, Label: t.Address})
	}
	// A settling iteration is in Merges, a root merging into its trunk is in
	// TrunkMerges; one root may be in both.
	merging := append(guards.Merges.Labels(), guards.TrunkMerges.List()...)
	slices.Sort(merging)
	for _, root := range slices.Compact(merging) {
		out = append(out, ops.RestartBlocker{Kind: ops.RestartBlockerKindMerge, Label: root})
	}
	slices.SortFunc(out, func(a, b ops.RestartBlocker) int {
		return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Label, b.Label))
	})
	return out
}

// ServeBlockers handles GET /v1/restart/blockers.
func (rs *Restarter) ServeBlockers(w http.ResponseWriter, _ *http.Request) {
	wire.WriteJSON(w, ops.RestartBlockers{Blockers: rs.blockers()})
}

// blockedMessage names each blocker, for a refused restart.
func blockedMessage(blockers []ops.RestartBlocker) string {
	names := make([]string, len(blockers))
	for i, b := range blockers {
		names[i] = b.String()
	}
	return "restart is off while this work is running: " + strings.Join(names, ", ")
}
