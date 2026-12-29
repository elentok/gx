package diff

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/server/diffcomments"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/diffwire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketgit"
)

// commentBodyMax is above the caps' sum: 100,000 and 10,000 code points at 4
// bytes each, with room for JSON escaping.
const commentBodyMax = 3 << 20

// commentTarget names a Diff target: the key its Comments are stored under,
// and what the label is made of. For two refs, id is "first...second".
type commentTarget struct {
	key, kind, id string
}

// parseCommentTarget reads "<kind>:<id>", or "refs" with the two refs as typed.
// A Queue agent chat is keyed by its run ticket, so the chat and the ticket's
// own page share one list.
func (d *Diff) parseCommentTarget(project, target, first, second string) (commentTarget, bool) {
	t, ok := parseCommentTarget(project, target, first, second)
	if ok && t.kind == "chat" {
		if ref, found := d.Session(t.id); found && ref.RunTicket != "" {
			if addr, err := tickets.ParseAddress(ref.RunTicket, tickets.AddressContext{Project: project}); err == nil && addr.Project == project {
				t.key = diffcomments.TicketKey(project, addr.String())
			}
		}
	}
	return t, ok
}

func parseCommentTarget(project, target, first, second string) (commentTarget, bool) {
	if target == "refs" {
		if first == "" || second == "" {
			return commentTarget{}, false
		}
		return commentTarget{key: diffcomments.RefsKey(project, first, second), kind: "refs", id: first + "..." + second}, true
	}
	kind, id, found := strings.Cut(target, ":")
	if !found || id == "" {
		return commentTarget{}, false
	}
	var key string
	switch kind {
	case "epic":
		key = diffcomments.EpicKey(project, id)
	case "chat":
		key = diffcomments.ChatKey(project, id)
	case "design":
		key = diffcomments.DesignKey(project, id)
	case "ticket":
		key = diffcomments.TicketKey(project, id)
	default:
		return commentTarget{}, false
	}
	return commentTarget{key: key, kind: kind, id: id}, true
}

// commentLabel is the server's own label for a target, never a path: the epic
// address, the refs as typed, or a worktree's branch. A worktree that no longer
// resolves keeps the last good label.
func (d *Diff) commentLabel(project, repo string, t commentTarget) string {
	switch t.kind {
	case "epic", "refs":
		return t.id
	}
	if tg, reason := d.resolveTarget(project, repo, t.kind, t.id); reason == "" && git.SameRepo(repo, tg.dir) {
		if branch := currentBranch(tg.dir); branch != "" {
			return branch
		}
	}
	if last, err := d.Comments.Label(project, t.key); err == nil && last != "" {
		return last
	}
	return d.targetLabel(t.kind, t.id)
}

// AddComment serves the web-only POST /v1/diff/comments.
func (d *Diff) AddComment(w http.ResponseWriter, r *http.Request) {
	var req diffwire.DiffCommentAdd
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, commentBodyMax)).Decode(&req); err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			http.Error(w, "The comment is too large.", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "bad JSON", http.StatusBadRequest)
		return
	}
	repo, ok := d.projectRepo(w, req.Project)
	if !ok {
		return
	}
	t, ok := d.parseCommentTarget(req.Project, req.Target, req.First, req.Second)
	if !ok {
		http.Error(w, "target must be <kind>:<id> or refs with first and second", http.StatusBadRequest)
		return
	}
	saved, err := d.Comments.Add(req.Project, d.commentLabel(req.Project, repo, t), diffcomments.Comment{
		Target: t.key, Path: req.Path, Side: req.Side, StartLine: req.StartLine, EndLine: req.EndLine,
		Quoted: req.Quoted, Text: req.Text, Commit: req.Commit, Ticket: req.Ticket,
	})
	switch {
	case errors.Is(err, diffcomments.ErrBlank), errors.Is(err, diffcomments.ErrTooManyLines),
		errors.Is(err, diffcomments.ErrQuotedTooLong), errors.Is(err, diffcomments.ErrTextTooLong):
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	case err != nil:
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	d.Publish(wire.Event{Type: diffwire.EventCommentsChanged, Address: req.Project, Target: t.key})
	wire.WriteJSON(w, diffwire.DiffComment(saved))
}

// ListComments serves GET /v1/diff/comments?project=&target=[&first=&second=]. It
// lists the target's own key, and for an epic also the keys of its done, open
// and cancelled tickets (each target's label is its ticket).
func (d *Diff) ListComments(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	project := q.Get("project")
	repo, ok := d.projectRepo(w, project)
	if !ok {
		return
	}
	t, ok := d.parseCommentTarget(project, q.Get("target"), q.Get("first"), q.Get("second"))
	if !ok {
		http.Error(w, "target must be <kind>:<id> or refs with first and second", http.StatusBadRequest)
		return
	}
	// A gone Queue agent chat shows its notice with no list: its Comments
	// sit on the ticket and the Epic range.
	if t.kind == "chat" && t.key != diffcomments.ChatKey(project, t.id) {
		if _, reason := d.resolveTarget(project, repo, t.kind, t.id); reason != "" {
			wire.WriteJSON(w, diffwire.DiffComments{Targets: []diffwire.DiffCommentTarget{}})
			return
		}
	}
	keys := []string{t.key}
	if t.kind == "epic" {
		keys = append(keys, d.epicTicketKeys(project, t.id)...)
	}
	var out diffwire.DiffComments
	for i, key := range keys {
		tg, err := d.targetFor(project, key)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if i > 0 && len(tg.Comments) == 0 {
			continue
		}
		out.Targets = append(out.Targets, tg)
	}
	wire.WriteJSON(w, out)
}

func (d *Diff) targetFor(project, key string) (diffwire.DiffCommentTarget, error) {
	list, label, err := d.Comments.Target(project, key)
	if err != nil {
		return diffwire.DiffCommentTarget{}, err
	}
	tg := diffwire.DiffCommentTarget{Key: key, Label: label, Comments: make([]diffwire.DiffComment, len(list))}
	for i, c := range list {
		tg.Comments[i] = diffwire.DiffComment(c)
	}
	return tg, nil
}

// epicTicketKeys are the Comment keys of the epic's tickets whose Comments the
// epic list shows. A claimed or paused ticket is listed only on its own
// worktree page.
func (d *Diff) epicTicketKeys(project, epicName string) []string {
	epics, err := d.Epics(project)
	if err != nil {
		return nil
	}
	// The Diff page sends the project-qualified epic address.
	epicName = strings.TrimPrefix(epicName, project+":")
	var keys []string
	for _, e := range epics {
		if e.Name != epicName {
			continue
		}
		for _, tk := range e.Tickets {
			switch schema.Status(tk.Status) {
			case schema.StatusDone, schema.StatusOpen, schema.StatusCancelled:
				addr := tickets.Address{Project: project, Epic: epicName, ID: tk.Identifier}
				keys = append(keys, diffcomments.TicketKey(project, addr.String()))
			}
		}
	}
	return keys
}

// projectRepo is repoDir for a project that is not in the query.
func (d *Diff) projectRepo(w http.ResponseWriter, project string) (string, bool) {
	if project == "" {
		http.Error(w, "project is required", http.StatusBadRequest)
		return "", false
	}
	dir := ticketgit.ProjectRepoRoot(d.TicketStore, project)
	if dir == "" {
		http.Error(w, "unknown project or project has no repo: "+project, http.StatusNotFound)
		return "", false
	}
	return dir, true
}
