package triage

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/tickets"
)

// Verdicts a Verify session may store.
const (
	VerdictRelevant = "relevant"
	VerdictFixed    = "fixed"
	VerdictObsolete = "obsolete"
)

// EpicActions are the plan actions whose row goes to an epic; a merge may only
// target a row with one of them.
var EpicActions = []string{ActionReady, ActionBacklog}

var planActions = []string{ActionReady, ActionBacklog, "merge", ActionClose, "keep"}

// ErrAlreadyApproved is returned by Approve when the step is past approve.
var ErrAlreadyApproved = errors.New("already approved")

// PhaseError is returned when an operation is not allowed at the stored step
// or in the row's state.
type PhaseError struct{ Msg string }

func (e *PhaseError) Error() string { return e.Msg }

func phaseErr(format string, args ...any) error {
	return &PhaseError{Msg: fmt.Sprintf(format, args...)}
}

// Verdict is what a Verify session saves for one row.
type Verdict struct {
	Address              string
	Verdict              string // empty counts as relevant
	Evidence             string
	Files                []string
	Questions            []Question
	SuggestedDestination string
	// Gone marks a follow-up already closed or moved out by someone else.
	Gone bool
}

// modify runs fn on the record under the folder lock and saves the result.
// fn runs before the revision check, so a phase refusal ("already approved")
// wins over a stale one. rec is returned with its new revision.
func (s *Store) modify(id string, revision int, fn func(*Record) error) (*Record, error) {
	unlock, err := s.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()

	rec, err := s.Load(id)
	if err != nil {
		return nil, err
	}
	if rec == nil {
		return nil, fmt.Errorf("triage %s not found", id)
	}
	if rec.State != StateLive {
		return nil, phaseErr("triage %s is %s", id, rec.State)
	}
	if err := fn(rec); err != nil {
		return nil, err
	}
	if rec.Revision != revision {
		return nil, ErrStaleRevision
	}
	finishIfDone(rec, s.projectDir)
	if err := s.saveLocked(rec); err != nil {
		return nil, err
	}
	return rec, nil
}

func (r *Record) row(address string) (*Row, error) {
	for i := range r.Rows {
		if r.Rows[i].Address == address {
			return &r.Rows[i], nil
		}
	}
	return nil, fmt.Errorf("no row %q in triage %s", address, r.ID)
}

func (r *Row) gone() bool { return r.Write == WriteGone }

// FirstAddress is the first ticket the row became, or "".
func (r *Row) FirstAddress() string {
	if len(r.NewAddresses) > 0 {
		return r.NewAddresses[0]
	}
	return ""
}

// LoadEpics loads the project's live epics, plus the archived ones when one of
// newAddresses is in no live epic: a ready epic can be merged and archived while
// its Triage is still live. Archived epics come first, so a reader that lets the
// last match win prefers the live one.
func LoadEpics(projectDir string, newAddresses []string) ([]tickets.Epic, error) {
	live, err := tickets.Load(projectDir)
	if err != nil {
		return nil, err
	}
	missing := slices.ContainsFunc(newAddresses, func(s string) bool {
		a, err := tickets.ParseAddress(s, tickets.AddressContext{})
		return err == nil && !tickets.HasTicket(live, a)
	})
	if !missing {
		return live, nil
	}
	archived, err := tickets.LoadArchived(projectDir)
	if err != nil {
		return nil, err
	}
	return append(archived, live...), nil
}

// complete reports whether every ticket the row became exists and its
// follow-up is archived. A row that became no tickets is complete as written.
func (r *Row) complete(epics []tickets.Epic) bool {
	if len(r.NewAddresses) == 0 {
		return true
	}
	from, err := tickets.ParseAddress(r.Address, tickets.AddressContext{})
	if err != nil {
		return true
	}
	if !followUpArchived(epics, from) && !movedIntoNew(epics, from, r.NewAddresses) {
		return false
	}
	for _, s := range r.NewAddresses {
		a, err := tickets.ParseAddress(s, tickets.AddressContext{})
		if err != nil || !tickets.HasTicket(epics, a) {
			return false
		}
	}
	return true
}

// LiveFollowUp is the follow-up still in the live follow-ups epic under from's
// id, or nil. It wins over any archived ticket that records the same address,
// since a closed follow-up's address can be held again. An epic of that name
// under .archive is not the live one.
func LiveFollowUp(epics []tickets.Epic, from tickets.Address) *tickets.Ticket {
	for _, e := range epics {
		if e.Name != tickets.FollowUpsEpic || filepath.Base(filepath.Dir(e.Path)) == filepath.Base(tickets.ArchiveDir("")) {
			continue
		}
		for i, t := range e.Tickets {
			if t.Identifier == from.ID && (len(t.OriginalAddress) == 0 || tickets.IsOriginal(t, from)) {
				return &e.Tickets[i]
			}
		}
	}
	return nil
}

// followUpArchived reports whether the follow-up sits in follow-ups-archived,
// under its own id or as the original of a moved ticket.
func followUpArchived(epics []tickets.Epic, from tickets.Address) bool {
	if LiveFollowUp(epics, from) != nil {
		return false
	}
	for _, e := range epics {
		if e.Name != tickets.ArchivedFollowUpsEpic {
			continue
		}
		for _, t := range e.Tickets {
			if t.Identifier == from.ID || tickets.IsOriginal(t, from) {
				return true
			}
		}
	}
	return false
}

// movedIntoNew reports whether the follow-up was moved (not archived): one of
// the row's new tickets, outside follow-ups, carries it as its original
// address. This is how a row moved into a backlog or a map epic finishes.
func movedIntoNew(epics []tickets.Epic, from tickets.Address, newAddresses []string) bool {
	for _, s := range newAddresses {
		a, err := tickets.ParseAddress(s, tickets.AddressContext{})
		if err != nil || a.Epic == tickets.FollowUpsEpic || a.Epic == tickets.ArchivedFollowUpsEpic {
			continue
		}
		for _, e := range epics {
			if e.Name != a.Epic {
				continue
			}
			for _, t := range e.Tickets {
				if t.Identifier == a.ID && len(t.OriginalAddress) > 0 && tickets.IsOriginal(t, from) {
					return true
				}
			}
		}
	}
	return false
}

func requireStep(rec *Record, what string, steps ...string) error {
	if rec.LegacyWrite() {
		return phaseErr("%s is not allowed: this is a version 1 triage left at write; only abandon works", what)
	}
	if !slices.Contains(steps, rec.Step) {
		return phaseErr("%s is not allowed at step %s", what, rec.Step)
	}
	return nil
}

// PendingVerdicts lists the rows with no verdict that are not gone.
func (r *Record) PendingVerdicts() []Row {
	var out []Row
	for _, row := range r.Rows {
		if row.Verdict == "" && !row.gone() {
			out = append(out, row)
		}
	}
	return out
}

// planPending reports whether a row that is not gone still has no plan.
func (r *Record) planPending() bool {
	for _, row := range r.Rows {
		if !row.gone() && row.Plan == nil {
			return true
		}
	}
	return false
}

// SaveVerdict stores one row's verdict during Verify. When the last row has a
// verdict (or is gone) the step moves to route.
func (s *Store) SaveVerdict(id string, revision int, v Verdict) (*Record, error) {
	return s.modify(id, revision, func(rec *Record) error {
		if err := requireStep(rec, "verdict save", tickets.StepVerify); err != nil {
			return err
		}
		row, err := rec.row(v.Address)
		if err != nil {
			return err
		}
		if v.Gone {
			row.Write = WriteGone
		} else {
			switch v.Verdict {
			case "":
				v.Verdict = VerdictRelevant
			case VerdictRelevant, VerdictFixed, VerdictObsolete:
			default:
				return phaseErr("unknown verdict %q", v.Verdict)
			}
			row.Verdict = v.Verdict
			for _, q := range v.Questions {
				switch q.Kind {
				case QuestionDecide, QuestionAsk, QuestionDesign:
				default:
					return phaseErr("question %s has kind %q: want decide, ask or design", q.ID, q.Kind)
				}
				if q.Kind == QuestionAsk && (len(q.Options) < minOptions || len(q.Options) > maxOptions) {
					return phaseErr("ask question %s needs %d to %d options, got %d", q.ID, minOptions, maxOptions, len(q.Options))
				}
			}
			row.Evidence = v.Evidence
			row.Files = v.Files
			row.Questions = v.Questions
			row.SuggestedDestination = v.SuggestedDestination
		}
		if len(rec.PendingVerdicts()) == 0 {
			rec.Step = tickets.StepRoute
		}
		return nil
	})
}

// SavePlan stores plan rows during Route, and marks rows found gone. Plan rows
// for gone rows are left out. When every row that is not gone has a plan the
// step moves to questions.
func (s *Store) SavePlan(id string, revision int, plan []PlanRow, gone []string) (*Record, error) {
	return s.modify(id, revision, func(rec *Record) error {
		if err := requireStep(rec, "plan save", tickets.StepRoute); err != nil {
			return err
		}
		for _, addr := range gone {
			row, err := rec.row(addr)
			if err != nil {
				return err
			}
			row.Write = WriteGone
			row.Plan = nil
		}
		for _, p := range plan {
			row, err := rec.row(p.RowID)
			if err != nil {
				return err
			}
			if !slices.Contains(planActions, p.Action) {
				return phaseErr("unknown plan action %q", p.Action)
			}
			if row.gone() {
				continue
			}
			if err := checkQuestions(row, p); err != nil {
				return err
			}
			if p.Action == ActionReady {
				if p.Fallback == "" {
					p.Fallback = row.Fallback
				}
				if p.Fallback == "" && slices.ContainsFunc(p.Questions, func(q Question) bool { return q.Kind == QuestionAsk }) {
					return phaseErr("row %s: a ready row with an ask question needs a fallback backlog", p.RowID)
				}
			}
			if p.Action == ActionBacklog {
				if p.Destination == "" {
					return phaseErr("row %s: a row to a backlog needs the backlog name", p.RowID)
				}
				if err := rec.checkBacklogCap(s.projectDir, p.Destination); err != nil {
					return err
				}
			}
			if p.Fallback != "" {
				row.Fallback = p.Fallback
			}
			p := p
			row.Plan = &p
		}
		if !rec.planPending() {
			rec.assignGroups()
			rec.Step = tickets.StepQuestions
		}
		return nil
	})
}

// SetPerson replaces a row's person fields. Allowed only at step questions.
func (s *Store) SetPerson(id string, revision int, address string, f PersonFields) (*Record, error) {
	return s.modify(id, revision, func(rec *Record) error {
		if err := requireStep(rec, "person fields", tickets.StepQuestions); err != nil {
			return err
		}
		row, err := rec.row(address)
		if err != nil {
			return err
		}
		if row.gone() {
			return phaseErr("row %s is gone", address)
		}
		if f.Action != "" && !slices.Contains(planActions, f.Action) {
			return phaseErr("unknown action %q", f.Action)
		}
		prev := row.Person
		row.Person = f
		if action, dest := row.Effective(); action == "merge" {
			if err := rec.checkMergeTarget(row.Address, dest); err != nil {
				row.Person = prev
				return err
			}
		}
		if action, _ := row.Effective(); action != ActionReady && row.Group != "" {
			rec.dissolveGroup(row.Group)
		}
		return nil
	})
}

// Effective is the action and destination a row would be written with: the
// person's choice over the plan's, Keep for later over both.
func (r *Row) Effective() (action, dest string) {
	if r.Plan != nil {
		action, dest = r.Plan.Action, r.Plan.Destination
	}
	if r.Person.Action != "" {
		action = r.Person.Action
	}
	if r.Person.Destination != "" {
		dest = r.Person.Destination
	}
	if r.Person.KeepForLater {
		action = "keep"
	}
	return action, dest
}

// checkMergeTarget accepts only another row, not gone, whose action is ready
// or map.
func (r *Record) checkMergeTarget(from, target string) error {
	if target == from {
		return phaseErr("row %s cannot merge into itself", from)
	}
	row, err := r.row(target)
	if err != nil || row.gone() {
		return phaseErr("merge target %q is not a row of this triage", target)
	}
	if action, _ := row.Effective(); !slices.Contains(EpicActions, action) {
		return phaseErr("merge target %s is %s, not a ready or map epic", target, action)
	}
	return nil
}

// MergeOrphans lists the rows set to merge into a row that no longer is a
// ready or map epic.
func (r *Record) MergeOrphans() []string {
	var out []string
	for _, row := range r.Rows {
		if action, dest := row.Effective(); action == "merge" && !row.gone() && r.checkMergeTarget(row.Address, dest) != nil {
			out = append(out, row.Address)
		}
	}
	return out
}

// AllQuestions is the verdict's questions plus the plan's. A plan question
// replaces the verdict's of the same id: the plan words the final question and
// gives its options and recommendation.
func (r *Row) AllQuestions() []Question {
	qs := append([]Question{}, r.Questions...)
	if r.Plan != nil {
		for _, q := range r.Plan.Questions {
			if i := slices.IndexFunc(qs, func(o Question) bool { return o.ID == q.ID }); i >= 0 {
				qs[i] = q
			} else {
				qs = append(qs, q)
			}
		}
	}
	return qs
}

// AskedQuestions is AllQuestions without the design ones. A design question
// travels with its ticket into the map epic: the person is never asked it, and
// it neither counts as open nor blocks Approve.
func (r *Row) AskedQuestions() []Question {
	return slices.DeleteFunc(r.AllQuestions(), func(q Question) bool { return q.Kind == QuestionDesign })
}

// Question option limits: an ask question is a pick from a short list.
const (
	minOptions = 2
	maxOptions = 4
)

// checkQuestions refuses a plan row whose questions the person could not answer
// from the Questions view: every verdict question must come back in the plan, and
// every ask question needs 2 to 4 distinct options and a recommended default
// that is one of them. A design or decide question follows the same rule only
// when it sends options or a recommendation.
func checkQuestions(row *Row, p PlanRow) error {
	for _, vq := range row.Questions {
		if !slices.ContainsFunc(p.Questions, func(q Question) bool { return q.ID == vq.ID }) {
			return phaseErr("row %s: verdict question %s is not in the plan; repeat it with its options and a default", p.RowID, vq.ID)
		}
	}
	for _, q := range p.Questions {
		if err := checkOptions("row "+p.RowID, q); err != nil {
			return err
		}
	}
	return nil
}

// OpenQuestions counts the unanswered questions of rows that are not gone.
func (r *Record) OpenQuestions() int {
	n := 0
	for _, row := range r.Rows {
		if row.gone() {
			continue
		}
		for _, q := range row.AskedQuestions() {
			if row.Person.Answers[q.ID] == "" {
				n++
			}
		}
	}
	return n
}

// Approve moves the step from questions to write: a compare-and-set on the
// revision. A step past questions is "already approved"; an unchanged step with
// a changed revision is stale. Rows merged into a row that stopped being a
// ready or map epic must be re-pointed first.
func (s *Store) Approve(id string, revision int) (*Record, error) {
	return s.modify(id, revision, func(rec *Record) error {
		if rec.LegacyWrite() {
			return requireStep(rec, "approve")
		}
		switch rec.Step {
		case tickets.StepQuestions:
			if orphans := rec.MergeOrphans(); len(orphans) > 0 {
				return phaseErr("approve is refused: %v merge into a row that is no longer a ready or map epic", orphans)
			}
			if _, open, ok := rec.OpenRound(); ok {
				return phaseErr("approve is refused: %d questions of a saved round are still open", len(open))
			}
			if backlogs := rec.unconfirmedBacklogs(); len(backlogs) > 0 {
				return phaseErr("approve is refused: backlogs %v are not confirmed", backlogs)
			}
			rec.Approved = true
			rec.Step = tickets.StepWrite
			return nil
		case tickets.StepVerify, tickets.StepRoute:
			return phaseErr("approve is not allowed at step %s", rec.Step)
		}
		return ErrAlreadyApproved
	})
}

// WriteRow stores per-row write state during Write. A successful state clears
// the refusal text.
func (s *Store) WriteRow(id string, revision int, address string, state WriteState, newAddresses []string, refusal string) (*Record, error) {
	return s.modify(id, revision, func(rec *Record) error {
		if err := requireStep(rec, "write state", tickets.StepWrite); err != nil {
			return err
		}
		row, err := rec.row(address)
		if err != nil {
			return err
		}
		switch state {
		case WritePending, WriteDone, WriteFailed, WriteGone:
		default:
			return phaseErr("unknown write state %q", state)
		}
		next := *row
		next.NewAddresses = slices.Clone(row.NewAddresses)
		for _, a := range newAddresses {
			if a != "" && !slices.Contains(next.NewAddresses, a) {
				next.NewAddresses = append(next.NewAddresses, a)
			}
		}
		if state == WriteDone && len(next.NewAddresses) > 0 {
			epics, err := LoadEpics(s.projectDir, next.NewAddresses)
			if err != nil {
				return err
			}
			if !next.complete(epics) {
				return phaseErr("row %s is not done: every new ticket must exist and its follow-up must be archived", address)
			}
		}
		row.Write = state
		row.NewAddresses = next.NewAddresses
		row.Refusal = ""
		if state == WriteFailed {
			row.Refusal = refusal
		}
		return nil
	})
}

// SetLastPass stores the last-pass-complete flag during Write.
func (s *Store) SetLastPass(id string, revision int, complete bool) (*Record, error) {
	return s.modify(id, revision, func(rec *Record) error {
		if err := requireStep(rec, "last-pass flag", tickets.StepWrite); err != nil {
			return err
		}
		rec.LastPassComplete = complete
		return nil
	})
}

// RecordEpics adds the ready epic (when non-empty), map epics and backlog epics to
// the record. A ready epic already recorded stays; naming another is refused.
// A backlog must be a saved entry and confirmed (a table entry counts as
// confirmed); it is marked created.
func (s *Store) RecordEpics(id string, revision int, ready string, maps, backlogs []string) (*Record, error) {
	return s.modify(id, revision, func(rec *Record) error {
		if err := requireStep(rec, "epics", tickets.StepWrite); err != nil {
			return err
		}
		for _, name := range backlogs {
			i := slices.IndexFunc(rec.Backlogs, func(a Backlog) bool { return a.Name == name })
			if i < 0 {
				return phaseErr("backlog %q is not in this triage", name)
			}
			if a := rec.Backlogs[i]; a.Source == BacklogAgent && !a.Confirmed {
				return phaseErr("backlog %q is an agent backlog the person has not confirmed", name)
			}
		}
		for _, name := range backlogs {
			i := slices.IndexFunc(rec.Backlogs, func(a Backlog) bool { return a.Name == name })
			rec.Backlogs[i].Created = true
		}
		if ready != "" {
			if rec.ReadyEpic != "" && rec.ReadyEpic != ready {
				return phaseErr("the ready epic is already %s", rec.ReadyEpic)
			}
			rec.ReadyEpic = ready
		}
		for _, m := range maps {
			if !slices.Contains(rec.MapEpics, m) {
				rec.MapEpics = append(rec.MapEpics, m)
			}
		}
		return nil
	})
}

// SaveMoves stores the old-epic move units during Route, each pending. It
// replaces the earlier list. The target backlog must be an epic of the project or
// a backlog entry of the record, and an epic may have one unit.
func (s *Store) SaveMoves(id string, revision int, units []MoveUnit) (*Record, error) {
	return s.modify(id, revision, func(rec *Record) error {
		if err := requireStep(rec, "move units", tickets.StepRoute); err != nil {
			return err
		}
		epics, err := tickets.Load(s.projectDir)
		if err != nil {
			return err
		}
		var out []MoveUnit
		for _, u := range units {
			if u.OldEpic == "" || u.Backlog == "" {
				return phaseErr("a move unit needs the old epic and the backlog")
			}
			if slices.ContainsFunc(out, func(o MoveUnit) bool { return o.OldEpic == u.OldEpic }) {
				return phaseErr("old epic %s has two move units", u.OldEpic)
			}
			inRecord := slices.ContainsFunc(rec.Backlogs, func(a Backlog) bool { return a.Name == u.Backlog })
			if !inRecord && !slices.ContainsFunc(epics, func(e tickets.Epic) bool { return e.Name == u.Backlog && e.IsBacklog }) {
				return phaseErr("move unit %s: backlog %q is not a backlog epic or a backlog of this triage", u.OldEpic, u.Backlog)
			}
			if !slices.ContainsFunc(epics, func(e tickets.Epic) bool { return e.Name == u.OldEpic && IsOldEpic(e) }) {
				return phaseErr("move unit %s: not an old Triage epic (a map or loop epic cannot be moved)", u.OldEpic)
			}
			out = append(out, MoveUnit{OldEpic: u.OldEpic, Backlog: u.Backlog, State: MovePending})
		}
		rec.Moves = out
		return nil
	})
}

func (r *Record) move(epic string) *MoveUnit {
	for i := range r.Moves {
		if r.Moves[i].OldEpic == epic {
			return &r.Moves[i]
		}
	}
	return nil
}

// SaveMoveState stores one move unit's state during Write. A failed state keeps
// the error text; any other state clears it.
func (s *Store) SaveMoveState(id string, revision int, epic string, state MoveState, lastError string) (*Record, error) {
	return s.modify(id, revision, func(rec *Record) error {
		if err := requireStep(rec, "move state", tickets.StepWrite); err != nil {
			return err
		}
		u := rec.move(epic)
		if u == nil {
			return fmt.Errorf("no move unit %q in triage %s", epic, rec.ID)
		}
		switch state {
		case MovePending, MoveDone, MoveFailed, MoveKept:
		default:
			return phaseErr("unknown move state %q", state)
		}
		u.State = state
		u.LastError = ""
		if state == MoveFailed {
			u.LastError = lastError
		}
		return nil
	})
}

// failedMove returns the unit named by address when it is failed. ok is false
// when address names no unit.
func (r *Record) failedMove(address string) (u *MoveUnit, ok bool, err error) {
	if u = r.move(address); u == nil {
		return nil, false, nil
	}
	if u.State != MoveFailed {
		return nil, true, phaseErr("move unit %s is %s, not failed", address, u.State)
	}
	return u, true, nil
}

// Retry turns a failed row, or a failed move unit named by its old epic, back
// to pending. Allowed only at step write.
func (s *Store) Retry(id string, revision int, address string) (*Record, error) {
	return s.modify(id, revision, func(rec *Record) error {
		if err := requireStep(rec, "retry", tickets.StepWrite); err != nil {
			return err
		}
		if u, ok, err := rec.failedMove(address); ok {
			if err != nil {
				return err
			}
			u.State = MovePending
			return nil
		}
		row, err := rec.row(address)
		if err != nil {
			return err
		}
		if row.Write != WriteFailed {
			return phaseErr("row %s is %s, not failed", address, row.Write)
		}
		row.Write = WritePending
		return nil
	})
}

// KeepForLater keeps a failed row in follow-ups. Allowed only at step write
// and only while the row has no new address, so a half-moved ticket is never
// called kept.
func (s *Store) KeepForLater(id string, revision int, address string) (*Record, error) {
	return s.modify(id, revision, func(rec *Record) error {
		if err := requireStep(rec, "keep for later", tickets.StepWrite); err != nil {
			return err
		}
		if u, ok, err := rec.failedMove(address); ok {
			if err != nil {
				return err
			}
			u.State = MoveKept
			return nil
		}
		row, err := rec.row(address)
		if err != nil {
			return err
		}
		if row.Write != WriteFailed {
			return phaseErr("row %s is %s, not failed", address, row.Write)
		}
		if moved := row.NewAddresses; len(moved) > 0 {
			return phaseErr("row %s already moved to %s", address, strings.Join(moved, ", "))
		}
		row.Person.KeepForLater = true
		return nil
	})
}

// Abandon ends a live Triage that is not yet at write, or a version 1 Triage
// left at write. It writes nothing to tickets.
func (s *Store) Abandon(id string, revision int) (*Record, error) {
	return s.modify(id, revision, func(rec *Record) error {
		if !rec.LegacyWrite() {
			if err := requireStep(rec, "abandon", tickets.StepVerify, tickets.StepRoute, tickets.StepQuestions); err != nil {
				return err
			}
		}
		rec.State = StateAbandoned
		return nil
	})
}

// finishIfDone makes a live record done when every row and every move unit is
// done, kept or gone and the last pass is complete.
func finishIfDone(rec *Record, projectDir string) {
	if rec.State != StateLive || rec.Step != tickets.StepWrite || !rec.LastPassComplete {
		return
	}
	for _, m := range rec.Moves {
		if m.State != MoveDone && m.State != MoveKept {
			return
		}
	}
	var written []Row
	var newAddresses []string
	for _, row := range rec.Rows {
		if row.Write != WriteDone && !row.Person.KeepForLater && !row.gone() {
			return
		}
		if row.Write == WriteDone && len(row.NewAddresses) > 0 {
			written = append(written, row)
			newAddresses = append(newAddresses, row.NewAddresses...)
		}
	}
	if len(written) > 0 {
		epics, err := LoadEpics(projectDir, newAddresses)
		if err != nil {
			return
		}
		for _, row := range written {
			if !row.complete(epics) {
				return
			}
		}
	}
	rec.State = StateDone
	rec.Step = string(tickets.StepDone)
}
