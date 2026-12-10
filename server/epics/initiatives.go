package epics

import (
	"errors"
	"net/http"
	"slices"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	wireinitiative "github.com/elentok/gx/server/wire/initiative"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/initiative"
	"github.com/elentok/gx/tickets/schema"
)

// Initiatives serves the Initiatives list: per project with an Initiative, one
// row each with its state, done counts and current Milestone.
func (s *Epics) Initiatives(w http.ResponseWriter, _ *http.Request) {
	dirs, err := s.ProjectCache.Dirs()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	out := wireinitiative.InitiativeList{Projects: []wireinitiative.InitiativeProject{}}
	for _, dir := range dirs {
		project := s.ProjectCache.Name(dir)
		live, err := s.Projects.Epics(project)
		if err != nil {
			s.Log.Warn("initiatives: read project epics", "project", project, "err", err)
			continue
		}
		archived, err := tickets.LoadArchivedMeta(dir)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		var rows []wireinitiative.InitiativeRow
		for _, e := range live {
			if !e.IsInitiative {
				continue
			}
			v := initiative.Read(e, live, archived)
			row := wireinitiative.InitiativeRow{
				Address: queue.RootRef{Project: project, Epic: e.Name}.String(), Slug: v.Slug, State: v.State,
				Done: v.Done, Total: v.Total, Current: v.Current, StoppedAt: v.StoppedAt,
			}
			for _, m := range v.Milestones {
				if m.Slug == v.Current {
					row.CurrentNumber, row.CurrentState = m.Number, m.State
				}
			}
			rows = append(rows, row)
		}
		if len(rows) > 0 {
			out.Projects = append(out.Projects, wireinitiative.InitiativeProject{Project: project, Initiatives: rows})
		}
	}
	if len(out.Projects) > 0 {
		list, err := s.cardList()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		workspacesOf := s.projectWorkspaces(list.Epics)
		for i := range out.Projects {
			out.Projects[i].Workspaces = workspacesOf(out.Projects[i].Project)
		}
	}
	wire.WriteJSON(w, out)
}

// InitiativeDetail serves one Initiative's page data. An unknown address, or
// one that is not an Initiative, answers 404.
func (s *Epics) InitiativeDetail(w http.ResponseWriter, r *http.Request) {
	address := r.URL.Query().Get("address")
	root, err := queue.ParseRootRef(address)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	live, err := s.Projects.Epics(root.Project)
	if _, ok := errors.AsType[*tickets.AddressError](err); ok {
		http.Error(w, "no initiative "+address, http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	i := slices.IndexFunc(live, func(e tickets.Epic) bool { return e.Name == root.Epic && e.IsInitiative })
	if i < 0 {
		http.Error(w, "no initiative "+address, http.StatusNotFound)
		return
	}
	archived, err := s.archivedOf(root.Project)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	page := initiativePage(root.Project, live[i], live, archived)
	if page.Unshaped || page.MilestoneAction != nil {
		step := page.MilestoneAction.Key()
		running, err := s.InitiativeStarts.Running(root.Project, root.Epic, step)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if running != nil {
			page.SessionID = running.ID
		}
		page.StartError = s.InitiativeStarts.StartError(root.Project, root.Epic, step)
	}
	wire.WriteJSON(w, page)
}

// archivedOf returns the project's archived epics without their tickets.
func (s *Epics) archivedOf(project string) ([]tickets.Epic, error) {
	dirs, err := s.ProjectCache.Dirs()
	if err != nil {
		return nil, err
	}
	for _, dir := range dirs {
		if s.ProjectCache.Name(dir) == project {
			return tickets.LoadArchivedMeta(dir)
		}
	}
	return nil, nil
}

func initiativePage(project string, e tickets.Epic, live, archived []tickets.Epic) wireinitiative.InitiativePage {
	v := initiative.Read(e, live, archived)
	body := v.Body
	addr := func(name string) string { return queue.RootRef{Project: project, Epic: name}.String() }
	p := wireinitiative.InitiativePage{
		Address: addr(e.Name), Project: project, Slug: v.Slug, State: v.State, StoppedAt: v.StoppedAt,
		Unshaped: v.Unshaped(), Destination: schema.Section(e.Body, "Destination"),
		Milestones: []wireinitiative.InitiativeMilestone{}, Assumptions: []wireinitiative.InitiativeAssumption{},
		Deferred: []wireinitiative.InitiativeDeferred{}, GateNotes: []wireinitiative.InitiativeGateNote{}, Unparsed: []wireinitiative.InitiativeUnparsed{},
	}
	if kind, milestone := v.MilestoneAction(); kind != "" {
		p.MilestoneAction = &wireinitiative.MilestoneAction{Kind: kind, Milestone: milestone}
	}
	for _, m := range v.Milestones {
		wm := wireinitiative.InitiativeMilestone{
			Number: m.Number, Slug: m.Slug, Name: m.Name, Goal: m.Goal, State: m.State, Broken: m.Broken, Design: m.Design,
		}
		wm.Slices = []wireinitiative.InitiativeSlice{}
		if m.ImplEpic != "" {
			wm.DesignAddress, wm.DesignArchived = addr(m.Design), m.DesignArchived
		}
		for _, sv := range m.Slices {
			wm.Slices = append(wm.Slices, wireinitiative.InitiativeSlice{Address: addr(sv.Epic), Exists: sv.Exists, Archived: sv.Archived, Merged: sv.Merged})
		}
		p.Milestones = append(p.Milestones, wm)
	}
	for _, u := range v.Unparsed {
		p.Unparsed = append(p.Unparsed, wireinitiative.InitiativeUnparsed{Section: u.Section, Raw: u.Raw})
	}
	for _, a := range body.Assumptions {
		if !a.Unparsed() {
			p.Assumptions = append(p.Assumptions, wireinitiative.InitiativeAssumption{
				N: a.Value.N, Text: a.Value.Text, TestedBy: a.Value.TestedBy, State: a.Value.State, Evidence: a.Value.Evidence,
			})
		}
	}
	for _, d := range body.Deferred {
		if !d.Unparsed() {
			p.Deferred = append(p.Deferred, wireinitiative.InitiativeDeferred{
				Item: d.Value.Item, To: d.Value.To, Why: d.Value.Why, From: d.Value.From, State: d.Value.State,
			})
		}
	}
	var stray []string
	p.GateNotes, stray = gateNotes(body.GateNotes)
	for _, raw := range stray {
		p.Unparsed = append(p.Unparsed, wireinitiative.InitiativeUnparsed{Section: initiative.GateNotes, Raw: raw})
	}
	return p
}

// gateNotes groups the parsed gate lines under their "### slug" headings. Lines
// before the first heading belong to no note; they come back as stray, in their
// canonical text, so the page shows them rather than dropping them.
func gateNotes(lines []initiative.Entry[initiative.GateLine]) (out []wireinitiative.InitiativeGateNote, stray []string) {
	out = []wireinitiative.InitiativeGateNote{}
	for _, e := range lines {
		if e.Unparsed() {
			continue
		}
		g := e.Value
		if g.Kind == initiative.GateHeading {
			out = append(out, wireinitiative.InitiativeGateNote{Slug: g.Slug, Assumptions: []wireinitiative.InitiativeGateAssumption{}, Taught: []string{}, Placed: []string{}})
			continue
		}
		if len(out) == 0 {
			if raw, err := initiative.RenderGateLine(g); err == nil {
				stray = append(stray, raw)
			}
			continue
		}
		n := &out[len(out)-1]
		switch g.Kind {
		case initiative.GateOutcome:
			n.Outcome = g.Outcome
		case initiative.GateAssumption:
			n.Assumptions = append(n.Assumptions, wireinitiative.InitiativeGateAssumption{N: g.N, State: g.State, Evidence: g.Evidence})
		case initiative.GateTaught:
			n.Taught = append(n.Taught, g.Text)
		case initiative.GatePlacement:
			n.Placed = append(n.Placed, g.Text)
		}
	}
	return out, stray
}

// backLinkOf returns the Milestone back-link of a Design or its -impl epic.
// all holds the project's live and archived epics. An epic whose link does not
// resolve gets the zero value.
func backLinkOf(project string, e tickets.Epic, all []tickets.Epic) wire.BackLink {
	bl := initiative.BackLinkFor(e, all)
	if bl.Milestone == 0 {
		return wire.BackLink{}
	}
	return wire.BackLink{
		Milestone:         bl.Milestone,
		Initiative:        bl.Initiative,
		InitiativeAddress: queue.RootRef{Project: project, Epic: bl.Initiative}.String(),
	}
}

// archivedOrNone is archivedOf for a page that still renders without the
// archived epics: it logs a read failure and returns none.
func (s *Epics) archivedOrNone(project string) []tickets.Epic {
	archived, err := s.archivedOf(project)
	if err != nil {
		s.Log.Warn("read archived epics", "project", project, "err", err)
	}
	return archived
}
