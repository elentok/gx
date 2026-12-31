package cleanup

import (
	"cmp"
	"os"
	"slices"
	"time"

	"github.com/elentok/gx/cleanupscan"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/oneoff"
)

// epicOwner holds an epic's branches and their worktrees back from the rows of
// their own.
type epicOwner struct {
	// open marks an epic whose work goes on, or waits for its pull request: a
	// merged iteration branch of it is still a row.
	open bool
	// row is the epic's own row, which takes the parts; nil when it has none.
	row *epicRow
}

// epicRow is the row of a finished epic, or of a Design with its Slices.
type epicRow struct {
	ops.CleanupRow
	// addresses are those of the epics in the row.
	addresses []string
	// live are the Sessions that archiving the row would stop.
	live []string
	// held are the branches of worktrees that are not safe on their own.
	held []string
}

// addParts adds what the scan s can remove. A part that is not safe on its own
// stays, and says why.
func (r *epicRow) addParts(trunk string, s, branch cleanupscan.WorktreeScan, now time.Time) {
	parts := scanParts(s, branch)
	recent := now.Sub(s.QuietSince) < quietAfter
	own := buildRow(r.Project, trunk, s, branch)
	for i := range parts {
		p := &parts[i]
		j := slices.IndexFunc(own.Parts, func(o ops.CleanupPart) bool { return o.Kind == p.Kind && o.Name == p.Name })
		switch {
		case recent:
			p.Untickable, p.Stays = true, usedRecently
		// The branch a clean worktree leaves behind is not safe on its own.
		case j < 0:
			_, p.Stays = branchVerdict(trunk, s)
		case !own.Parts[j].Ticked:
			p.Stays = cmp.Or(own.Parts[j].Stays, own.Reason)
		}
	}
	if s.Path != "" && branch.Branch != "" && parts[0].Stays != "" {
		r.held = append(r.held, branch.Branch)
	}
	r.Parts = append(r.Parts, parts...)
}

// addSessions adds the Design sessions of the row.
func (r *epicRow) addSessions(f rowFacts) {
	for _, s := range f.sessions {
		if !s.Design || !slices.Contains(r.addresses, oneoff.EpicAddress(s.Ticket)) {
			continue
		}
		part := ops.CleanupPart{Kind: ops.CleanupKindChat, Name: s.ID, DisplayName: s.Name}
		since, verdict, reason := judgeChat(f, s)
		switch {
		case f.now.Sub(since) < quietAfter:
			part.Untickable, part.Stays = true, usedRecently
		// Unticked, so that hidden hides the row.
		case verdict == "":
			part.Untickable, part.Stays = true, stayWorking
		case verdict != ops.CleanupVerdictSafe:
			part.Stays = reason
		}
		r.Parts = append(r.Parts, part)
	}
}

// tick ticks the safe parts of a Safe row. In any other row nothing starts
// ticked, and only a part that cannot be ticked says why.
func (r *epicRow) tick() {
	safe := r.Verdict == ops.CleanupVerdictSafe
	// git cannot delete a branch that a worktree holds, so in a Safe row only the
	// worktree is offered, and the branch gets its own row once that is gone. Any
	// other row is ticked whole, and the clean removes the worktree first.
	if safe {
		r.Parts = slices.DeleteFunc(r.Parts, func(p ops.CleanupPart) bool {
			return p.Kind == ops.CleanupKindBranch && slices.Contains(r.held, p.Name)
		})
	}
	for i := range r.Parts {
		p := &r.Parts[i]
		p.Ticked = safe && p.Stays == ""
		if !safe && !p.Untickable {
			p.Stays = ""
		}
	}
}

// refusal is why a row that is not Safe stays: what blocks the whole row, else
// that its work is no longer on trunk.
func (r *epicRow) refusal() string {
	if r.Untickable {
		return r.Reason
	}
	return stayUnproven
}

// epicOwners finds an epic by its branches and by its name, which iteration
// branches carry.
type epicOwners map[string]*epicOwner

// of is the owner of the branch scan, or nil when the scan is a row of its own.
func (o epicOwners) of(scan cleanupscan.WorktreeScan) *epicOwner {
	key := scan.Branch
	if scan.Kind == "iteration" {
		key = scan.Epic
	}
	owner := o[key]
	if owner == nil || key == "" || (owner.open && scan.Kind == "iteration" && scan.Merged) {
		return nil
	}
	return owner
}

// epicOwners judges every epic of project, a Design with its Slices as one.
// rows are the listed ones, in order.
func (c *Cleanup) epicOwners(project string, res cleanupscan.Result, now time.Time) (owners epicOwners, rows []*epicRow, err error) {
	dir, err := tickets.ProjectDirByName(c.d.TicketStore, project)
	if err != nil {
		return nil, nil, err
	}
	epics, err := tickets.Load(dir)
	if err != nil {
		return nil, nil, err
	}
	unmerged := map[string]bool{}
	for _, e := range res.Epics {
		unmerged[e.Name] = !e.MergedToTrunk
	}
	byName := map[string]tickets.Epic{}
	for _, e := range epics {
		byName[e.Name] = e
	}
	// designs holds each Design's row by name; sliced marks the Slices in one.
	designs, sliced := map[string][]string{}, map[string]bool{}
	for _, e := range epics {
		if !e.IsMap {
			continue
		}
		names, err := c.d.ArchiveRow(project, e.Name)
		if err != nil {
			return nil, nil, err
		}
		if names[0] != e.Name {
			continue
		}
		designs[e.Name] = names
		for _, s := range names[1:] {
			sliced[s] = true
		}
	}

	owners = epicOwners{}
	byBranch := epicOwners{}
	for _, e := range epics {
		// The standing epics never finish as a unit and hold nothing back.
		if sliced[e.Name] || oneoff.IsOneOffsEpicName(e.Name) || e.Name == tickets.FollowUpsEpic || e.Name == tickets.ArchivedFollowUpsEpic {
			continue
		}
		members := []tickets.Epic{e}
		for _, name := range designs[e.Name] {
			if s, ok := byName[name]; ok && name != e.Name {
				members = append(members, s)
			}
		}
		owner := &epicOwner{open: slices.ContainsFunc(members, func(m tickets.Epic) bool {
			return m.OpenCount() > 0 || (m.PRNumber != 0 && unmerged[m.Name])
		})}
		if !owner.open {
			// A Design may have no ticket of its own; Archive's check judges it.
			if !e.IsMap && !e.AllDone() {
				continue
			}
			if owner.row, err = c.epicRow(project, res, members, designs[e.Name], now); err != nil {
				return nil, nil, err
			}
			if owner.row != nil {
				rows = append(rows, owner.row)
			}
		}
		for _, m := range members {
			owners[m.Name] = owner
			byBranch[m.SliceBranch()] = owner
			if m.IsMap {
				byBranch[tickets.DesignBranch(m)] = owner
			}
		}
	}
	// An epic owns its name over another epic's branch_name.
	for branch, owner := range byBranch {
		if owners[branch] == nil {
			owners[branch] = owner
		}
	}
	return owners, rows, nil
}

// epicRow is the row of the finished epics members, named after the first,
// without its parts; nil when it is not listed. halves is ArchiveRow's answer
// for a Design, else nil.
func (c *Cleanup) epicRow(project string, res cleanupscan.Result, members []tickets.Epic, halves []string, now time.Time) (*epicRow, error) {
	e := members[0]
	var since time.Time
	addresses := []string{}
	for _, m := range members {
		addresses = append(addresses, project+":"+m.Name)
		if t := epicQuietSince(res.Worktrees, m); t.After(since) {
			since = t
		}
	}
	if now.Sub(since) < quietAfter {
		return nil, nil
	}
	// Archive's own check, so the list and Archive cannot disagree.
	check, err := c.d.ArchiveDryRun(project, e.Name, halves)
	if err != nil {
		return nil, err
	}
	row := &ops.CleanupRow{
		ID:      project + ":" + ops.CleanupKindEpic + ":" + e.Name,
		Project: project, Kind: ops.CleanupKindEpic, Name: e.Name, QuietSince: since,
	}
	switch {
	case check.Result.Reason == wire.ReasonArchiveRetroUnfinished:
		row.Verdict, row.Reason = ops.CleanupVerdictYourCall, check.Result.Message
		row.Untickable, row.RetroAddress = true, check.RetroAddress
	case check.Result.Status != wire.TargetFits:
		return nil, nil
	case !check.OnTrunk:
		row.Verdict, row.Reason = ops.CleanupVerdictUnclear, "Finished, not merged, no pull request"
		row.CanAddCodeReview = canAddCodeReview(e)
	// Only a scanned repo names a trunk.
	case res.Trunk == "":
		row.Verdict, row.Reason = ops.CleanupVerdictSafe, "Finished"
	default:
		row.Verdict, row.Reason = ops.CleanupVerdictSafe, "Finished, work is on "+res.Trunk
	}
	// Not Result.Sessions: a refused check lists none there.
	return &epicRow{CleanupRow: *row, addresses: addresses, live: check.Live}, nil
}

// epicQuietSince is when e was last touched: its merge, else the newest of its
// branches and its tickets.
func epicQuietSince(scans []cleanupscan.WorktreeScan, e tickets.Epic) time.Time {
	if !e.MergedAt.IsZero() {
		return e.MergedAt
	}
	var newest time.Time
	for _, s := range scans {
		own := s.Branch == e.SliceBranch() || (e.IsMap && s.Branch == tickets.DesignBranch(e))
		if own && s.QuietSince.After(newest) {
			newest = s.QuietSince
		}
	}
	for _, t := range e.Tickets {
		if info, err := os.Stat(t.Path); err == nil && info.ModTime().After(newest) {
			newest = info.ModTime()
		}
	}
	return newest
}
