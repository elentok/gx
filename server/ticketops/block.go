package ticketops

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/elentok/gx/mockapprovals"
	"github.com/elentok/gx/ralphloop"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/mockapprove"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// Block records an agent's report that a sibling ticket blocks its own: an
// iteration.blocked log event and iteration_status blocked. Status, blocked_by,
// the worktree and the session stay as they are, and any refusal writes nothing.
func (o *Ops) Block(req wire.QueueRequest) (wire.QueueResult, error) {
	return o.d.Writer.ResolvedWrite(req, func(ref queue.TicketRef) (wire.QueueResult, error) {
		t, err := schema.ParseTicket(ref.Ticket.Path)
		if err != nil {
			return wire.QueueResult{}, fmt.Errorf("block %s: %w", ref.Addr, err)
		}
		if t.Status != schema.StatusClaimed {
			return queue.Refusal(wire.ReasonNotClaimed, fmt.Sprintf("%s is %s, not claimed", ref.Addr, t.Status)), nil
		}
		if !o.commits(ref, t) {
			return queue.Refusal(wire.ReasonNotCommitting, ref.Addr.String()+" is not a committing iteration ticket"), nil
		}
		run, ok := o.d.Registry.Tracked(ref.Addr.String())
		if !ok || run.Watched {
			return queue.Refusal(wire.ReasonIterationNotLive, "no live iteration for "+ref.Addr.String()), nil
		}
		blocker, res := checkBlocker(ref, t, req.On)
		if res.Refused {
			return res, nil
		}
		res, err = o.checkNothingBuilt(ref, run)
		if err != nil {
			return wire.QueueResult{}, fmt.Errorf("block %s: %w", ref.Addr, err)
		}
		if res.Refused {
			return res, nil
		}

		ev := ticketlog.LogEvent{Type: ticketlog.EventIterationBlocked, Blocker: blocker.String()}
		_, err = ticketlog.AppendLogIf(ref.Ticket.Path, ev, func(events []ticketlog.LogEvent) error {
			if ticketlog.OpenQuestion(events) != nil {
				return errQuestionOpen
			}
			// An event without the status is a report whose second write failed:
			// the retry logs again, so its blocker is the one released on.
			if t.IterationStatus == schema.IterationStatusBlocked && slices.ContainsFunc(events, func(e ticketlog.LogEvent) bool {
				return e.Type == ticketlog.EventIterationBlocked && !e.TS.Before(run.StartedAt)
			}) {
				return errBlockReported
			}
			return nil
		})
		switch {
		case errors.Is(err, errQuestionOpen):
			return queue.Refusal(wire.ReasonQuestionOpen, ref.Addr.String()+" has an open question"), nil
		case errors.Is(err, errBlockReported):
			return queue.Refusal(wire.ReasonBlockReported, ref.Addr.String()+" already has a block report; end your turn"), nil
		case err != nil:
			return wire.QueueResult{}, fmt.Errorf("block %s: %w", ref.Addr, err)
		}
		err = schema.UpdateTicket(ref.Ticket.Path, func(t *schema.Ticket) {
			t.IterationStatus = schema.IterationStatusBlocked
		})
		if err != nil {
			return wire.QueueResult{}, fmt.Errorf("block %s: setting iteration_status: %w", ref.Addr, err)
		}
		o.d.Index.Rescan()
		return wire.QueueResult{}, nil
	})
}

var errBlockReported = errors.New("block already reported")

// mockApproveHandler decodes a mockapprove.Request, which QueueRequest cannot
// carry, and runs the approval.
func mockApproveHandler(o *Ops) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req mockapprove.Request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		res, err := approveMock(o, req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		wire.WriteJSON(w, res)
	}
}

// approveMock records a known difference as approved before the build: one
// "## Mock approvals" line and one mock.approval log event. It refuses when
// the target ticket has a tracked run, or when the caller is the session of
// any tracked run, so a builder cannot approve its own differences. gx never
// reads what the citation says, only that it resolves. Any refusal writes
// nothing. It is a function, not an Ops method, to stay under the method limit.
func approveMock(o *Ops, req mockapprove.Request) (wire.QueueResult, error) {
	return o.d.Writer.ResolvedWrite(wire.QueueRequest{Address: req.Address}, func(ref queue.TicketRef) (wire.QueueResult, error) {
		if req.Question != 0 {
			return approveByAnswer(o, ref, req)
		}
		for _, f := range []struct{ name, value string }{
			{"--mock", req.Mock}, {"--state", req.State}, {"--part", req.Part}, {"--property", req.Property},
		} {
			if strings.TrimSpace(f.value) == "" {
				return queue.Refusal(mockapprove.ReasonFields, f.name+" is required"), nil
			}
		}
		if res := checkApprover(o, ref.Addr.String(), req.CallerSession); res.Refused {
			return res, nil
		}
		citation, res, err := resolveCitation(o, ref, req)
		if err != nil {
			return wire.QueueResult{}, fmt.Errorf("mock-approve %s: %w", ref.Addr, err)
		}
		if res.Refused {
			return res, nil
		}
		mock := req.Mock
		if !filepath.IsAbs(mock) {
			mock = filepath.Join(ref.ProjectDir, mock)
		}
		a := mockapprovals.Approval{Mock: mock, State: req.State, Part: req.Part, Property: req.Property, Citation: citation}
		switch err := mockapprovals.Write(ref.Ticket.Path, a, ticketlog.SourceCLI); {
		case errors.Is(err, mockapprovals.ErrDuplicate):
			return queue.Refusal(mockapprove.ReasonDup, err.Error()), nil
		case err != nil:
			return wire.QueueResult{}, fmt.Errorf("mock-approve %s: %w", ref.Addr, err)
		}
		o.d.Index.Rescan()
		return wire.QueueResult{}, nil
	})
}

// checkAskKey refuses a fork-chain question, and one whose difference or unit
// key names nothing the ticket has or that the Person already declined. A refusal is typed and
// writes nothing.
func checkAskKey(ref queue.TicketRef, q ticketlog.Question, events []ticketlog.LogEvent) error {
	if q.Difference == "" && q.Unit == "" && !q.Fork {
		return nil
	}
	body, err := os.ReadFile(ref.Ticket.Path)
	if err != nil {
		return err
	}
	return mockapprovals.CheckAsk(ref.ProjectDir, string(body), q, events)
}

// askKeyRefusal maps a CheckAsk error to its refusal; ok is false for any
// other error.
func askKeyRefusal(err error) (wire.QueueResult, bool) {
	switch {
	case errors.Is(err, mockapprovals.ErrDeclined):
		return queue.Refusal(mockapprove.ReasonAskDeclined, err.Error()), true
	case errors.Is(err, mockapprovals.ErrUnknownDifference), errors.Is(err, mockapprovals.ErrDifferenceWaits),
		errors.Is(err, mockapprovals.ErrUnknownUnit), errors.Is(err, mockapprovals.ErrBothKeys),
		errors.Is(err, mockapprovals.ErrNoPictures), errors.Is(err, mockapprovals.ErrForkQuestion):
		return queue.Refusal(mockapprove.ReasonAskKey, err.Error()), true
	}
	return wire.QueueResult{}, false
}

// approveByAnswer approves a difference, or removes a unit, backed by the
// Person's answer to question req.Question. The answer is the proof, so the
// field, citation and approver checks do not apply.
func approveByAnswer(o *Ops, ref queue.TicketRef, req mockapprove.Request) (wire.QueueResult, error) {
	run := mockapprovals.ApproveAnswer
	if req.RemoveUnit {
		run = mockapprovals.RemoveUnit
	}
	reasons := map[error]string{
		mockapprovals.ErrNoAnswer:     mockapprove.ReasonNoAnswer,
		mockapprovals.ErrNotApproval:  mockapprove.ReasonNotApproval,
		mockapprovals.ErrNoDifference: mockapprove.ReasonNoDifference,
		mockapprovals.ErrUnknownUnit:  mockapprove.ReasonNoDifference,
		mockapprovals.ErrUsed:         mockapprove.ReasonUsed,
		mockapprovals.ErrNotPerson:    mockapprove.ReasonNotPerson,
		mockapprovals.ErrDuplicate:    mockapprove.ReasonDup,
	}
	err := run(ref.Ticket.Path, req.Question)
	for sentinel, reason := range reasons {
		if errors.Is(err, sentinel) {
			return queue.Refusal(reason, err.Error()), nil
		}
	}
	if err != nil {
		return wire.QueueResult{}, fmt.Errorf("mock-approve %s: %w", ref.Addr, err)
	}
	o.d.Index.Rescan()
	return wire.QueueResult{}, nil
}

// checkApprover refuses an approval from inside a run. An empty caller id is
// "cannot tell": it refuses nothing by itself.
func checkApprover(o *Ops, target, caller string) wire.QueueResult {
	if _, ok := o.d.Registry.Tracked(target); ok {
		return queue.Refusal(mockapprove.ReasonRunning,
			target+" has a tracked run, so gx cannot tell whether the caller is the agent building it; approve before the run starts or after it ends")
	}
	if caller == "" {
		return wire.QueueResult{}
	}
	for _, run := range o.d.Registry.List() {
		ids := []string{run.Session.SessionID}
		if t, err := schema.ParseTicket(run.TicketPath); err == nil {
			ids = append(ids, t.SessionIDs...)
		}
		if slices.Contains(ids, caller) {
			return queue.Refusal(mockapprove.ReasonCaller,
				fmt.Sprintf("the caller's session belongs to the run of %s: a running agent cannot approve a difference", run.Address))
		}
	}
	return wire.QueueResult{}
}

// resolveCitation checks the citation exists and returns its line text.
func resolveCitation(o *Ops, ref queue.TicketRef, req mockapprove.Request) (string, wire.QueueResult, error) {
	refuse := func(msg string) (string, wire.QueueResult, error) {
		return "", queue.Refusal(mockapprove.ReasonCitation, msg), nil
	}
	spec := req.CiteSpec != "" || req.CiteHeading != ""
	switch {
	case req.CiteTicket != "" && spec:
		return refuse("cite a ticket or a spec heading, not both")
	case req.CiteTicket != "":
		cited, ok, err := o.d.Writer.FindTicket(req.CiteTicket)
		if err != nil || !ok {
			return refuse("no ticket " + req.CiteTicket)
		}
		if schema.Status(cited.Ticket.Status) != schema.StatusDone {
			return refuse(cited.Addr.String() + " is not done, so it cannot back an approval")
		}
		return "ticket " + cited.Addr.String(), wire.QueueResult{}, nil
	case req.CiteSpec == "" || req.CiteHeading == "":
		return refuse("a citation needs --cite-ticket, or --cite-spec with --cite-heading")
	}
	if !filepath.IsLocal(req.CiteSpec) {
		return refuse(req.CiteSpec + " is not a path inside the project")
	}
	raw, err := os.ReadFile(filepath.Join(ref.ProjectDir, req.CiteSpec))
	if err != nil {
		return refuse("cannot read spec " + req.CiteSpec)
	}
	re := regexp.MustCompile(`(?m)^#+[ \t]+` + regexp.QuoteMeta(strings.TrimSpace(req.CiteHeading)) + `[ \t]*$`)
	if !re.Match(raw) {
		return refuse(fmt.Sprintf("%s has no heading %q", req.CiteSpec, req.CiteHeading))
	}
	return "spec " + req.CiteSpec + "#" + req.CiteHeading, wire.QueueResult{}, nil
}

// commits reports whether the ticket's iteration is one that lands commits: it
// runs on its own iteration branch and is expected to leave some there.
func (o *Ops) commits(ref queue.TicketRef, t schema.Ticket) bool {
	if t.IsCommitless() || ref.Addr.Epic == queue.OneOffsEpic {
		return false
	}
	mode := o.d.Landing.IterationModeFor(ref.Addr, ref.Ticket)
	return !mode.Commitless && !mode.Feature
}

// checkBlocker resolves on to a ticket that may be added to ref's blocked_by.
func checkBlocker(ref queue.TicketRef, t schema.Ticket, on string) (tickets.Address, wire.QueueResult) {
	refuse := func(reason, message string) (tickets.Address, wire.QueueResult) {
		return tickets.Address{}, queue.Refusal(reason, message)
	}
	if on == "" {
		return refuse(wire.ReasonBlockerRequired, "--on is required: the address of the blocking ticket")
	}
	addr, err := tickets.ParseAddress(on, tickets.AddressContext{Project: ref.Addr.Project, Epic: ref.Addr.Epic})
	if err != nil {
		return refuse(wire.ReasonInvalidAddress, err.Error())
	}
	if addr == ref.Addr {
		return refuse(wire.ReasonBlockerSelf, "a ticket cannot be blocked by itself")
	}
	if addr.Project != ref.Addr.Project || addr.Epic != ref.Addr.Epic {
		return refuse(wire.ReasonBlockerOtherEpic, fmt.Sprintf("%s is in another epic; blocked_by names only tickets of its own epic", addr))
	}
	i := slices.IndexFunc(ref.Epic.Tickets, func(s tickets.Ticket) bool { return s.Identifier == addr.ID })
	if i < 0 {
		return refuse(wire.ReasonBlockerUnknown, "no ticket "+addr.String())
	}
	switch schema.Status(ref.Epic.Tickets[i].Status) {
	case schema.StatusDone:
		return refuse(wire.ReasonBlockerDone, addr.String()+" has landed: update your branch and carry on")
	case schema.StatusCancelled:
		return refuse(wire.ReasonBlockerCancelled, addr.String()+" is cancelled, so it cannot block")
	}
	if slices.ContainsFunc(t.BlockedBy, func(id schema.TicketID) bool { return tickets.PadID(string(id)) == addr.ID }) {
		return refuse(wire.ReasonAlreadyBlockedBy, addr.String()+" is already in blocked_by")
	}
	t.BlockedBy = append(slices.Clone(t.BlockedBy), schema.TicketID(addr.ID))
	if err := tickets.CheckBlockedByWrite(ref.Ticket.Path, t); err != nil {
		return refuse(wire.ReasonBlockedByCycle, err.Error())
	}
	return addr, wire.QueueResult{}
}

// checkNothingBuilt refuses an iteration holding work, since releasing the claim
// removes its worktree. HEAD is counted as well as the branch, for commits made
// on a detached HEAD, without moving the branch as a finish does.
func (o *Ops) checkNothingBuilt(ref queue.TicketRef, run runs.TrackedRun) (wire.QueueResult, error) {
	d := o.d.Launch.HostingDeps(ref.Addr)
	wt, err := ralphloop.ResumeIteration(d, ralphloop.OneIteration{RepoDir: run.Repo, Epic: ref.Addr.Epic, Ticket: ref.Ticket}, run.Base)
	if err != nil {
		return wire.QueueResult{}, err
	}
	for _, tip := range []string{"HEAD", wt.Branch} {
		ahead, err := d.CommitsAhead(wt.Path, wt.Base(), tip)
		if err != nil {
			return wire.QueueResult{}, fmt.Errorf("counting commits on %s: %w", tip, err)
		}
		if ahead > 0 {
			return queue.Refusal(wire.ReasonIterationHasCommits,
				fmt.Sprintf("the iteration has %d commit(s); finish, fork or ask instead", ahead)), nil
		}
	}
	dirty, err := d.UncommittedChanges(wt.Path)
	if err != nil {
		return wire.QueueResult{}, fmt.Errorf("reading uncommitted changes: %w", err)
	}
	if len(dirty) == 0 {
		return wire.QueueResult{}, nil
	}
	files := make([]string, len(dirty))
	for i, c := range dirty {
		files[i] = c.Path
	}
	return queue.Refusal(wire.ReasonWorktreeDirty,
		"the iteration worktree has uncommitted changes: "+strings.Join(files, ", ")), nil
}
