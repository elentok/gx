package queue

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/notify"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/server/broker"
	"github.com/elentok/gx/server/index"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/oneoff"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketmove"
)

// oneOffNameWords is how many of the prompt's first words seed a default name.
const oneOffNameWords = 4

// slugRe is what a one-off name may be: the filename of its ticket.
var slugRe = regexp.MustCompile(`^[a-z0-9-]+$`)

func oneOffRefusal(reason, msg string) wire.OneOffResult {
	return wire.OneOffResult{Refused: true, Reason: reason, Message: msg}
}

// oneOffPlan is a fully validated submit, ready to write.
type oneOffPlan struct {
	project, dir, epic, slug, prompt string
	tk                               schema.Ticket
	agent                            string
	front                            bool
}

// writtenOneOff is where a plan's ticket landed on disk.
type writtenOneOff struct {
	addr tickets.Address
	path string
}

// OneOffsDeps is what the one-offs need from the rest of the server.
type OneOffsDeps struct {
	Queue       *Queue
	Index       *index.Index
	Projects    *projects.Registry
	Registry    *runs.Registry
	Events      *broker.Broker
	Log         *slog.Logger
	Chat        *notify.ServerChat
	Host        Host
	TicketStore string
}

// OneOffs submits, announces and ages out one-off tickets.
type OneOffs struct {
	OneOffsDeps
	sweepMu sync.Mutex               // one sweep at a time; the sweep's own writes wake the watcher
	backoff map[string]*sweepBackoff // by family root address, under sweepMu
}

// NewOneOffs wires the one-offs to the parts of the server they use.
func NewOneOffs(d OneOffsDeps) *OneOffs { return &OneOffs{OneOffsDeps: d} }

// Submit creates a top-level ticket carrying the prompt and appends it to the
// queue in one call. Everything that can refuse is checked before the first
// write, and a refusal after the write removes the ticket again, so a refused
// submit leaves nothing behind for a retry to collide with.
func (o *OneOffs) Submit(req wire.OneOffRequest) (wire.OneOffResult, error) {
	return o.submit(req, time.Time{})
}

// SubmitScheduled is Submit for the scheduler: the ticket also carries the set
// time the run was meant for. No request field reaches it, so callers outside
// the server cannot fake one.
func (o *OneOffs) SubmitScheduled(req wire.OneOffRequest, scheduledFor time.Time) (wire.OneOffResult, error) {
	return o.submit(req, scheduledFor)
}

func (o *OneOffs) submit(req wire.OneOffRequest, scheduledFor time.Time) (wire.OneOffResult, error) {
	var plan oneOffPlan
	if res, err := o.oneOffValidate(req, scheduledFor, &plan); err != nil || res.Refused {
		return res, err
	}
	written, err := o.oneOffWrite(plan)
	if err != nil {
		return wire.OneOffResult{}, err
	}
	return o.oneOffEnqueue(plan, written)
}

// SubmitJudge creates and queues the judge ticket of the follow-up titled
// title. The ticket stays a draft until before ends, so no launch reads a judge
// whose record is not there yet. Only gx submits a judge.
func (o *OneOffs) SubmitJudge(project, title, agent string, skipPace bool, before func(addr tickets.Address) error) (wire.OneOffResult, error) {
	var none wire.OneOffResult
	_, dir, err := o.oneOffProject(wire.OneOffRequest{Project: project})
	if err != nil {
		return none, err
	}
	if dir == "" {
		return none, fmt.Errorf("no project %s in the ticket store", project)
	}
	prompt := "# Judge: " + title
	// No plan agent: it would become the queue agent of the whole one-offs epic.
	// The ticket's own agent wins for the judge.
	plan := oneOffPlan{project: project, dir: dir, epic: OneOffsEpic, slug: defaultOneOffName(prompt), prompt: prompt,
		tk: schema.Ticket{Status: schema.StatusDraft, Type: schema.TypeJudge, NoRecover: true, Agent: agent, SkipJudgePace: skipPace}}
	written, err := o.oneOffWrite(plan)
	if err != nil {
		return none, err
	}
	err = before(written.addr)
	if err == nil {
		err = schema.UpdateTicket(written.path, func(tk *schema.Ticket) { tk.Status = schema.StatusOpen })
	}
	if err != nil {
		o.oneOffRemove(written)
		return none, err
	}
	return o.oneOffEnqueue(plan, written)
}

// oneOffValidate checks the submit and fills plan. A refusal (or error) means
// plan is unusable; nothing has been written.
func (o *OneOffs) oneOffValidate(req wire.OneOffRequest, scheduledFor time.Time, plan *oneOffPlan) (wire.OneOffResult, error) {
	if req.NoUnique {
		req.Unique = ""
	}
	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" {
		return oneOffRefusal(wire.ReasonEmptyPrompt, "a one-off needs a prompt"), nil
	}
	typ := schema.TypePrompt
	switch schema.TicketType(req.Type) {
	case "", schema.TypePrompt:
	case schema.TypeEvolve, schema.TypeDiagnose:
		typ = schema.TicketType(req.Type)
	default:
		return oneOffRefusal(wire.ReasonBadType, "type "+req.Type+" is not supported by a one-off"), nil
	}
	project, dir, err := o.oneOffProject(req)
	if err != nil {
		return wire.OneOffResult{}, err
	}
	if dir == "" {
		return oneOffRefusal(wire.ReasonUnknownProj, "no project "+project+" in the ticket store"), nil
	}

	slug := req.Name
	if slug == "" {
		slug = defaultOneOffName(prompt)
	}
	if !slugRe.MatchString(slug) {
		return oneOffRefusal(wire.ReasonInvalidAddress, "name "+slug+" must be lowercase letters, digits and dashes"), nil
	}
	if _, err := tickets.ParseAddress(tickets.Address{Project: project, Epic: slug, ID: "01"}.String(), tickets.AddressContext{}); err != nil {
		return oneOffRefusal(wire.ReasonInvalidAddress, "name "+slug+" is not usable in a ticket address"), nil
	}
	if res, err := DuplicateOneOffRefusal(dir, req.Unique); err != nil || res.Refused {
		return res, err
	}
	tk := schema.Ticket{Status: schema.StatusOpen, Type: typ, Notify: req.Notify, Unique: req.Unique, ScheduledFor: scheduledFor, ExpectedContextWindow: req.ExpectedContextWindow}
	if refused := o.oneOffOptionsRefusal(project, req); refused != nil {
		return *refused, nil
	}
	// The queue refuses an unknown agent; the new epic can be neither a map epic
	// nor already queued, so the agent is the only enqueue check left to do here.
	agent, bad := resolveAgent(req.Agent)
	if bad != nil {
		return oneOffRefusal(bad.Reason, bad.Message), nil
	}
	tk.Agent = string(agent)
	tk.TierOverride = req.Tier
	*plan = oneOffPlan{project: project, dir: dir, epic: OneOffsEpic, slug: slug, prompt: prompt, tk: tk, agent: string(agent), front: req.Front}
	return wire.OneOffResult{}, nil
}

// oneOffWrite puts the ticket on disk in the shared epic.
func (o *OneOffs) oneOffWrite(p oneOffPlan) (writtenOneOff, error) {
	path, id, err := o.writeOneOffTicket(p.dir, p.slug, p.tk, p.prompt)
	if err != nil {
		return writtenOneOff{}, err
	}
	return writtenOneOff{addr: tickets.Address{Project: p.project, Epic: p.epic, ID: id}, path: path}, nil
}

// oneOffEnqueue queues the written ticket and only then records `submitted`.
// A failure to queue removes the new ticket file again so nothing unqueued
// stays behind; the shared epic stays. A failed `submitted` write only warns:
// an error for a queued run would make the caller submit it again.
func (o *OneOffs) oneOffEnqueue(p oneOffPlan, w writtenOneOff) (wire.OneOffResult, error) {
	res, err := o.oneOffQueue(p, w)
	if err != nil || res.Refused {
		o.oneOffRemove(w)
		return res, err
	}
	if err := runlog.AppendEvent(p.dir, p.epic, runlog.Event{
		Time: time.Now(), Type: string(events.Submitted), Ticket: w.addr.ID, Address: w.addr.String(),
	}); err != nil {
		o.Log.Warn("record submitted one-off", "ticket", w.addr.String(), "err", err)
	}
	return res, nil
}

// oneOffRemove removes the ticket of a submit that did not end in the queue.
func (o *OneOffs) oneOffRemove(w writtenOneOff) {
	if err := os.Remove(w.path); err != nil {
		o.Log.Warn("remove unqueued one-off", "ticket", w.addr.String(), "err", err)
	}
	if err := o.Index.Refresh(); err != nil {
		o.Log.Warn("refresh after one-off cleanup", "err", err)
	}
}

func (o *OneOffs) oneOffQueue(p oneOffPlan, w writtenOneOff) (wire.OneOffResult, error) {
	// Queue.Add checks the index, so it must see the new ticket first.
	if err := o.Index.Refresh(); err != nil {
		return wire.OneOffResult{}, err
	}
	q, err := o.Queue.queueRoot(w.addr, p.agent, p.front)
	if err != nil {
		return wire.OneOffResult{}, err
	}
	if q.Refused {
		return oneOffRefusal(q.Reason, q.Message), nil
	}
	return wire.OneOffResult{Address: w.addr.String(), Status: wire.OneOffStatusQueued}, nil
}

// queueRoot queues the root of addr. The shared epic is queued once, as a root:
// a later submit only moves it.
func (q *Queue) queueRoot(addr tickets.Address, agent string, front bool) (wire.QueueResult, error) {
	root := RootOf(addr)
	if !q.RootQueued(root) {
		return q.Add(wire.QueueRequest{Address: addr.String(), Agent: agent, Front: front})
	}
	res, err := q.queueRaise(root, front)
	var agents []string
	for _, it := range q.List() {
		if a, perr := tickets.ParseAddress(it.Address, tickets.AddressContext{}); perr == nil && RootOf(a) == root {
			agents = append(agents, it.Agent)
		}
	}
	return q.WithExtraUsage(root.Project, agents, res, err)
}

// queueRaise moves every queued item of root to the head, keeping their order.
// Without front the queue is left as it is.
func (q *Queue) queueRaise(root RootRef, front bool) (wire.QueueResult, error) {
	return q.Write(root.String(), func(items []wire.QueueItem) ([]wire.QueueItem, *wire.QueueResult) {
		if !front {
			return items, nil
		}
		var head, rest []wire.QueueItem
		for _, it := range items {
			if a, err := tickets.ParseAddress(it.Address, tickets.AddressContext{}); err == nil && RootOf(a) == root {
				head = append(head, it)
			} else {
				rest = append(rest, it)
			}
		}
		return append(head, rest...), nil
	})
}

// duplicate is the live ticket a submit's dedupe key collides with.
type duplicate struct {
	epic, id string
}

// LiveOneOff is the address of the project's live ticket carrying key, or "".
// Unlike DuplicateOneOffRefusal it records nothing, so reads can poll it.
func LiveOneOff(projectDir, key string) (string, error) {
	dup, err := liveDuplicate(projectDir, key)
	if err != nil || dup == nil {
		return "", err
	}
	return dup.address(tickets.ProjectName(projectDir)), nil
}

// DuplicateOneOffRefusal reports and records a live duplicate. Callers can
// use it before preparing a prompt, and Submit checks again before writing.
func DuplicateOneOffRefusal(projectDir, key string) (wire.OneOffResult, error) {
	dup, err := liveDuplicate(projectDir, key)
	if err != nil || dup == nil {
		return wire.OneOffResult{}, err
	}
	return dup.refusal(tickets.ProjectName(projectDir), projectDir)
}

// liveDuplicate finds a ticket of the project carrying key that is not done or
// cancelled; paused copies count as live. Reads the files, not the index, so a
// just-written ticket is seen.
func liveDuplicate(projectDir, key string) (*duplicate, error) {
	if key == "" {
		return nil, nil
	}
	epics, err := tickets.Load(projectDir)
	if err != nil {
		return nil, err
	}
	for _, e := range epics {
		if e.Name == OneOffsArchivedEpic {
			continue
		}
		for _, t := range e.Tickets {
			if t.Unique == key && !tickets.IsTerminalStatus(t.Status) {
				return &duplicate{epic: e.Name, id: t.DisplayNumber()}, nil
			}
		}
	}
	return nil, nil
}

func (d *duplicate) address(project string) string {
	return tickets.Address{Project: project, Epic: d.epic, ID: d.id}.String()
}

// refusal records the refusal in the duplicate's epic log (a refused submit
// has no epic of its own) and answers with the duplicate's address.
func (d *duplicate) refusal(project, projectDir string) (wire.OneOffResult, error) {
	addr := d.address(project)
	if err := runlog.AppendEvent(projectDir, d.epic, runlog.Event{
		Time: time.Now(), Type: string(events.SubmitRefused), Ticket: d.id, Address: addr,
		Kind: string(events.DuplicateLive), Reason: "a live ticket already has this dedupe key",
	}); err != nil {
		return wire.OneOffResult{}, err
	}
	res := oneOffRefusal(wire.ReasonDuplicateLive, addr+" already has this dedupe key")
	res.Address = addr
	return res, nil
}

// NotifyResult sends a merged ticket's ## Result to chat when its submit asked
// for it. A ticket without the flag stays silent; pauses never reach here.
func (o *OneOffs) NotifyResult(addr tickets.Address, ticketPath string) {
	tk, err := schema.ParseTicket(ticketPath)
	if err != nil || !tk.Notify {
		return
	}
	raw, err := os.ReadFile(ticketPath)
	if err != nil {
		o.Log.Warn("read result", "ticket", addr.String(), "err", err)
		return
	}
	dir := tickets.ProjectDirOf(ticketPath)
	o.Chat.Result(addr.Project, o.Projects.ChatOverride(addr.Project), dir, addr.Epic, ticketPath, addr.ID, schema.Section(schema.ParseBody(string(raw)), "Result"))
}

// oneOffOptionsRefusal checks the submit options before anything is written. A
// one-off takes no blockers: cross-epic ticket blockers no longer exist.
func (o *OneOffs) oneOffOptionsRefusal(project string, req wire.OneOffRequest) *wire.OneOffResult {
	refuse := func(reason, msg string) *wire.OneOffResult {
		r := oneOffRefusal(reason, msg)
		return &r
	}
	if req.Tier != "" && !agent.Tier(req.Tier).Valid() {
		return refuse(wire.ReasonBadTier, "tier must be light, worker or strongest")
	}
	if req.ExpectedContextWindow < 0 {
		return refuse(wire.ReasonBadWindow, "expected context window must be non-negative")
	}
	if len(req.BlockedBy) > 0 {
		return refuse(wire.ReasonBadBlocker, "a one-off cannot be blocked by a ticket (a ticket may only be blocked by tickets in its own epic); to hold the one-off's work behind an epic, run `gx tickets epic set <epic> --blocked-by <other>` on the epic that should wait")
	}
	return nil
}

// oneOffProject picks the project: the explicit one, else the registered
// project owning Cwd, else scratch. dir is empty when the project is unknown.
func (o *OneOffs) oneOffProject(req wire.OneOffRequest) (project, dir string, err error) {
	dirs, err := tickets.ProjectDirs(o.TicketStore)
	if err != nil {
		return "", "", err
	}
	if req.Project != "" {
		for _, d := range dirs {
			if tickets.ProjectName(d) == req.Project {
				return req.Project, d, nil
			}
		}
		return req.Project, "", nil
	}
	cwd := projects.CanonicalDir(req.Cwd)
	best, bestLen := projects.ScratchProject, -1
	for _, d := range dirs {
		name := tickets.ProjectName(d)
		pf, err := config.ReadProjectFile(d)
		if name == projects.ScratchProject || err != nil || pf.Repo == nil {
			continue
		}
		for _, root := range projectRoots(projects.CanonicalDir(*pf.Repo)) {
			if req.Cwd != "" && within(root, cwd) && len(root) > bestLen {
				best, bestLen = name, len(root)
			}
		}
	}
	for _, d := range dirs {
		if tickets.ProjectName(d) == best {
			return best, d, nil
		}
	}
	return best, "", nil
}

// projectRoots are the directories whose subtree belongs to a project: its
// repo, and for a bare repo (.../x/.bare) the directory holding its worktrees.
func projectRoots(repo string) []string {
	if filepath.Base(repo) == ".bare" {
		return []string{filepath.Dir(repo)}
	}
	return []string{repo}
}

func within(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// defaultOneOffName is the prompt's first words. The ticket number keeps two
// submits of the same prompt apart.
func defaultOneOffName(prompt string) string {
	words := strings.Fields(prompt)
	if len(words) > oneOffNameWords {
		words = words[:oneOffNameWords]
	}
	return oneoff.Slug(strings.Join(words, " "))
}

// The epics holding one-off tickets: every ticket in OneOffsEpic is a one-off,
// whoever wrote it. OneOffsArchivedEpic holds old archived ones; nothing new
// goes there.
const (
	OneOffsEpic         = tickets.OneOffsEpic
	OneOffsArchivedEpic = tickets.ArchivedOneOffsEpic
)

// writeOneOffTicket adds the ticket to the shared one-offs epic, creating the
// epic as a draft on the first submit. NextTicketID keeps an archived number
// from being reused.
func (o *OneOffs) writeOneOffTicket(projectDir, slug string, tk schema.Ticket, prompt string) (path, id string, err error) {
	epicDir := filepath.Join(projectDir, OneOffsEpic)
	if err := o.Host.EnsureDraftEpic(epicDir); err != nil {
		return "", "", err
	}
	epic, unlock, err := ticketmove.LoadLockedEpic(epicDir)
	if err != nil {
		return "", "", err
	}
	defer unlock()
	id, err = ticketmove.NextTicketID(*epic, "")
	if err != nil {
		return "", "", err
	}
	tk.ID = schema.TicketID(id)
	tk.StampCreated(time.Now(), tickets.Address{Project: tickets.ProjectName(projectDir), Epic: OneOffsEpic, ID: id}.String())
	out, err := schema.MarshalTicket(tk, "\n"+prompt+"\n")
	if err != nil {
		return "", "", err
	}
	issuesDir := filepath.Join(epicDir, "issues")
	path = filepath.Join(issuesDir, fmt.Sprintf("%s-%s.md", id, slug))
	if !within(issuesDir, path) {
		return "", "", fmt.Errorf("one-off name %q escapes the issues directory", slug)
	}
	// Atomic, so a concurrent store load never reads a half-written ticket.
	if err := fsutil.WriteFileAtomic(path, out); err != nil {
		return "", "", err
	}
	if _, err := schema.ParseTicket(path); err != nil {
		_ = os.Remove(path)
		return "", "", err
	}
	return path, id, nil
}

func (o *OneOffs) handle(w http.ResponseWriter, r *http.Request) {
	var req wire.OneOffRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	res, err := o.Submit(req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	wire.WriteJSON(w, res)
}
