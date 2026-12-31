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
	fp   sliceFingerprint
}

// sliceFingerprint tells whether the session ids of a Slice ticket changed.
type sliceFingerprint struct {
	Count int
	Hash  uint64
}

func fingerprint(ids []string) sliceFingerprint {
	h := fnv.New64a()
	h.Write([]byte(strings.Join(ids, "\n")))
	return sliceFingerprint{Count: len(ids), Hash: h.Sum64()}
}

// progress is the shape the spend store keeps a fingerprint in. Stores already
// written hold these values, so changing them re-steps every Slice ticket.
func (f sliceFingerprint) progress() spendstore.FileProgress {
	return spendstore.FileProgress{Size: int64(f.Count), ModTime: time.Unix(0, 0), Offset: int64(f.Hash >> 1)}
}

// sliceTickets returns the Slice tickets, the step key of each of their session
// ids and the read error.
func (r *evidenceRun) sliceTickets(c ClaudeCollect) ([]sliceTicket, map[string]string, error) {
	return r.of(c).sliceTickets(c)
}

func (e *EvidenceCache) sliceTickets(c ClaudeCollect) ([]sliceTicket, map[string]string, error) {
	if e.steps == nil {
		e.steps = map[string]string{}
		e.tks, e.slicesErr = readSliceTickets(c)
		for _, tk := range e.tks {
			for _, id := range tk.ids {
				e.steps[id] = tk.step
			}
		}
		e.built("slices", e.slicesErr)
	}
	return e.tks, e.steps, e.slicesErr
}

// ticketSteps gives the step of the sessions of each ticket of e, "" for none.
func ticketSteps(e tickets.Epic) func(tickets.Ticket) string {
	oneOffs := oneoff.IsOneOffsEpicName(e.Name)
	parents := e.ForkParents()
	return func(t tickets.Ticket) string {
		if e.IsMap {
			return ""
		}
		if oneOffs {
			if _, _, ok := oneoff.ParseRetroKey(t.Unique); ok {
				return schema.KeyRetro
			}
			return ""
		}
		if part, ok := epicstats.PartOf(parents, t); ok {
			return epicstats.StepKey(part)
		}
		return ""
	}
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
	conv := nativeIDs(metas)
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
			stepOf := ticketSteps(e)
			for _, t := range e.Tickets {
				step := stepOf(t)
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
				tk.fp = fingerprint(st.SessionIDs)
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
	tks, _, err := c.run.sliceTickets(c)
	if err != nil || len(tks) == 0 {
		return err
	}
	known, err := spend.Progresses()
	if err != nil {
		return err
	}
	for _, tk := range tks {
		fp := tk.fp.progress()
		if old, ok := known[tk.key]; ok && old.Size == fp.Size && old.Offset == fp.Offset {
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
		if err := spend.SetProgress(tk.key, fp); err != nil {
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
