package tickets

import (
	"cmp"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/elentok/gx/config"
	sliceslist "github.com/elentok/gx/tickets/slices"
)

// Reason codes for a whole-epic blocked_by token that can never resolve.
const (
	CodeBlockedByOtherProject = "blocked-by-other-project"
	CodeBlockedByOwnEpic      = "blocked-by-own-epic"
	CodeBlockedByMapEpic      = "blocked-by-map-epic"
)

// ticketIDRe is a bare ticket-id token ("06", "04a"); any other bare token is
// a whole-epic address, so an all-numeric epic name needs "project:epic".
var ticketIDRe = regexp.MustCompile(`^\d+[[:alpha:]]?\d*$`)

// crossEpicRef reports whether ref can only resolve against the whole
// project: a qualified ticket ("epic/06") or a whole epic ("epic").
func crossEpicRef(ref string) bool {
	return strings.Contains(ref, "/") || !ticketIDRe.MatchString(ref)
}

// IsWholeEpicRef reports whether a blocked_by token names a whole epic.
func IsWholeEpicRef(ref string) bool {
	return !strings.Contains(ref, "/") && !ticketIDRe.MatchString(ref)
}

// EpicRelease is when a whole-epic blocker releases its dependents, from the
// project's merge-release policy and auto-ff-merge. The zero value is the
// default on-merge policy.
type EpicRelease struct {
	OnDone      bool
	AutoFFMerge bool
}

// EpicReleaseOf reads the release rule from a project.json.
func EpicReleaseOf(pf config.ProjectFile) EpicRelease {
	return EpicRelease{OnDone: pf.LandingPolicy() == config.LandingOnDone, AutoFFMerge: pf.AutoFFMergeEnabled()}
}

// stamped reports whether e carries the stamp its policy needs. Under on-done
// with auto-ff-merge, completed_at alone is not enough: a root pause stamps it
// without the branch ever merging. So does any epic with its own auto_merge.
func (r EpicRelease) stamped(e Epic) bool {
	if !r.OnDone || e.PRNumber != 0 {
		return !e.MergedAt.IsZero()
	}
	return !e.CompletedAt.IsZero() && (!r.AutoFFMerge && e.AutoMerge == nil || !e.MergedAt.IsZero())
}

// projectGraph is the project-wide view blocked_by refs resolve against: a ref
// may name a ticket in another epic of the same project ("epic/06"), or a
// whole epic ("epic"). Every ticket is identified by nodeKey (its epic plus
// its ticketKey); a whole epic by its bare name, which never holds a "/".
type projectGraph struct {
	project string
	// dir is the project folder, empty when every epic is hand-built.
	dir     string
	release EpicRelease
	slices  *sliceslist.Index
	tickets map[string]Ticket
	epics   map[string]Epic
	// archived holds the names of epics moved to .archive. An archived epic is
	// done and merged, so a ref to it is satisfied; a live epic of the same
	// name wins.
	archived map[string]bool
	// children maps a node to its fork children (the reverse of Ticket.Parent).
	children map[string][]string
	// wait maps each node to the nodes it must wait on (see buildWait).
	wait map[string][]string
}

func nodeKey(epic string, t Ticket) string { return epic + "/" + ticketKey(t) }

func isEpicKey(key string) bool { return !strings.Contains(key, "/") }

// newProjectGraph indexes epics (all of one project, named project; the name
// only decides which qualified refs are "this project's"). archived is the
// project's ArchivedEpicNames, or nil when the caller has no project dir.
func newProjectGraph(project string, epics []Epic, archived map[string]bool) *projectGraph {
	g := &projectGraph{
		project:  project,
		archived: archived,
		slices:   SliceIndex(epics, nil),
		tickets:  map[string]Ticket{},
		epics:    map[string]Epic{},
		children: map[string][]string{},
		wait:     map[string][]string{},
	}
	for _, e := range epics {
		g.epics[e.Name] = e
		g.dir = cmp.Or(g.dir, e.projectDir())
		for _, t := range e.Tickets {
			g.tickets[nodeKey(e.Name, t)] = t
		}
	}
	for _, e := range epics {
		for _, t := range e.Tickets {
			if t.Parent == nil {
				continue
			}
			if parent, err := g.resolve(e.Name, *t.Parent); err == nil {
				g.children[parent] = append(g.children[parent], nodeKey(e.Name, t))
			}
		}
	}
	g.buildWait(epics)
	return g
}

// resolve returns the node ref names, relative to the epic it is written in. A
// bare ref names a ticket in that epic; "epic/06" (optionally "project:epic/06"
// for this project) names one in another.
func (g *projectGraph) resolve(epic, ref string) (string, error) {
	target, token := epic, ref
	if strings.Contains(ref, "/") {
		a, err := ParseAddress(ref, AddressContext{Project: g.project})
		if err != nil {
			return "", fmt.Errorf("%q is malformed (want 06 or epic/06)", ref)
		}
		if a.Project != g.project {
			return "", fmt.Errorf("%q names another project (cross-project blocking not supported)", ref)
		}
		target, token = a.Epic, a.ID
	}
	num, letters := splitBlockedByToken(token)
	key := target + "/" + siblingKey(num, letters)
	if _, ok := g.tickets[key]; !ok {
		if moved, ok := g.archivedOriginal(Address{Project: g.project, Epic: target, ID: token}); ok {
			return moved, nil
		}
		if g.isArchived(target) {
			return key, nil
		}
		// Indexed under the key the ref names, so every reader of the node sees
		// a finished ticket. It joins no epic's Tickets.
		if aged, ok := agedOutBlocker(g.dir, target, token); ok {
			g.tickets[key] = aged.Ticket
			return key, nil
		}
		where := "this epic"
		if target != epic {
			where = fmt.Sprintf("epic %q", target)
		}
		return "", fmt.Errorf("%q names no ticket in %s", ref, where)
	}
	return key, nil
}

// isArchived reports whether name is an archived epic with no live twin.
func (g *projectGraph) isArchived(name string) bool {
	_, live := g.epics[name]
	return g.archived[name] && !live
}

// archivedFrom is the tickets of the archive epic first created under addr.
func archivedFrom(archive Epic, addr Address) []Ticket {
	return slices.DeleteFunc(slices.Clone(archive.Tickets), func(t Ticket) bool { return !IsOriginal(t, addr) })
}

// archivedOriginal is the node key of the archived one-off that was moved from
// addr, so a blocker naming the old address keeps working. Ambiguous or no
// match is not found.
func (g *projectGraph) archivedOriginal(addr Address) (string, bool) {
	archive, ok := g.epics[ArchivedOneOffsEpic]
	if !ok {
		return "", false
	}
	if found := archivedFrom(archive, addr); len(found) == 1 {
		return nodeKey(ArchivedOneOffsEpic, found[0]), true
	}
	return "", false
}

// BlockedByEpicRef parses a blocked_by token that names a whole epic ("epic"
// or "project:epic"). A bare name belongs to defaultProject. ok is false for a
// ticket reference.
func BlockedByEpicRef(defaultProject, ref string) (project, epic string, ok bool) {
	if strings.Contains(ref, "/") || ticketIDRe.MatchString(ref) {
		return "", "", false
	}
	if p, e, isAddr := ParseEpicAddress(ref); isAddr {
		return p, e, true
	}
	return defaultProject, ref, true
}

// resolveBlocker is resolve widened to blocked_by's whole-epic tokens: a
// token that is not in ticket-id form names an epic ("epic" or
// "project:epic"), keyed by its bare name.
func (g *projectGraph) resolveBlocker(epic, ref string) (string, error) {
	project, name, isEpic := BlockedByEpicRef(g.project, ref)
	if !isEpic {
		return g.resolve(epic, ref)
	}
	switch target, ok := g.epics[name]; {
	case project == g.project && g.isArchived(name):
		return name, nil
	case project != g.project:
		return "", &AddressError{CodeBlockedByOtherProject, fmt.Sprintf("%q names another project (cross-project blocking not supported)", ref)}
	case name == epic:
		return "", &AddressError{CodeBlockedByOwnEpic, fmt.Sprintf("%q names this ticket's own epic", ref)}
	case !ok:
		return "", &AddressError{CodeUnknownEpic, fmt.Sprintf("%q names no epic in this project", ref)}
	case target.IsMap:
		return "", &AddressError{CodeBlockedByMapEpic, fmt.Sprintf("%q names a map epic, which never merges", ref)}
	}
	return name, nil
}

// expand is the ticket nodes a blocker key stands for: a whole epic's every
// ticket, or a ticket's fork subtree.
func (g *projectGraph) expand(key string) []string {
	if !isEpicKey(key) {
		return g.subtree(key)
	}
	var keys []string
	for _, t := range g.epics[key].Tickets {
		keys = append(keys, nodeKey(key, t))
	}
	return keys
}

// waitTargets is what waiting on blocker means in the wait graph: its expanded
// tickets and, for a whole epic, the epic's own node, which waits on that
// epic's blocked_by. The node is what makes an empty epic part of a cycle.
func (g *projectGraph) waitTargets(blocker string) []string {
	targets := g.expand(blocker)
	if isEpicKey(blocker) {
		targets = append(targets, blocker)
	}
	return targets
}

// buildWait fills g.wait. A ref to Y makes t wait on Y and on Y's whole fork
// subtree (see Blocking), and every fork child waits on its parent (see
// ParentDone), so the wait graph is: blocked_by edges expanded over the named
// ticket's subtree (or a whole epic's tickets), plus child→parent edges. That
// is what makes A↔B, a ticket blocked by its own ancestor, and one blocked by
// its own descendant all deadlocks. An epic's own blocked_by hangs off its
// epic node, which every ticket of the epic waits on. Unresolvable refs are
// skipped; checkBlockedBy and epicBlockedByErrors report those.
func (g *projectGraph) buildWait(epics []Epic) {
	for _, e := range epics {
		for _, ref := range e.BlockedBy {
			if blocker, err := g.resolveBlocker(e.Name, ref); err == nil && IsWholeEpicRef(ref) {
				g.wait[e.Name] = append(g.wait[e.Name], g.waitTargets(blocker)...)
			}
		}
		for _, t := range e.Tickets {
			key := nodeKey(e.Name, t)
			if len(g.wait[e.Name]) > 0 {
				g.wait[key] = append(g.wait[key], e.Name)
			}
			if t.Parent != nil {
				if parent, err := g.resolve(e.Name, *t.Parent); err == nil {
					g.wait[key] = append(g.wait[key], parent)
				}
			}
			for _, ref := range t.BlockedBy {
				if crossEpicRef(ref) {
					continue
				}
				if blocker, err := g.resolveBlocker(e.Name, ref); err == nil {
					g.wait[key] = append(g.wait[key], g.waitTargets(blocker)...)
				}
			}
		}
	}
}

// checkBlockedBy is the one verdict on t's literal blocked_by refs, reporting
// every bad ref at once.
func (g *projectGraph) checkBlockedBy(epic string, t Ticket) []error {
	var errs []error
	for _, ref := range t.BlockedBy {
		if crossEpicRef(ref) {
			// A finished ticket keeps its old cross-epic ref unchecked.
			if t.IsTerminal() {
				continue
			}
			if err := g.crossEpicRefusal(epic, ref, "a ticket may only be blocked by tickets in its own epic"); err != nil {
				errs = append(errs, fmt.Errorf("ticket %s: blocked_by %w", t.DisplayNumber(), err))
				continue
			}
		}
		if _, err := g.resolveBlocker(epic, ref); err != nil {
			errs = append(errs, fmt.Errorf("ticket %s: blocked_by %w", t.DisplayNumber(), err))
		}
	}
	return errs
}

// WaitChains returns a predicate over e's tickets: one of the two waits on the
// other, directly or transitively, through blocked_by or the fork edge.
func (e Epic) WaitChains() func(a, b Ticket) bool {
	g := newProjectGraph(ProjectName(filepath.Dir(e.Path)), []Epic{e}, nil)
	waits := func(from, to string) bool {
		queue := []string{from}
		seen := map[string]bool{from: true}
		for i := 0; i < len(queue); i++ {
			for _, next := range g.wait[queue[i]] {
				if next == to {
					return true
				}
				if !seen[next] {
					seen[next] = true
					queue = append(queue, next)
				}
			}
		}
		return false
	}
	return func(a, b Ticket) bool {
		ka, kb := nodeKey(e.Name, a), nodeKey(e.Name, b)
		return waits(ka, kb) || waits(kb, ka)
	}
}

// refEpic is the project (empty for a bare ref) and epic a qualified or
// whole-epic blocked_by ref names.
func refEpic(ref string) (project, epic string, ok bool) {
	if p, e, isEpic := BlockedByEpicRef("", ref); isEpic {
		return p, e, true
	}
	if a, err := ParseAddress(ref, AddressContext{}); err == nil && strings.Contains(ref, "/") {
		return a.Project, a.Epic, true
	}
	return "", "", false
}

// crossEpicRefusal is the error for a ref that names another epic of this
// project, or nil when ref is not one (own epic, malformed: resolveBlocker
// judges those). A ref naming another project keeps its own message.
func (g *projectGraph) crossEpicRefusal(epic, ref, rule string) error {
	project, other, ok := refEpic(ref)
	switch {
	case !ok:
		return nil
	case project != "" && project != g.project:
		return fmt.Errorf("%q names another project (cross-project blocking not supported)", ref)
	case other == epic:
		return nil
	}
	return fmt.Errorf("%q: %s; to wait on %s, run `gx tickets epic set %s --blocked-by %s`", ref, rule, other, epic, other)
}

// cycleErrors reports each of t's blocked_by refs that closes a wait cycle,
// naming every ticket on the chain.
func (g *projectGraph) cycleErrors(epic string, t Ticket) []error {
	self := nodeKey(epic, t)
	var errs []error
	for _, ref := range t.BlockedBy {
		blocker, err := g.resolveBlocker(epic, ref)
		if err != nil {
			continue
		}
		if chain := g.cycleThrough(self, blocker); chain != nil {
			errs = append(errs, fmt.Errorf("ticket %s: blocked_by %q closes a cycle: %s",
				t.DisplayNumber(), ref, g.renderChain(chain, epic)))
		}
	}
	return errs
}

// epicBlockedByErrors is the one verdict on epic e's own blocked_by: each ref
// must resolve as a ticket's would, name another epic's work, and close no
// wait cycle.
func (g *projectGraph) epicBlockedByErrors(e Epic) []error {
	var errs []error
	for _, ref := range e.BlockedBy {
		errs = append(errs, g.epicBlockedByRefErrors(e, ref)...)
	}
	return errs
}

// BlockedByCycleError is an epic blocker that closes a wait cycle. Blocker is
// the bare epic name and Chain the wait chain as rendered in the message.
type BlockedByCycleError struct {
	Epic, Blocker string
	Chain         []string
	ref           string
}

func (e *BlockedByCycleError) Error() string {
	return fmt.Sprintf("epic %s: blocked_by %q closes a cycle: %s", e.Epic, e.ref, strings.Join(e.Chain, " → "))
}

// epicBlockedByRefErrors is epicBlockedByErrors for the one ref of e.
func (g *projectGraph) epicBlockedByRefErrors(e Epic, ref string) []error {
	var blocker string
	var err error
	if _, _, isEpic := BlockedByEpicRef(g.project, ref); isEpic {
		blocker, err = g.resolveBlocker(e.Name, ref)
	} else if err = g.crossEpicRefusal(e.Name, ref, "an epic may only be blocked by whole epics"); err == nil {
		err = fmt.Errorf("%q names a ticket of this epic", ref)
	}
	if err != nil {
		return []error{fmt.Errorf("epic %s: blocked_by %w", e.Name, err)}
	}
	if chain := g.cycleThrough(e.Name, blocker); chain != nil {
		return []error{&BlockedByCycleError{Epic: e.Name, Blocker: blocker, Chain: g.chainNames(chain, e.Name), ref: ref}}
	}
	return nil
}

// cycleThrough returns the wait chain from self through blocker back to self,
// or nil when waiting on blocker closes no cycle.
func (g *projectGraph) cycleThrough(self, blocker string) []string {
	for _, target := range g.waitTargets(blocker) {
		back := shortestPath(g.wait, target, self)
		if back == nil {
			continue
		}
		chain := []string{self, blocker}
		if isEpicKey(blocker) && target != blocker {
			chain = append(chain, target)
		}
		return append(chain, back...)
	}
	return nil
}

// subtree is root followed by every fork descendant.
func (g *projectGraph) subtree(root string) []string {
	keys := []string{root}
	seen := map[string]bool{root: true}
	for i := 0; i < len(keys); i++ {
		for _, child := range g.children[keys[i]] {
			if !seen[child] {
				seen[child] = true
				keys = append(keys, child)
			}
		}
	}
	return keys
}

// blocking reports whether the ticket at key, or any of its fork descendants,
// is not yet terminal (the project-wide form of Epic.Blocking). A whole epic
// blocks until every ticket in it is terminal and it carries the stamp
// g.release needs, so an empty epic blocks until stamped and a ticket added
// to a finished epic blocks again.
func (g *projectGraph) blocking(key string) bool {
	if g.isArchived(key) {
		return false
	}
	for _, k := range g.expand(key) {
		if !g.tickets[k].IsTerminal() {
			return true
		}
	}
	return isEpicKey(key) && !g.release.stamped(g.epics[key])
}

// renderChain names tickets of `epic` by number, others as "epic/number" and
// whole epics by name.
func (g *projectGraph) renderChain(chain []string, epic string) string {
	return strings.Join(g.chainNames(chain, epic), " → ")
}

func (g *projectGraph) chainNames(chain []string, epic string) []string {
	names := make([]string, len(chain))
	for i, key := range chain {
		if isEpicKey(key) {
			names[i] = key
			continue
		}
		names[i] = g.tickets[key].DisplayNumber()
		if !strings.HasPrefix(key, epic+"/") {
			names[i] = key[:strings.Index(key, "/")] + "/" + names[i]
		}
	}
	return names
}

// shortestPath returns the keys from `from` to `to` inclusive of `to` but, when
// from == to, just [to]; nil when `to` is unreachable.
func shortestPath(graph map[string][]string, from, to string) []string {
	if from == to {
		return []string{to}
	}
	prev := map[string]string{from: ""}
	queue := []string{from}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, next := range graph[cur] {
			if _, seen := prev[next]; seen {
				continue
			}
			prev[next] = cur
			if next == to {
				var path []string
				for k := to; k != ""; k = prev[k] {
					path = append([]string{k}, path...)
				}
				return path[1:]
			}
			queue = append(queue, next)
		}
	}
	return nil
}
