package migrations

import (
	"hash/fnv"
	"strings"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstats"
	"github.com/elentok/gx/tickets/oneoff"
	"github.com/elentok/gx/tickets/schema"
)

// sliceTicket is a ticket that has a Slice step (or is a Retro) with the
// sessions it names.
type sliceTicket struct {
	key  string // the fingerprint's progress key
	step string
	ids  []string // session ids and their native conversation ids
	fp   spendstore.FileProgress
}

// sliceCache reads the ticket stores at most once per run.
type sliceCache struct {
	built bool
	tks   []sliceTicket
	steps map[string]string // session id -> step key
	err   error
}

func (s *sliceCache) get(c ClaudeCollect) ([]sliceTicket, map[string]string, error) {
	if !s.built {
		s.tks, s.err = readSliceTickets(c)
		s.steps = map[string]string{}
		for _, tk := range s.tks {
			for _, id := range tk.ids {
				s.steps[id] = tk.step
			}
		}
		s.built = true
	}
	return s.tks, s.steps, s.err
}

// readSliceTickets lists the tickets of every project that have a Slice step
// under the Epic costs names, and the Retros. The part comes from epicstats, the
// one place that tells a fix ticket from an implementation ticket.
func readSliceTickets(c ClaudeCollect) ([]sliceTicket, error) {
	data, err := c.Dirs.DataDir()
	if err != nil {
		return nil, err
	}
	metas, err := readAttrMetas(data)
	if err != nil {
		return nil, err
	}
	conv := map[string]string{}
	for _, m := range metas {
		if m.ConversationID != "" {
			conv[m.ID] = m.ConversationID
		}
	}
	var out []sliceTicket
	for _, root := range c.Roots {
		if _, err := config.ReadProjectFile(root); err != nil {
			continue
		}
		epics, err := allEpics(root)
		if err != nil {
			continue // another project's broken tickets must not fail this run
		}
		project := tickets.ProjectName(root)
		for _, e := range epics {
			if e.IsMap {
				continue
			}
			oneOffs := oneoff.IsOneOffsEpicName(e.Name)
			parents := e.ForkParents()
			for _, t := range e.Tickets {
				step := ""
				if _, _, ok := oneoff.ParseRetroKey(t.Unique); ok && oneOffs {
					step = schema.KeyRetro
				} else if part, ok := epicstats.PartOf(parents, t); ok && !oneOffs {
					step = epicstats.StepKey(part)
				}
				if step == "" {
					continue
				}
				st, err := schema.ParseTicket(t.FilePath())
				if err != nil {
					return nil, err
				}
				if len(st.SessionIDs) == 0 {
					continue
				}
				tk := sliceTicket{key: "slice-sessions:" + project + ":" + e.Name + "/" + t.Identifier, step: step}
				h := fnv.New64a()
				h.Write([]byte(strings.Join(st.SessionIDs, "\n")))
				tk.fp = spendstore.FileProgress{Size: int64(len(st.SessionIDs)), ModTime: time.Unix(0, 0), Offset: int64(h.Sum64() >> 1)}
				for _, id := range st.SessionIDs {
					tk.ids = append(tk.ids, id)
					if cid := conv[id]; cid != "" && cid != id {
						tk.ids = append(tk.ids, cid)
					}
				}
				out = append(out, tk)
			}
		}
	}
	return out, nil
}

// restepSlices gives the stored records of a Slice session the step of its
// ticket. A ticket learns its session ids late, so a record can be stored
// before its ticket names the session. Only a ticket whose session ids changed
// since the last pass is looked at, and only the records of its sessions' roots
// that have no step yet: old rows and rows with a step are never touched.
func restepSlices(c ClaudeCollect, spend *spendstore.Store) error {
	tks, _, err := c.slices.get(c)
	if err != nil || len(tks) == 0 {
		return err
	}
	known, err := spend.Progresses()
	if err != nil {
		return err
	}
	for _, tk := range tks {
		if old, ok := known[tk.key]; ok && old.Size == tk.fp.Size && old.Offset == tk.fp.Offset {
			continue
		}
		for _, id := range tk.ids {
			if c.OnSliceRewrite != nil {
				c.OnSliceRewrite(id)
			}
			err := spend.SetRootSteps(id, true, func(spendstore.RootRecord) string { return tk.step })
			if err != nil {
				return err
			}
		}
		if err := spend.SetProgress(tk.key, tk.fp); err != nil {
			return err
		}
	}
	return nil
}

// allEpics is every epic of the project at root: live, archived and aged out.
func allEpics(root string) ([]tickets.Epic, error) {
	live, err := tickets.Load(root)
	if err != nil {
		return nil, err
	}
	archived, err := tickets.LoadArchived(root)
	if err != nil {
		return nil, err
	}
	aged, err := tickets.AgedOutEpics(root)
	if err != nil {
		return nil, err
	}
	return append(append(live, archived...), aged...), nil
}
