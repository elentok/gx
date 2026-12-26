package mockrun

import (
	"context"
	"errors"
	"fmt"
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
	"github.com/elentok/gx/tickets/mockresults"
	"github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/schema"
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

// Repair takes the state again from the built page, once every recorded
// difference of it has a proof. It refuses a state with a part still to be built
// or with no result on the ticket, a state that changed since the compare, and a
// new picture that drops a part the Person did not remove. It reads Prepare and
// Start of d. The mock is untouched on any error.
func Repair(ctx context.Context, o RepairOptions, d Deps) error {
	mock := mockresults.Resolve(o.ProjectDir, o.Mock)
	if err := o.checkLaterParts(mock); err != nil {
		return err
	}
	compared := stateHash(mock, o.State)
	epicDir := filepath.Dir(filepath.Dir(o.TicketPath))
	epic := tickets.LoadEpicAt(epicDir).Tickets
	removed, err := o.removedParts(epic, mock)
	if err != nil {
		return err
	}
	differences, measured, err := o.differences(mock, removed)
	if err != nil {
		return err
	}
	proofs, err := o.checkProofs(mock, differences, func(part string) bool {
		return slices.Contains(measured, part) || removed(part)
	})
	if err != nil {
		return fmt.Errorf("repair refused:\n%w", err)
	}
	if err := d.Prepare(ctx, o.Browser.Dir); err != nil {
		return fmt.Errorf("the repair could not start: %w", err)
	}
	address, err := o.address(epic)
	if err != nil {
		return err
	}
	return o.replace(ctx, d, mock, compared, epic, differences, func(done mockcapture.Repaired) error {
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
// prepared. It reports false, with the mock untouched, for a state with a part
// still to be built.
func Update(ctx context.Context, o RepairOptions, differences []mockapprovals.Approval, d Deps) (bool, error) {
	mock := mockresults.Resolve(o.ProjectDir, o.Mock)
	compared := stateHash(mock, o.State)
	if _, parts, err := o.laterParts(mock); err != nil || len(parts) > 0 {
		return false, err
	}
	epic := tickets.LoadEpicAt(filepath.Dir(filepath.Dir(o.TicketPath))).Tickets
	err := o.replace(ctx, d, mock, compared, epic, differences, nil)
	return err == nil, err
}

// replace takes the state again and drops the ticket approvals of differences.
// compared is the stateHash that the differences were read against.
func (o RepairOptions) replace(
	ctx context.Context, d Deps, mock, compared string, epic []tickets.Ticket,
	differences []mockapprovals.Approval, record func(mockcapture.Repaired) error,
) error {
	mayDrop, err := o.removedParts(epic, mock)
	if err != nil {
		return err
	}
	repair := d.Repair
	if repair == nil {
		repair = mockcapture.Repair
	}
	req := mockcapture.RepairRequest{
		Mock: mock, State: o.State, StateHash: compared, StartFixture: d.Start, MayDrop: mayDrop, Record: record,
	}
	if err := repair(ctx, o.Browser, req, o.Out); err != nil {
		return err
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
func (o RepairOptions) checkLaterParts(mock string) error {
	builder, parts, err := o.laterParts(mock)
	if err != nil || len(parts) == 0 {
		return err
	}
	return fmt.Errorf("repair refused: state %q has parts that %s builds: %s", o.State, builder, strings.Join(parts, ", "))
}

// laterParts are the parts of the state still to be built, and what builds them.
// Nothing builds a removed part, whatever still lists it.
func (o RepairOptions) laterParts(mock string) (builder string, parts []string, err error) {
	all, ofEpics, err := mocklater.ByBuilder(o.TicketPath)
	if err != nil {
		return "", nil, err
	}
	removals, err := mockapprovals.RemovalsFor(o.TicketPath)
	if err != nil {
		return "", nil, err
	}
	key := mocklater.StateKey{File: mock, State: o.State}
	toBuild := func(listed []string) []string {
		return slices.DeleteFunc(slices.Clone(listed), func(part string) bool {
			return removals.Part(mockreview.Screen{File: mock, State: o.State}, part)
		})
	}
	if parts = toBuild(ofEpics[key]); len(parts) > 0 {
		return "a later unfinished epic", parts, nil
	}
	return "a later open ticket", toBuild(all[key]), nil
}

// removedParts says of a part of the state whether a Person's answer removes it:
// one on a ticket of the epic, or "Keep the build" on the missing part in the
// mock review.
func (o RepairOptions) removedParts(epic []tickets.Ticket, mock string) (func(part string) bool, error) {
	removals, err := mockapprovals.LoadRemovals(filepath.Dir(filepath.Dir(o.TicketPath)), epic)
	if err != nil {
		return nil, err
	}
	return func(part string) bool {
		return removals.Part(mockreview.Screen{File: mock, State: o.State}, part)
	}, nil
}

// differences are every difference of the state's recorded result, which must be
// fresh on every line but a removed part's, each as an approval of it names it.
// measured are the parts with a pass or a fail. It runs after checkLaterParts,
// so only a removed part can be left out of the state's hash.
func (o RepairOptions) differences(
	mock string, removed func(part string) bool,
) (found []mockapprovals.Approval, measured []string, err error) {
	later, err := mocklater.ForPath(o.TicketPath)
	if err != nil {
		return nil, nil, err
	}
	leftOut := later[mocklater.StateKey{File: mock, State: o.State}]
	raw, err := os.ReadFile(o.TicketPath)
	if err != nil {
		return nil, nil, err
	}
	ids, err := mockresults.CurrentIDs(o.Browser.Dir)
	if err != nil {
		return nil, nil, err
	}
	hashes := mockresults.Hashes{}
	fresh := false
	for line := range strings.Lines(schema.Section(schema.ParseBody(string(raw)), mockresults.Heading)) {
		r, ok := mockresults.ParseLine(line)
		if !ok || r.Terminal() || r.File != mock || r.State != o.State || removed(r.Part) {
			continue
		}
		if r.MockHash != hashes.Of(mock, o.State, false, leftOut) {
			return nil, nil, fmt.Errorf("repair refused: state %q changed in the stored mock since the compare: run `gx tickets mock check`", o.State)
		}
		fresh = r.Fresh(ids, hashes, leftOut)
		if !fresh {
			break
		}
		if r.Verdict == "pass" || r.Verdict == "fail" {
			measured = append(measured, r.Part)
		}
		if r.Verdict != "fail" {
			continue
		}
		for _, d := range mockresults.Differences(r.Note) {
			a := mockapprovals.Approval{Mock: mock, State: o.State, Part: d.Part, Property: d.Property}
			if !slices.Contains(found, a) {
				found = append(found, a)
			}
		}
	}
	switch {
	case !fresh:
		return nil, nil, fmt.Errorf("state %q has no fresh result for this web tree and mock: run `gx tickets mock check`", o.State)
	case len(found) == 0:
		return nil, nil, fmt.Errorf("state %q has no recorded difference to repair", o.State)
	}
	return found, measured, nil
}

// proofKey is how a --proof value names a difference.
func proofKey(a mockapprovals.Approval) string {
	return a.State + " | " + a.Part + " | " + a.Property
}

// checkProofs reports every proof and difference that breaks a rule, and every
// part of the state that is not accounted for, as the new picture would take its
// difference in with no proof. It returns which proof is for which difference.
func (o RepairOptions) checkProofs(
	mock string, differences []mockapprovals.Approval, accounted func(part string) bool,
) ([]mockreview.Proof, error) {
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
	// undone says whether a repair the Person undid fixed this difference by the
	// same proof.
	undone := func(p mockreview.Proof) bool {
		return slices.ContainsFunc(review.Repairs, func(r mockreview.Repair) bool {
			return r.Screen.File == mock && r.Screen.State == o.State &&
				review.Undone(r.ID) && review.Settled(r.ID) && slices.Contains(r.Proofs, p)
		})
	}
	var bad []error
	var proofs []mockreview.Proof
	proven := map[mockapprovals.Approval]bool{}
	for _, proof := range o.Proofs {
		// By the known keys: a key or a heading may itself hold a `=`.
		at := slices.IndexFunc(differences, func(a mockapprovals.Approval) bool { return strings.HasPrefix(proof, proofKey(a)+"=") })
		if at < 0 {
			bad = append(bad, fmt.Errorf("proof %q names no difference of the state: it starts `<state> | <part> | <property>=`", proof))
			continue
		}
		a := differences[at]
		proven[a] = true
		decision := strings.TrimSpace(proof[len(proofKey(a))+1:])
		p := mockreview.Proof{Part: a.Part, Property: a.Property, Proof: decision}
		proofs = append(proofs, p)
		if undone(p) {
			bad = append(bad, fmt.Errorf("proof %q: the Person undid a repair that used it", proof))
		} else if err := o.checkDecision(decision, states[i].Commit); err != nil {
			bad = append(bad, err)
		}
	}
	for _, a := range differences {
		if !proven[a] {
			bad = append(bad, fmt.Errorf("no proof for %q", proofKey(a)))
		}
	}
	for _, part := range states[i].Parts {
		if !accounted(part) {
			bad = append(bad, fmt.Errorf("part %q has no pass or fail on this ticket: list it in ## Mock check and run `gx tickets mock check`", part))
		}
	}
	return proofs, errors.Join(bad...)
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
