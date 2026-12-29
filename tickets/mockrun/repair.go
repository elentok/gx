package mockrun

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/mockapprovals"
	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/mocklater"
	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/mockresults"
	"github.com/elentok/gx/tickets/mockreview"
)

// RepairOptions are one repair of a stored mock state. TicketPath, ProjectDir,
// Browser and Out are as Options.
type RepairOptions struct {
	Options
	Mock, State string
	// Proofs are `<state> | <part> | <property>=<proof>` values, the proof being
	// one of proofForms.
	Proofs []string
	// FindTicket loads the ticket a `ticket` proof names and says whether its
	// epic is a map. The caller sets it: the lookup lives in cmd.
	FindTicket func(addr string) (t tickets.Ticket, inMap bool, err error)
}

// Repair takes the state again from the built page, once every difference that
// it finds on the whole stored state has a proof. It writes no result and no
// review data for the compare. It refuses a state with a part still to be built
// or that the ticket does not check, a state that changed during the run, and a
// new picture that drops a part the Person did not remove. It reads Prepare,
// Start and Compare of d. The mock is untouched on any error.
func Repair(ctx context.Context, o RepairOptions, d Deps) error {
	mock := mockresults.Resolve(o.ProjectDir, o.Mock)
	epicDir := filepath.Dir(filepath.Dir(o.TicketPath))
	epic := tickets.LoadEpicAt(epicDir).Tickets
	removals, err := mockapprovals.LoadRemovals(epicDir, epic)
	if err != nil {
		return err
	}
	if err := o.checkLaterParts(mock, removals); err != nil {
		return err
	}
	compared := stateHash(mock, o.State)
	unit, err := o.checkedUnit(mock)
	if err != nil {
		return err
	}
	removed := o.removedParts(removals, mock)
	// Before the build, which takes minutes and may wait on other fixture runs.
	if err := o.checkProofsBeforeCompare(mock); err != nil {
		return err
	}
	if err := d.Prepare(ctx, o.Browser.Dir); err != nil {
		return fmt.Errorf("the repair could not start: %w", err)
	}
	found, err := o.compare(ctx, d, unit, removed)
	if err != nil {
		return err
	}
	// The write checks this too, but the checks before it read the mock again, and
	// would blame an edit made during the compare on the build.
	if stateHash(mock, o.State) != compared {
		return mockcapture.StateChanged(o.State)
	}
	proofs, err := o.checkProofs(mock, found)
	if err != nil {
		return err
	}
	address, err := o.address(epic)
	if err != nil {
		return err
	}
	var fixed []mockapprovals.Approval
	for _, f := range found {
		fixed = append(fixed, o.approval(mock, f))
	}
	return o.replace(ctx, d, mock, compared, epic, removals, fixed, func(done mockcapture.Repaired) error {
		return o.record(epicDir, address, mock, proofs, done)
	})
}

// stateHash is the state as a result binds to it, with no part left out.
func stateHash(mock, state string) string {
	return mockresults.Hashes{}.Of(mock, state, false, nil)
}

// Update takes the state again from the built page after the Person kept its
// differences in the mock review: it needs no proof and keeps no repair record,
// which would hold the review open. It runs in a worktree that is already
// prepared. A state with a part still to be built is left untouched, with no
// error.
func Update(ctx context.Context, o RepairOptions, differences []mockapprovals.Approval, d Deps) error {
	mock := mockresults.Resolve(o.ProjectDir, o.Mock)
	compared := stateHash(mock, o.State)
	epicDir := filepath.Dir(filepath.Dir(o.TicketPath))
	epic := tickets.LoadEpicAt(epicDir).Tickets
	removals, err := mockapprovals.LoadRemovals(epicDir, epic)
	if err != nil {
		return err
	}
	if _, parts, err := o.laterParts(mock, removals); err != nil || len(parts) > 0 {
		return err
	}
	return o.replace(ctx, d, mock, compared, epic, removals, differences, nil)
}

// replace takes the state again and drops what was said about the old one: the
// review's measurements of the state and the ticket approvals of differences.
// compared is the stateHash that the differences were read against.
func (o RepairOptions) replace(
	ctx context.Context, d Deps, mock, compared string, epic []tickets.Ticket,
	removals mockapprovals.Removals, differences []mockapprovals.Approval, record func(mockcapture.Repaired) error,
) error {
	repair := d.Repair
	if repair == nil {
		repair = mockcapture.Repair
	}
	req := mockcapture.RepairRequest{
		Mock: mock, State: o.State, StateHash: compared, StartFixture: d.Start, MayDrop: o.removedParts(removals, mock), Record: record,
	}
	if err := repair(ctx, o.Browser, req, o.Out); err != nil {
		return err
	}
	err := mockreview.Update(filepath.Dir(filepath.Dir(o.TicketPath)), func(review *mockreview.Data) error {
		review.DropState(mock, o.State)
		return nil
	})
	if err != nil {
		return fmt.Errorf("the mock is repaired, but the review still has its differences: %w", err)
	}
	// The repair fixed every difference, so no ticket's approval of one holds.
	for _, t := range epic {
		for _, a := range differences {
			if err := mockapprovals.Remove(t.Path, a); err != nil {
				return fmt.Errorf("the mock is repaired, but an approval stays on %s: %w", t.Path, err)
			}
		}
	}
	return nil
}

func (o RepairOptions) address(epic []tickets.Ticket) (string, error) {
	for _, t := range epic {
		if filepath.Base(t.Path) == filepath.Base(o.TicketPath) {
			if a, ok := tickets.AddressOfPath(t.Path, t.DisplayNumber()); ok {
				return a.String(), nil
			}
		}
	}
	return "", fmt.Errorf("%s has no ticket address", o.TicketPath)
}

// record keeps the old state and both pictures, so that the repair can be undone.
func (o RepairOptions) record(epicDir, address, mock string, proofs []mockreview.Proof, done mockcapture.Repaired) error {
	// The time makes the ID and the picture names unique per repair.
	id := "repair-" + done.Time.Format("20060102T150405.000000000")
	r := mockreview.Repair{
		ID: id, Title: fmt.Sprintf("State %q of %s", o.State, filepath.Base(mock)),
		Screen:     mockreview.Screen{File: mock, State: o.State, Width: strconv.Itoa(done.Width)},
		OldSection: done.OldSection, Proofs: proofs,
		Ticket: address, Time: done.Time, Commit: done.Commit,
		BeforePicture: id + "-before.png", AfterPicture: id + "-after.png",
		BeforeBoxes: provenBoxes(proofs, done.BeforeBoxes), AfterBoxes: provenBoxes(proofs, done.AfterBoxes),
	}
	pictures := mockreview.PicturesDir(epicDir)
	if err := os.MkdirAll(pictures, 0o755); err != nil {
		return err
	}
	for name, from := range map[string]string{r.BeforePicture: done.BeforePicture, r.AfterPicture: done.AfterPicture} {
		data, err := os.ReadFile(from)
		if err != nil {
			return err
		}
		if err := fsutil.WriteFileAtomic(filepath.Join(pictures, name), data); err != nil {
			return err
		}
	}
	return mockreview.Update(epicDir, func(d *mockreview.Data) error {
		d.Repairs = append(d.Repairs, r)
		return nil
	})
}

// provenBoxes are the boxes of the parts a proof names, each once. A part that
// a picture lacks has none.
func provenBoxes(proofs []mockreview.Proof, parts map[string]mockreview.Box) []mockreview.Box {
	var out []mockreview.Box
	seen := map[string]bool{}
	for _, p := range proofs {
		if box, ok := parts[p.Part]; ok && !seen[p.Part] {
			seen[p.Part] = true
			out = append(out, box)
		}
	}
	return out
}

// checkLaterParts refuses a state with a part that is not built yet, as the
// built page would take it out of the mock.
func (o RepairOptions) checkLaterParts(mock string, removals mockapprovals.Removals) error {
	builder, parts, err := o.laterParts(mock, removals)
	if err != nil || len(parts) == 0 {
		return err
	}
	return fmt.Errorf("repair refused: state %q has parts that %s builds: %s", o.State, builder, strings.Join(parts, ", "))
}

// laterParts are the parts of the state still to be built, and what builds them.
// Nothing builds a removed part, whatever still lists it.
func (o RepairOptions) laterParts(mock string, removals mockapprovals.Removals) (builder string, parts []string, err error) {
	all, ofEpics, err := mocklater.ByBuilder(o.TicketPath)
	if err != nil {
		return "", nil, err
	}
	key := mockmisses.StateKey{File: mock, State: o.State}
	removed := o.removedParts(removals, mock)
	toBuild := func(listed []string) []string {
		return slices.DeleteFunc(slices.Clone(listed), removed)
	}
	if parts = toBuild(ofEpics[key]); len(parts) > 0 {
		return "a later unfinished epic", parts, nil
	}
	return "a later open ticket", toBuild(all[key]), nil
}

// removedParts says of a part of the state whether a Person's answer removes it:
// one on a ticket of the epic, or "Keep the build" on the missing part in the
// mock review.
func (o RepairOptions) removedParts(removals mockapprovals.Removals, mock string) func(part string) bool {
	return func(part string) bool {
		return removals.Part(mockreview.Screen{File: mock, State: o.State}, part)
	}
}

// checkedUnit is the repaired state as `mock check` runs it for the ticket, with
// every part that the stored state holds.
func (o RepairOptions) checkedUnit(mock string) (mockmisses.Unit, error) {
	var none mockmisses.Unit
	check := o.Options
	// ownUnits prints what the check skips, which the repair has no use for.
	check.Out, check.Report = io.Discard, &Report{}
	units, _, err := check.ownUnits()
	if err != nil {
		return none, fmt.Errorf("repair refused: %w", err)
	}
	refusal := fmt.Errorf("repair refused: `mock check` does not run state %q for this ticket", o.State)
	for _, u := range units {
		if u.File != mock || u.State != o.State {
			continue
		}
		terminal, err := o.recordedAsTerminal(u)
		if err != nil {
			return none, err
		}
		if terminal {
			continue
		}
		state, err := storedState(u, nil)
		if err != nil {
			// The ticket may list another width of the state, which can run.
			refusal = fmt.Errorf("repair refused: %w", err)
			continue
		}
		u.Parts = state.Parts
		return u, nil
	}
	return none, refusal
}

// compare finds the differences of the whole state on the built page, one per
// part and property. A removed part needs no proof, so it has none here.
func (o RepairOptions) compare(
	ctx context.Context, d Deps, u mockmisses.Unit, removed func(part string) bool,
) ([]mockreview.Difference, error) {
	check := o.Options
	check.Report = &Report{}
	got, stopErr, err := check.check(ctx, d, u, nil, false)
	if err := errors.Join(err, stopErr); err != nil {
		return nil, fmt.Errorf("the repair could not compare state %q: %w", o.State, err)
	}
	var found []mockreview.Difference
	seen := map[mockapprovals.Approval]bool{}
	for _, part := range got.Parts {
		if removed(part.Name) {
			continue
		}
		if part.InvalidMock != "" {
			return nil, fmt.Errorf("repair refused: the mock cannot show part %q of state %q: %s", part.Name, o.State, part.InvalidMock)
		}
		for _, diff := range part.Differences {
			if key := o.approval(u.File, diff); !seen[key] {
				seen[key] = true
				found = append(found, diff)
			}
		}
	}
	if len(found) == 0 {
		return nil, fmt.Errorf("state %q has no difference to repair", o.State)
	}
	return found, nil
}

// approval is how an approval of the difference names it.
func (o RepairOptions) approval(mock string, d mockreview.Difference) mockapprovals.Approval {
	return mockapprovals.Approval{Mock: mock, State: o.State, Part: d.Part, Property: d.Property}
}

// proofKey is how a --proof value names a difference.
func proofKey(a mockapprovals.Approval) string {
	return a.State + " | " + a.Part + " | " + a.Property
}

// proofJudge returns what says why one proof of the value proves nothing.
func (o RepairOptions) proofJudge(mock string) (func(value string, p mockreview.Proof) error, error) {
	src, err := os.ReadFile(mock)
	if err != nil {
		return nil, err
	}
	states, err := mockcapture.Parse(src)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", mock, err)
	}
	i := slices.IndexFunc(states, func(s mockcapture.State) bool { return s.Name == o.State })
	if i < 0 {
		return nil, fmt.Errorf("%s holds no state %q", mock, o.State)
	}
	review, err := mockreview.Load(filepath.Dir(filepath.Dir(o.TicketPath)))
	if err != nil {
		return nil, err
	}
	return func(value string, p mockreview.Proof) error {
		// A repair the Person undid fixed this difference by the same proof.
		undone := slices.ContainsFunc(review.Repairs, func(r mockreview.Repair) bool {
			return r.Screen.File == mock && r.Screen.State == o.State &&
				review.Undone(r.ID) && review.Settled(r.ID) && slices.Contains(r.Proofs, p)
		})
		if undone {
			return fmt.Errorf("proof %q: the Person undid a repair that used it", value)
		}
		return o.checkDecision(p.Proof, states[i].Commit)
	}, nil
}

// checkProofsBeforeCompare refuses every proof that no compare can make good. A
// property and a heading may hold a `=`, and the properties that differ are not
// known yet, so a value passes if it passes at any `=` that a form follows.
func (o RepairOptions) checkProofsBeforeCompare(mock string) error {
	if len(o.Proofs) == 0 {
		return nil
	}
	judge, err := o.proofJudge(mock)
	if err != nil {
		return err
	}
	var bad []error
	for _, value := range o.Proofs {
		rest, ok := strings.CutPrefix(value, o.State+" | ")
		if !ok {
			bad = append(bad, namesNoDifference(value))
			continue
		}
		if err := judgeAnySplit(judge, value, rest); err != nil {
			bad = append(bad, err)
		}
	}
	if len(bad) == 0 {
		return nil
	}
	return o.refusal(bad)
}

// judgeAnySplit judges rest, the value after its state, at each `=` that a form
// follows. It returns the first reason when none of them passes.
func judgeAnySplit(judge func(string, mockreview.Proof) error, value, rest string) error {
	var first error
	for i := range len(rest) {
		if rest[i] != '=' {
			continue
		}
		decision := strings.TrimSpace(rest[i+1:])
		word, _, _ := strings.Cut(decision, " ")
		if _, ok := findProofForm(word); !ok {
			continue
		}
		part, property, _ := strings.Cut(rest[:i], " | ")
		err := judge(value, mockreview.Proof{Part: part, Property: property, Proof: decision})
		if err == nil {
			return nil
		}
		first = cmp.Or(first, err)
	}
	return cmp.Or(first, notAProof(value))
}

func namesNoDifference(value string) error {
	return fmt.Errorf("proof %q names no difference of the state: it starts `<state> | <part> | <property>=`", value)
}

// refusal prints each distinct reason once, then what counts as a proof.
func (o RepairOptions) refusal(bad []error) error {
	var lines []string
	for _, err := range bad {
		if line := err.Error(); !slices.Contains(lines, line) {
			lines = append(lines, line)
		}
	}
	cards, err := o.countingCards()
	if err != nil {
		return err
	}
	counting := "No card on this ticket counts as a question proof."
	if len(cards) > 0 {
		counting = "Cards on this ticket that count as a question proof: " + strings.Join(cards, ", ")
	}
	return fmt.Errorf("repair refused:\n%s\nA proof is one of these forms:\n%s%s", strings.Join(lines, "\n"), ProofForms, counting)
}

// checkProofs refuses every proof and difference that breaks a rule. It returns
// which proof is for which difference.
func (o RepairOptions) checkProofs(mock string, differences []mockreview.Difference) ([]mockreview.Proof, error) {
	judge, err := o.proofJudge(mock)
	if err != nil {
		return nil, err
	}
	var bad []error
	var proofs []mockreview.Proof
	proven := map[string]bool{}
	for _, proof := range o.Proofs {
		// By the known keys: a key or a heading may itself hold a `=`.
		at := slices.IndexFunc(differences, func(d mockreview.Difference) bool {
			return strings.HasPrefix(proof, proofKey(o.approval(mock, d))+"=")
		})
		if at < 0 {
			bad = append(bad, namesNoDifference(proof))
			continue
		}
		a := o.approval(mock, differences[at])
		proven[proofKey(a)] = true
		decision := strings.TrimSpace(proof[len(proofKey(a))+1:])
		p := mockreview.Proof{Part: a.Part, Property: a.Property, Proof: decision}
		proofs = append(proofs, p)
		if err := judge(proof, p); err != nil {
			bad = append(bad, err)
		}
	}
	for _, d := range differences {
		if key := proofKey(o.approval(mock, d)); !proven[key] {
			bad = append(bad, fmt.Errorf("no proof for %q: mock %q, built %q", key, d.MockValue, d.BuiltValue))
		}
	}
	if len(bad) > 0 {
		return nil, o.refusal(bad)
	}
	return proofs, nil
}

// checkCommit says which rule keeps sha from proving a change of the state
// stored at the commit stored.
func (o RepairOptions) checkCommit(sha, stored string) error {
	root, err := git.Toplevel(o.Browser.Dir)
	if err != nil {
		return err
	}
	trunk, refs, err := mockcapture.TrunkRefs(root)
	if err != nil {
		return err
	}
	onMain := false
	for _, ref := range refs {
		is, err := git.IsAncestor(root, sha, ref)
		if err != nil {
			return err
		}
		onMain = onMain || is
	}
	if !onMain {
		return fmt.Errorf("it is not on %s", trunk)
	}
	changed, err := git.DiffNames(root, sha+"^", sha)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(changed, func(p string) bool { return strings.HasPrefix(p, "webui/src/") }) {
		return errors.New("it changes no web source (webui/src)")
	}
	if built, err := git.IsAncestor(root, sha, "HEAD"); err != nil {
		return err
	} else if !built {
		return errors.New("it is not in the checked build")
	}
	if stored == "" {
		return errors.New("the state has no stored commit to compare with")
	}
	if old, err := git.IsAncestor(root, sha, stored); err != nil {
		return err
	} else if old {
		return errors.New("it is already in the state's stored commit")
	}
	commit, err := git.CommitDetailsForRef(root, sha)
	if err != nil {
		return err
	}
	epic := filepath.Base(filepath.Dir(filepath.Dir(o.TicketPath))) + "/"
	ofEpic := strings.HasPrefix(commit.Subject, epic)
	// Every line, so that a squash of several stamped commits counts.
	for line := range strings.Lines(commit.Body) {
		if v, ok := strings.CutPrefix(line, "Ralph-Loop-Ticket:"); ok {
			v = strings.TrimSpace(v)
			ofEpic = ofEpic || strings.HasPrefix(v[strings.IndexByte(v, ':')+1:], epic)
		}
	}
	if ofEpic {
		return errors.New("it is a commit of the epic being built")
	}
	return nil
}
