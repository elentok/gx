package migrations

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/rootgroup"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tokenledger"
)

// Attribution says which group, project and harness a rebuilt session's tokens
// are counted under. Project is "" for a session with no findable project.
// Source and Evidence say what decided Group; an unresolved root (Group Other)
// carries its evidence for the Other reason assignment.
type Attribution struct {
	Group    string
	Project  string
	Harness  string
	Source   rootgroup.Source
	Evidence rootgroup.Evidence
}

// attrEntry is what the project's data says about one session before its
// transcript is read: the exact launch group, if any, and project and harness.
type attrEntry struct {
	launch  string
	project string
	harness string
}

// Attributions is the attribution of the sessions the data of one project
// names, plus the Claude roots whose transcripts exist. A session it does not
// know is Other, no project, Claude (see Of).
type Attributions struct {
	entries  map[string]*attrEntry
	roots    map[string]string // native conversation ID to root transcript path
	home     string
	resolved map[string]Attribution
}

// Of is the attribution of session id: the exact launch the project's data
// records for it, else its transcript's opening, else Other with no project on
// Claude. It never guesses from a folder or a prompt.
func (a Attributions) Of(id string) Attribution {
	if at, ok := a.resolved[id]; ok {
		return at
	}
	e := a.entries[id]
	if e == nil {
		e = &attrEntry{}
	}
	in := rootgroup.Input{Launch: e.launch, Home: a.home}
	if path, ok := a.roots[id]; ok && e.launch == "" {
		// An unreadable transcript is a root with no opening.
		in.Opening, _ = rootgroup.ReadOpening(path)
	}
	res := rootgroup.Classify(in)
	h := e.harness
	if h == "" {
		h = string(harness.Claude)
	}
	at := Attribution{Group: res.Group, Project: e.project, Harness: h, Source: res.Source, Evidence: res.Evidence}
	a.resolved[id] = at
	return at
}

// NoProject lists, sorted, the known sessions that belong to no project.
func (a Attributions) NoProject() []string {
	var ids []string
	for id, e := range a.entries {
		if e.project == "" {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

// InProject lists, sorted, the sessions attributed to project.
func (a Attributions) InProject(project string) []string {
	var ids []string
	for id, e := range a.entries {
		if e.project == project {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

// attrSessionMeta is the part of a session's meta.json the attribution reads.
type attrSessionMeta struct {
	ID             string `json:"id"`
	ConversationID string `json:"conversation_id"`
	Harness        string `json:"harness"`
	Project        string `json:"project"`
	Ticket         string `json:"ticket"`
	Design         bool   `json:"design"`
	Flow           string `json:"flow"`
}

// Attribute reads the data that survives for the ticket-store project at root,
// strongest source first: ticket session_ids (Queue, One-off or, in a map
// epic, Design, or the group of the ticket's type), then conversation records,
// then session meta dirs. A session's current native conversation_id is joined
// exactly; a ticket or worktree mentioned elsewhere joins nothing. A session
// no source names is not listed, but a Claude root transcript still gets its
// opening classified (see Attributions.Of).
func Attribute(dirs config.Dirs, root string) (Attributions, error) {
	project := tickets.ProjectName(root)
	home, err := dirs.Home()
	if err != nil {
		return Attributions{}, err
	}
	out := Attributions{
		entries:  map[string]*attrEntry{},
		roots:    map[string]string{},
		home:     home,
		resolved: map[string]Attribution{},
	}
	paths, err := filepath.Glob(filepath.Join(home, ".claude", "projects", "*", "*.jsonl"))
	if err != nil {
		return out, err
	}
	for _, p := range paths {
		out.roots[strings.TrimSuffix(filepath.Base(p), ".jsonl")] = p
	}

	set := func(id, group, proj, h string) {
		if id == "" {
			return
		}
		if h != string(harness.Codex) {
			h = string(harness.Claude)
		}
		// The first source wins group and project; any source may name Codex.
		e := out.entries[id]
		if e == nil {
			out.entries[id] = &attrEntry{launch: group, project: proj, harness: h}
			return
		}
		if h == string(harness.Codex) {
			e.harness = h
		}
		if e.launch == "" {
			e.launch = group
		}
		if e.project == "" {
			e.project = proj
		}
	}

	data, err := dirs.DataDir()
	if err != nil {
		return out, err
	}
	metas, err := readAttrMetas(data)
	if err != nil {
		return out, err
	}
	// A ticket may name the gx session; its current native conversation is the
	// one root that session's launch identifies.
	conv := map[string]string{}
	for _, m := range metas {
		if m.ConversationID != "" {
			conv[m.ID] = m.ConversationID
		}
	}
	setTicket := func(id, group, proj, h string) {
		set(id, group, proj, h)
		if c := conv[id]; c != "" && c != id {
			set(c, group, proj, h)
		}
	}

	if err := attributeTickets(root, project, setTicket); err != nil {
		return out, err
	}

	dir, err := conversations.DirIn(dirs)
	if err != nil {
		return out, err
	}
	recs, err := conversations.List(dir)
	if err != nil {
		return out, err
	}
	for _, r := range recs {
		proj := ticketProject(r.Ticket)
		if proj != "" && proj != project {
			continue
		}
		group := ""
		if proj == project && designRecord(root, project, r) {
			group = tokenledger.GroupDesign
		}
		set(r.ID, group, proj, r.Harness)
	}

	for _, m := range metas {
		proj := m.Project
		if proj == "" {
			proj = ticketProject(m.Ticket)
		}
		if proj != "" && proj != project {
			continue
		}
		group := ""
		switch {
		case m.Flow == string(tickets.FlowTriage):
			group = tokenledger.GroupTriage
		case m.Design:
			group = tokenledger.GroupDesign
		}
		set(m.ID, group, proj, m.Harness)
		set(m.ConversationID, group, proj, m.Harness)
	}
	return out, nil
}

func readAttrMetas(data string) ([]attrSessionMeta, error) {
	entries, err := os.ReadDir(filepath.Join(data, "sessions"))
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	var metas []attrSessionMeta
	for _, e := range entries {
		raw, err := os.ReadFile(filepath.Join(data, "sessions", e.Name(), "meta.json"))
		if err != nil {
			continue
		}
		var m attrSessionMeta
		if json.Unmarshal(raw, &m) == nil {
			metas = append(metas, m)
		}
	}
	return metas, nil
}

func attributeTickets(root, project string, set func(id, group, proj, h string)) error {
	live, err := tickets.Load(root)
	if err != nil {
		return err
	}
	archived, err := tickets.LoadArchived(root)
	if err != nil {
		return err
	}
	aged, err := tickets.AgedOutEpics(root)
	if err != nil {
		return err
	}
	for _, epics := range [][]tickets.Epic{live, archived, aged} {
		for _, epic := range epics {
			group := tokenledger.GroupQueue
			switch {
			case epic.IsMap:
				group = tokenledger.GroupDesign
			case epic.Name == tickets.OneOffsEpic || epic.Name == tickets.ArchivedOneOffsEpic:
				group = tokenledger.GroupOneOff
			}
			for _, t := range epic.Tickets {
				st, err := schema.ParseTicket(t.FilePath())
				if err != nil {
					return err
				}
				g := group
				if lg := rootgroup.LaunchGroup(st.Type); lg != "" {
					g = lg
				} else if st.Type == schema.TypeImplement && g == tokenledger.GroupQueue {
					g = tokenledger.GroupQueueImplement
				}
				for _, id := range st.SessionIDs {
					set(id, g, project, "")
				}
			}
		}
	}
	return nil
}

// ticketProject is the project of a "project:epic/id" address, "" when it has
// none.
func ticketProject(address string) string {
	p, _, ok := strings.Cut(address, ":")
	if !ok {
		return ""
	}
	return p
}
