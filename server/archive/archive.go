// Package archive moves finished loop epics into the project's .archive
// folder: it stops their live Sessions, clears the hold, stores the workspace
// in the frontmatter and re-keys the Sessions to the archive key.
package archive

import (
	"cmp"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/elentok/gx/cleanupscan"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/server/broker"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/server/workspaces"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/archivekey"
	"github.com/elentok/gx/tickets/epicstamp"
	"github.com/elentok/gx/tickets/oneoff"
	"github.com/elentok/gx/tickets/slicelookup"
	sliceslist "github.com/elentok/gx/tickets/slices"
	"github.com/elentok/gx/tickets/ticketgit"
)

// DesignNotFinishedText is the refusal of a Design before its design step is done.
const DesignNotFinishedText = "a Design archives once its design step is done or its work is merged"

// Deps is what Archive reads from the Server. The embedded Directory is the
// one the workspace store uses, so Hold and Archive share one stop path.
type Deps struct {
	workspaces.Directory
	TicketStore string
	Events      *broker.Broker
	// Workspace names the workspace a key is in; Unhold clears its hold mark.
	Workspace func(key string) string
	Unhold    func(key string) error
	ClearStar func(key string) error
	// SetMember puts a key in a workspace (an unknown one is an error); Remove
	// returns it to Default.
	SetMember func(key, workspace string) error
	Remove    func(key string) error
	// CleanupDesign removes a Design's worktree and branch when it allows it.
	CleanupDesign func(project, epic string)
	// Log receives the phase timings; nil uses slog's default.
	Log *slog.Logger
	// RekeySession rewrites a Session's ticket and fix_of through rekey.
	RekeySession func(id string, rekey func(ticket, fixOf string) (string, string)) error
	// RekeyComments moves the Comment keys of epic address from to `to`.
	RekeyComments func(project, from, to string) error
	// Tracked reports whether the run registry still tracks a ticket's run.
	Tracked func(address string) bool
}

// Archive runs the archive writes.
type Archive struct {
	d Deps
	// mu allows one archive at a time, so two clashes cannot take the same
	// suffix. Lock order: mu first, the worktree lock second, as a finish inside
	// BetweenArchives takes it. So nothing that holds the worktree lock may
	// take mu.
	mu sync.Mutex
}

// timed logs how long one phase of an archive took, to find a slow step.
func (a *Archive) timed(target, phase string) func() {
	start := time.Now()
	return func() {
		slog.Info("archive phase", "target", target, "phase", phase, "ms", time.Since(start).Milliseconds())
	}
}

// New builds Archive.
func New(d Deps) *Archive { return &Archive{d: d} }

// BetweenArchives runs fn while no archive or unarchive runs. A finish writes
// its status and stamps inside it, so an archive never sees one without the
// other. fn must not call back into Archive.
func (a *Archive) BetweenArchives(fn func() error) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return fn()
}

// Epics archives each target on its own, in order. A refusal is a result and
// blocks no other target.
func (a *Archive) Epics(req wire.ArchiveRequest) (wire.TargetsResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	res := wire.TargetsResult{Results: make([]wire.TargetResult, 0, len(req.Targets))}
	for _, target := range req.Targets {
		done := a.timed(target, "total (dry="+strconv.FormatBool(req.DryRun)+")")
		r, err := a.one(target, req.Yes, req.DryRun)
		done()
		if err != nil {
			return wire.TargetsResult{}, err
		}
		res.Results = append(res.Results, r)
	}
	return res, nil
}

// EpicCheck is what archiving one epic would do.
type EpicCheck struct {
	// Result is what a dry run of Epics answers for the epic.
	Result wire.TargetResult
	// RetroAddress is the Retro that refuses the epic, else "".
	RetroAddress string
	// OnTrunk says whether the work is on trunk. It is false when a rule other
	// than the Retro refused, as the merge was then not read.
	OnTrunk bool
	// Live are the Sessions archiving would stop, also when it refuses.
	Live []string

	// What the write needs.
	project, epic, dir string
	halves             []half
	names              []string
	noRepo             bool
}

// DryRun says what archiving project:epic would do, and writes nothing, so it
// takes no lock and may run under the worktree lock. row is what Row answered
// for the epic, or nil to have it read here.
func (a *Archive) DryRun(project, epic string, row []string) (EpicCheck, error) {
	target := project + ":" + epic
	defer a.timed(target, "total (dry=true)")()
	return a.check(target, row)
}

// Cleanup maps the one-epic alias onto the same code.
func (a *Archive) Cleanup(project, epic string, yes bool) (ops.CleanupWriteResult, error) {
	res, err := a.Epics(wire.ArchiveRequest{Targets: []string{project + ":" + epic}, Yes: yes})
	if err != nil || len(res.Results) == 0 {
		return ops.CleanupWriteResult{}, err
	}
	if r := res.Results[0]; r.Refused() {
		return ops.CleanupWriteResult{Refused: true, Reason: r.Reason, Message: r.Message}, nil
	}
	return ops.CleanupWriteResult{}, nil
}

// check runs every rule of one target and writes nothing. row is as in DryRun.
func (a *Archive) check(target string, row []string) (EpicCheck, error) {
	var c EpicCheck
	refuse := func(reason, msg string) (EpicCheck, error) {
		c.Result = wire.RefusedTarget(target, reason, msg)
		c.Live = a.liveSessions(c.halves)
		return c, nil
	}
	project, epic, ok := tickets.ParseEpicAddress(strings.TrimSpace(target))
	if !ok {
		return refuse(ops.ReasonCleanupUnknown, "not an epic address (want project:epic)")
	}
	dir, err := tickets.ProjectDirByName(a.d.TicketStore, project)
	if err != nil {
		if _, isAddr := errors.AsType[*tickets.AddressError](err); isAddr {
			return refuse(ops.ReasonCleanupUnknown, err.Error())
		}
		return c, err
	}
	pf, err := config.ReadProjectFile(dir)
	if err != nil {
		return c, err
	}
	// Read from project.json, not from a failing repo lookup: a registered repo
	// that is gone must still fail, or unmerged work would archive as landed.
	noRepo := !pf.HasRepo()
	repoOf := func() (string, error) {
		repo := ticketgit.ProjectRepoRoot(a.d.TicketStore, tickets.ProjectName(dir))
		if repo == "" {
			return "", fmt.Errorf("project %q has no repo", project)
		}
		return repo, nil
	}
	scan := func(name string) (*cleanupscan.EpicScan, error) {
		defer a.timed(target, "scan "+name)()
		if noRepo {
			return ticketScan(dir, name), nil
		}
		repo, err := repoOf()
		if err != nil {
			return nil, err
		}
		return cleanupscan.ScanEpic(a.d.TicketStore, repo, name)
	}

	c.project, c.epic, c.dir, c.noRepo = project, epic, dir, noRepo
	if row == nil {
		if c.halves, err = a.activeHalves(project, dir, epic); err != nil {
			return c, err
		}
	} else {
		for _, name := range row {
			c.halves = append(c.halves, half{epic: name, key: project + ":" + name})
		}
	}
	_, onTrunk, err := a.checkArchivable(project, dir, c.halves, scan)
	if r, ok := errors.AsType[refusal](err); ok {
		return refuse(r.reason, r.Error())
	}
	if err != nil {
		return c, err
	}
	c.OnTrunk = onTrunk
	retro, msg, err := a.retroBlock(project, dir, c.halves)
	if err != nil {
		return c, err
	}
	if msg != "" {
		c.RetroAddress = retro
		return refuse(wire.ReasonArchiveRetroUnfinished, msg)
	}
	c.names = plannedNames(tickets.ArchiveDir(dir), c.halves)
	c.Live = a.liveSessions(c.halves)
	c.Result = wire.TargetResult{Target: target, Status: wire.TargetFits, Sessions: c.Live, OnTrunk: &onTrunk,
		NewAddress: newAddress(project, epic, c.halves, c.names)}
	return c, nil
}

func (a *Archive) one(target string, yes, dryRun bool) (wire.TargetResult, error) {
	c, err := a.check(target, nil)
	if err != nil {
		return wire.TargetResult{}, err
	}
	out := c.Result
	if out.Status != wire.TargetFits || dryRun {
		return out, nil
	}
	live, halves := c.Live, c.halves
	if len(live) > 0 && !yes {
		r := wire.RefusedTarget(target, wire.ReasonNeedsYes,
			fmt.Sprintf("archiving stops the live sessions: %s; confirm to continue", strings.Join(live, ", ")))
		r.Sessions = live
		return r, nil
	}
	out.Status, out.OnTrunk = wire.TargetDone, nil
	// The Design cleanup refuses under a live Design Session, so it runs once
	// write has stopped the Sessions of every half and before the rename.
	var cleanup func()
	if len(halves) > 1 && c.OnTrunk && !c.noRepo {
		cleanup = func() { a.d.CleanupDesign(c.project, halves[0].epic) }
	}
	if err := a.write(target, c.dir, halves, c.names, cleanup); err != nil {
		return writeFailed(target, out.NewAddress, err)
	}
	return out, nil
}

// ticketScan is cleanupscan.ScanEpic for a project with no repo: a finished
// epic has no branch to lose, so it counts as on trunk. Nil when there is no
// such epic.
func ticketScan(dir, name string) *cleanupscan.EpicScan {
	if _, err := os.Stat(filepath.Join(dir, name)); err != nil || oneoff.IsOneOffsEpicName(name) {
		return nil
	}
	done := tickets.LoadEpic(dir, name).AllDone()
	return &cleanupscan.EpicScan{Name: name, AllDone: done, MergedToTrunk: done}
}

// activeHalves is resolveHalvesover the epics of dir, the project's directory.
func (a *Archive) activeHalves(project, dir, epic string) ([]half, error) {
	_, halves, err := resolveHalves(project, epic, dir,
		func(d string) bool { return a.d.DesignExists(project + ":" + d) },
		func(name string) bool { _, err := os.Stat(filepath.Join(dir, name)); return err == nil })
	return halves, err
}

// Row is the epics that archive together with project:epic, the Design first
// and then its Slices. It reads no git, so it is cheap for an open Design too.
func (a *Archive) Row(project, epic string) (epics []string, err error) {
	dir, err := tickets.ProjectDirByName(a.d.TicketStore, project)
	if err != nil {
		return nil, err
	}
	halves, err := a.activeHalves(project, dir, epic)
	if err != nil {
		return nil, err
	}
	for _, h := range halves {
		epics = append(epics, h.epic)
	}
	return epics, nil
}

func (a *Archive) liveSessions(halves []half) []string {
	var live []string
	for _, h := range halves {
		live = append(live, workspaces.LiveEpicSessions(a.d, h.key, allKinds)...)
	}
	return live
}

// RetroBlock names the Retro that stops project:epic, or the other half of its
// Design, from archiving, and says why. Both are empty when none does. It takes
// no lock.
func (a *Archive) RetroBlock(project, epic string) (address, message string, err error) {
	dir, err := tickets.ProjectDirByName(a.d.TicketStore, project)
	if err != nil {
		return "", "", err
	}
	halves, err := a.activeHalves(project, dir, epic)
	if err != nil {
		return "", "", err
	}
	return a.retroBlock(project, dir, halves)
}

func (a *Archive) retroBlock(project, dir string, halves []half) (address, message string, err error) {
	oneOffs := []tickets.Epic{tickets.LoadEpic(dir, tickets.OneOffsEpic)}
	addressOf := func(t tickets.Ticket) string {
		return tickets.Address{Project: project, Epic: tickets.OneOffsEpic, ID: t.DisplayNumber()}.String()
	}
	for _, h := range halves {
		t, ok := oneoff.BlockingRetro(oneOffs, project, h.epic, func(t tickets.Ticket) bool { return a.d.Tracked(addressOf(t)) })
		if ok {
			address = addressOf(t)
			return address, fmt.Sprintf("the Retro %s of %s is not finished; wait for it or cancel it", address, h.epic), nil
		}
	}
	return "", "", nil
}

// resolveHalves maps a target, a Design or one of its Slices, onto its Design's
// row and lists the row's halves: the Design, then every Slice of its list that
// exists, in list order. root is the directory holding the epics; the caller
// says what a Design is and what exists on its side. A Slice address finds its
// Design through the Slice lists in root.
func resolveHalves(project, epic, root string, isDesign, exists func(name string) bool) (base string, halves []half, err error) {
	base = epic
	if !isDesign(epic) {
		d, ok, err := slicelookup.ListedIn(root, epic)
		if err != nil {
			return "", nil, err
		}
		if ok {
			base = d
		}
	}
	halves = []half{{epic: base, key: project + ":" + base}}
	if isDesign(base) {
		for _, e := range tickets.LoadEpicTicketMD(filepath.Join(root, base)).Slices {
			if e.Epic != "" && exists(e.Epic) {
				halves = append(halves, half{epic: e.Epic, key: project + ":" + e.Epic})
			}
		}
	}
	return base, halves, nil
}

// plannedNames is the final name of each half in dir. The Design and its first
// Slice take a free name pair together; every other Slice renames alone, and
// only when its own name is taken.
func plannedNames(dir string, halves []half) []string {
	design := halves[0].epic
	first := slices.IndexFunc(halves, func(h half) bool { return h.epic == sliceslist.FirstEpic(design) })
	names := make([]string, len(halves))
	names[0] = freeNameIn(dir, design, first > 0)
	for i := 1; i < len(halves); i++ {
		if i == first {
			names[i] = sliceslist.FirstEpic(names[0])
		} else {
			names[i] = freeNameIn(dir, halves[i].epic, false)
		}
	}
	return names
}

// renameEntries writes each changed Slice name into the Design's list, which
// lives in designPath.
func renameEntries(designPath string, halves []half, names []string) error {
	for i := 1; i < len(halves); i++ {
		if names[i] == halves[i].epic {
			continue
		}
		if err := sliceslist.Rename(designPath, halves[i].epic, names[i]); err != nil {
			return err
		}
	}
	return nil
}

// newAddress is the address of the half the person named after the rename, or
// "" when its name is kept.
func newAddress(project, target string, halves []half, names []string) string {
	i := slices.IndexFunc(halves, func(h half) bool { return h.epic == target })
	if i < 0 {
		i = 0
	}
	if names[i] == halves[i].epic {
		return ""
	}
	return project + ":" + names[i]
}

// writeFailed turns an error from write or restore into the target's result:
// a refusal, a failure after the move began, or an error for the caller.
func writeFailed(target, newAddr string, err error) (wire.TargetResult, error) {
	if r, ok := errors.AsType[refusal](err); ok {
		return wire.RefusedTarget(target, r.reason, r.Error()), nil
	}
	if f, ok := errors.AsType[failure](err); ok {
		failed := wire.FailedTarget(target, f)
		failed.NewAddress = newAddr
		return failed, nil
	}
	return wire.TargetResult{}, err
}

// checkArchivable applies the refusal rules to the row of halves[0] and returns
// its halves and whether its merge is on trunk. A refusal comes back as a refusal error.
func (a *Archive) checkArchivable(project, dir string, halves []half, scan func(string) (*cleanupscan.EpicScan, error)) ([]half, bool, error) {
	base := halves[0].epic
	queued := func(key, reason, msg string) error {
		if a.d.RootQueued(key) {
			return refusal{reason, errors.New(msg)}
		}
		return nil
	}
	if !a.d.DesignExists(halves[0].key) {
		if err := queued(halves[0].key, ops.ReasonCleanupQueued, "the epic is queued"); err != nil {
			return nil, false, err
		}
		row, err := scan(base)
		if err != nil {
			return nil, false, err
		}
		switch {
		case row == nil:
			return nil, false, refusal{ops.ReasonCleanupUnknown, errors.New("no such epic")}
		case !row.AllDone:
			return nil, false, refusal{ops.ReasonCleanupNotDone, errors.New("the epic has tickets that are not done")}
		}
		return halves, row.MergedToTrunk, nil
	}
	hasSlices := len(halves) > 1
	baseMD := tickets.LoadEpicTicketMD(filepath.Join(dir, base))
	// A stamped completed_at archives at any step: an emptied charting map has no work to merge.
	if baseMD.CompletedAt.IsZero() && tickets.DesignStep(baseMD.DesignStep) != tickets.StepDone {
		// A Design stuck before done still archives once its work merged:
		// every Slice, or the map itself when it has none.
		work := halves[1:]
		if !hasSlices {
			work = halves[:1]
		}
		for _, h := range work {
			row, err := scan(h.epic)
			if err != nil {
				return nil, false, err
			}
			// A map with no Slice may have no tickets at all, which never counts as all done.
			if row == nil || !row.MergedToTrunk || (!row.AllDone && hasSlices) {
				return nil, false, refusal{wire.ReasonArchiveNotFinished, errors.New(DesignNotFinishedText)}
			}
		}
	}
	if err := queued(halves[0].key, ops.ReasonCleanupQueued, "the epic is queued"); err != nil {
		return nil, false, err
	}
	if !hasSlices {
		// No Slice: the map's own merge is the one the dialog warns about.
		row, err := scan(base)
		if err != nil {
			return nil, false, err
		}
		return halves, row != nil && row.MergedToTrunk, nil
	}
	for _, h := range halves[1:] {
		if err := queued(h.key, wire.ReasonArchiveImplNotArchivable, "the -impl epic "+h.epic+" is queued"); err != nil {
			return nil, false, err
		}
	}
	onTrunk := true
	for _, h := range halves[1:] {
		row, err := scan(h.epic)
		if err != nil {
			return nil, false, err
		}
		if row == nil || !row.AllDone {
			return nil, false, refusal{wire.ReasonArchiveImplNotArchivable, errors.New("the -impl epic has tickets that are not done")}
		}
		onTrunk = onTrunk && row.MergedToTrunk
	}
	return halves, onTrunk, nil
}

const allKinds = workspaces.OwnSessions | workspaces.FixSessions | workspaces.DesignSessions

type refusal struct {
	reason string
	err    error
}

func (r refusal) Error() string { return r.err.Error() }
func (r refusal) Unwrap() error { return r.err }

// failure is an error after the move began: the epic moved but a later step
// did not finish, so the target reports failed instead of done.
type failure struct{ err error }

func (f failure) Error() string { return f.err.Error() }
func (f failure) Unwrap() error { return f.err }

// half is one epic of a row: a loop epic, a Design or its -impl epic.
type half struct{ epic, key string }

// freeNameIn is the epic's name, or the first free `-N` suffix when dir has
// it. A pair needs both `name` and its first-Slice name free.
func freeNameIn(dir, epic string, pair bool) string {
	taken := func(name string) bool {
		names := []string{name}
		if pair {
			names = append(names, sliceslist.FirstEpic(name))
		}
		for _, n := range names {
			if _, err := os.Stat(filepath.Join(dir, n)); !os.IsNotExist(err) {
				return true
			}
		}
		return false
	}
	name := epic
	for n := 2; taken(name); n++ {
		name = epic + "-" + strconv.Itoa(n)
	}
	return name
}

// write runs the effects in order; the first half is the Design of a row and
// names holds each half's final name. Sessions the stop already ended stay
// stopped. cleanup, when set, runs after every Session is stopped and before
// the rename.
func (a *Archive) write(target, dir string, halves []half, names []string, cleanup func()) error {
	endStop := a.timed(target, "stop sessions and unhold")
	for _, h := range halves {
		if _, err := workspaces.StopEpicSessions(a.d, h.key, allKinds); err != nil {
			return err
		}
		if err := a.d.Unhold(h.key); err != nil {
			return err
		}
		if err := a.d.ClearStar(h.key); err != nil {
			return err
		}
	}
	endStop()
	if cleanup != nil {
		endCleanup := a.timed(target, "design cleanup")
		cleanup()
		endCleanup()
	}
	defer a.timed(target, "rename, stamp and rekey")()
	archive := tickets.ArchiveDir(dir)
	if err := os.MkdirAll(archive, 0o755); err != nil {
		return err
	}
	type move struct {
		half
		name, workspace, branch string
	}
	moves := make([]move, len(halves))
	for i, h := range halves {
		m := move{half: h, name: names[i], workspace: a.d.Workspace(h.key), branch: h.epic}
		if e, ok := a.d.Epic(h.key); ok {
			m.branch = cmp.Or(e.BranchName, h.epic)
		}
		moves[i] = m
	}
	for i, m := range moves {
		if err := os.Rename(filepath.Join(dir, m.epic), filepath.Join(archive, m.name)); err != nil {
			for _, done := range moves[:i] {
				_ = os.Rename(filepath.Join(archive, done.name), filepath.Join(dir, done.epic))
			}
			return refusal{wire.ReasonArchiveRenameFailed, err}
		}
	}
	var postMoveErrs []error
	// Both halves carry archived_at and archived_workspace: the -impl half is an
	// archived epic in its own right (the archived list and cleanupscan read it),
	// so it gets the same values as the Design, never its own clock reading.
	now := time.Now().UTC()
	for i, m := range moves {
		fields := map[string]any{"archived_at": now}
		if m.workspace != workspaces.DefaultName {
			fields["archived_workspace"] = m.workspace
		}
		// branch_name goes on the Design only; the -impl branch follows its name.
		if i == 0 && m.name != m.epic {
			fields["branch_name"] = m.branch
		}
		// The folders have moved: a failed write is collected, so the rekey and
		// the publish still run and the target comes back failed with NewAddress.
		postMoveErrs = append(postMoveErrs, epicstamp.OverwriteEpicFields(filepath.Join(archive, m.name), fields))
		postMoveErrs = append(postMoveErrs, a.rekey(oneoff.EpicAddress, m.key, archivekey.New(m.key, m.name)))
	}
	postMoveErrs = append(postMoveErrs, renameEntries(filepath.Join(archive, names[0]), halves, names))
	a.d.Events.Publish(wire.EventWorkspacesChanged, "")
	if err := errors.Join(postMoveErrs...); err != nil {
		return failure{err}
	}
	return nil
}

// rekey points every Session of the epic keyed `from`, live or exited, at the
// key `to`, and joins the errors of those it could not. epicOf cuts a ticket
// address down to its epic key; an archive key needs archivekey.Epic,
// as its first slash is not the ticket's.
func (a *Archive) rekey(epicOf func(string) string, from, to string) error {
	var errs []error
	rekeyOne := func(addr string) string {
		if epicOf(addr) == from {
			return to + strings.TrimPrefix(addr, from)
		}
		return addr
	}
	for _, si := range a.d.Sessions() {
		if epicOf(si.Ticket) != from && epicOf(si.FixOf) != from {
			continue
		}
		err := a.d.RekeySession(si.ID, func(ticket, fixOf string) (string, string) {
			return rekeyOne(ticket), rekeyOne(fixOf)
		})
		if err != nil {
			errs = append(errs, fmt.Errorf("re-key session %s: %w", si.ID, err))
			continue
		}
		a.d.Events.Publish(wire.EventSessionChanged, si.ID)
	}
	if a.d.RekeyComments != nil {
		project, _, _ := strings.Cut(from, ":")
		if err := a.d.RekeyComments(project, from, to); err != nil {
			errs = append(errs, fmt.Errorf("re-key comments: %w", err))
		}
	}
	return errors.Join(errs...)
}
