package stats

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"

	"github.com/elentok/gx/claudehistory"
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketmigrate"
)

// sessionLabel is a session row's name and link ("" for a plain-text row).
type sessionLabel struct{ Name, Link string }

// sessionNamer names the session rows of one click; the result is parallel to refs.
type sessionNamer interface {
	Names(refs []sessionRef) []sessionLabel
}

// fallbackNamer gives every row the fallback label.
type fallbackNamer struct{}

func (fallbackNamer) Names(refs []sessionRef) []sessionLabel {
	out := make([]sessionLabel, len(refs))
	for i, r := range refs {
		out[i] = sessionLabel{Name: fallbackLabel(r)}
	}
	return out
}

// fallbackLabel is group, harness, the first 8 characters of the id and the
// day. It never uses the record's project.
func fallbackLabel(ref sessionRef) string {
	id := ref.ID
	if len(id) > 8 {
		id = id[:8]
	}
	return ref.Group + " " + ref.Harness + " " + id + " (" + ref.Day.Format("Jan 2") + ")"
}

// nameResolver resolves each root in the order: gx name, harness title,
// fallback. It looks sources up per click and keeps positive hits only.
type nameResolver struct {
	epics     *ticketmigrate.StoreCache
	store     string
	convDir   string
	claudeDir string
	codexDir  string

	// listTranscripts maps each Claude session id to its transcript path;
	// readCodexIndex maps each Codex thread id to its name. Tests count calls.
	listTranscripts func() (map[string]string, error)
	readCodexIndex  func() (map[string]string, error)

	mu   sync.Mutex
	memo map[string]sessionLabel
}

func newNameResolver(epics *ticketmigrate.StoreCache, d Deps) *nameResolver {
	r := &nameResolver{epics: epics, store: d.TicketStore, convDir: d.ConversationsDir,
		codexDir: d.CodexDir, memo: map[string]sessionLabel{}}
	if d.Home != "" {
		r.claudeDir = filepath.Join(d.Home, ".claude")
	}
	r.listTranscripts = r.globTranscripts
	r.readCodexIndex = r.readCodexFile
	return r
}

// ticketIndex is the light ticket scan: label by address and by session id.
type ticketIndex struct {
	byAddr    map[string]sessionLabel
	bySession map[string]sessionLabel
}

func (r *nameResolver) scanTickets() ticketIndex {
	idx := ticketIndex{byAddr: map[string]sessionLabel{}, bySession: map[string]sessionLabel{}}
	if r.store == "" {
		return idx
	}
	all, err := r.epics.Load(r.store)
	if err != nil {
		return idx
	}
	for _, se := range all {
		epicAddr := se.Project + ":" + se.Epic.Name
		var mapLabel sessionLabel
		if se.Epic.IsMap {
			route := "#/map/"
			if se.Archived {
				route = "#/archive-map/"
			}
			mapLabel = sessionLabel{Name: epicAddr, Link: route + epicAddr}
			idx.byAddr[epicAddr] = mapLabel
		}
		for _, t := range se.Epic.Tickets {
			addr := tickets.Address{Project: se.Project, Epic: se.Epic.Name, ID: t.Identifier}.String()
			label := mapLabel
			if !se.Epic.IsMap {
				label = sessionLabel{Name: t.Title}
				if !se.Archived && se.Epic.Path != "" { // an aged-out ticket has no page
					label.Link = "#/t/" + addr
				}
			}
			idx.byAddr[addr] = label
			for _, id := range ticketSessionIDs(t.FilePath()) {
				idx.bySession[id] = label
			}
		}
	}
	return idx
}

// ticketSessionIDs reads only the frontmatter's session_ids.
func ticketSessionIDs(path string) []string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	fm, ok := schema.FrontmatterYAML(string(raw))
	if !ok {
		return nil
	}
	var head struct {
		SessionIDs []string `yaml:"session_ids"`
	}
	if yaml.Unmarshal([]byte(fm), &head) != nil {
		return nil
	}
	return head.SessionIDs
}

func (r *nameResolver) Names(refs []sessionRef) []sessionLabel {
	out := make([]sessionLabel, len(refs))
	var pending []int
	r.mu.Lock()
	for i, ref := range refs {
		if hit, ok := r.memo[memoKey(ref)]; ok {
			out[i] = hit
		} else {
			pending = append(pending, i)
		}
	}
	r.mu.Unlock()

	var idx *ticketIndex
	index := func() ticketIndex {
		if idx == nil {
			scanned := r.scanTickets()
			idx = &scanned
		}
		return *idx
	}
	var needTitle []int
	for _, i := range pending {
		if label, ok := r.gxName(refs[i], index); ok {
			out[i] = label
			r.remember(refs[i], label)
		} else {
			needTitle = append(needTitle, i)
		}
	}

	var transcripts, codex map[string]string
	var listed, read bool
	for _, i := range needTitle {
		ref := refs[i]
		title := ""
		if strings.EqualFold(ref.Harness, "Codex") {
			if !read {
				codex, _ = r.readCodexIndex()
				read = true
			}
			title = codex[ref.ID]
		} else {
			if !listed {
				transcripts, _ = r.listTranscripts()
				listed = true
			}
			if path := transcripts[ref.ID]; path != "" {
				if c, err := claudehistory.ConversationMeta(path); err == nil && c.Title != c.SessionID && c.Title != ref.ID {
					title = c.Title
				}
			}
		}
		if title != "" {
			out[i] = sessionLabel{Name: title}
			r.remember(ref, out[i])
		} else {
			out[i] = sessionLabel{Name: fallbackLabel(ref)}
		}
	}
	return out
}

// gxName is the gx name of ref: its record's ticket, its record's own name
// (Chat, Initiative), or a ticket that lists it in session_ids.
func (r *nameResolver) gxName(ref sessionRef, tickets func() ticketIndex) (sessionLabel, bool) {
	var rec conversations.Record
	hasRec := false
	if r.convDir != "" {
		if got, err := conversations.Read(r.convDir, ref.ID); err == nil {
			rec, hasRec = got, true
		}
	}
	if hasRec && rec.Ticket != "" {
		if l, ok := tickets().byAddr[rec.Ticket]; ok && l.Name != "" {
			return l, true
		}
	}
	if hasRec && rec.Name != "" {
		l := sessionLabel{Name: rec.Name}
		if rec.Initiative != "" {
			l.Link = "#/initiatives/" + rec.Initiative
		}
		return l, true
	}
	if l, ok := tickets().bySession[ref.ID]; ok && l.Name != "" {
		return l, true
	}
	return sessionLabel{}, false
}

func memoKey(ref sessionRef) string { return ref.Harness + "/" + ref.ID }

func (r *nameResolver) remember(ref sessionRef, l sessionLabel) {
	r.mu.Lock()
	r.memo[memoKey(ref)] = l
	r.mu.Unlock()
}

func (r *nameResolver) globTranscripts() (map[string]string, error) {
	out := map[string]string{}
	if r.claudeDir == "" {
		return out, nil
	}
	paths, err := filepath.Glob(filepath.Join(r.claudeDir, "projects", "*", "*.jsonl"))
	for _, p := range paths {
		out[strings.TrimSuffix(filepath.Base(p), ".jsonl")] = p
	}
	return out, err
}

func (r *nameResolver) readCodexFile() (map[string]string, error) {
	out := map[string]string{}
	if r.codexDir == "" {
		return out, nil
	}
	f, err := os.Open(filepath.Join(r.codexDir, "session_index.jsonl"))
	if err != nil {
		return out, nil
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		var line struct {
			ID   string `json:"id"`
			Name string `json:"thread_name"`
		}
		if json.Unmarshal(sc.Bytes(), &line) == nil && line.ID != "" && line.Name != "" {
			out[line.ID] = line.Name // a later line renames the thread
		}
	}
	return out, sc.Err()
}
