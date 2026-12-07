package tickets

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	sliceslist "github.com/elentok/gx/tickets/slices"
)

// wholeEpic is a project where epic "d" waits on the whole epic "a".
func wholeEpic(aTickets []Ticket, completed, merged bool) []Epic {
	a := Epic{Name: "a", Tickets: aTickets}
	if completed {
		a.CompletedAt = time.Now()
	}
	if merged {
		a.MergedAt = time.Now()
	}
	return []Epic{a, {Name: "d", BlockedBy: []string{"a"}, Tickets: []Ticket{{Number: 1, Identifier: "01", Status: "open"}}}}
}

func doneTicket() []Ticket { return []Ticket{{Number: 1, Identifier: "01", Status: "done"}} }

func dependentStatus(release EpicRelease, epics []Epic) RenderedStatus {
	d := resolveEpicHold("p", release, epics, nil)[1]
	return d.RenderedStatus(d.Tickets[0])
}

func TestResolveEpicHold_WholeEpicReleasesOnPolicyStamp(t *testing.T) {
	onMerged := EpicRelease{}
	onDone := EpicRelease{OnDone: true}
	onDoneFF := EpicRelease{OnDone: true, AutoFFMerge: true}
	for _, tc := range []struct {
		name              string
		release           EpicRelease
		completed, merged bool
		want              RenderedStatus
	}{
		{"on-merge unstamped", onMerged, false, false, StatusBlocked},
		{"on-merge completed only", onMerged, true, false, StatusBlocked},
		{"on-merge merged", onMerged, true, true, StatusOpen},
		{"on-done unstamped", onDone, false, false, StatusBlocked},
		{"on-done completed", onDone, true, false, StatusOpen},
		{"on-done+ff completed only (root pause)", onDoneFF, true, false, StatusBlocked},
		{"on-done+ff merged without completed", onDoneFF, false, true, StatusBlocked},
		{"on-done+ff completed and merged", onDoneFF, true, true, StatusOpen},
	} {
		if got := dependentStatus(tc.release, wholeEpic(doneTicket(), tc.completed, tc.merged)); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

// An epic with its own auto_merge, either value, releases only once merged.
func TestResolveEpicHold_EpicAutoMergeWaitsForTheMerge(t *testing.T) {
	for _, release := range []EpicRelease{{OnDone: true}, {OnDone: true, AutoFFMerge: true}} {
		for _, autoMerge := range []bool{true, false} {
			for merged, want := range map[bool]RenderedStatus{false: StatusBlocked, true: StatusOpen} {
				epics := wholeEpic(doneTicket(), true, merged)
				epics[0].AutoMerge = &autoMerge
				if got := dependentStatus(release, epics); got != want {
					t.Errorf("%+v auto_merge %v merged %v: got %v, want %v", release, autoMerge, merged, got, want)
				}
			}
		}
	}
}

func TestLoadEpicTicketMD_AutoMerge(t *testing.T) {
	on, off := true, false
	for _, tc := range []struct {
		name, line string
		want       *bool
		wantErr    bool
	}{
		{"absent", "", nil, false},
		{"true", "auto_merge: true\n", &on, false},
		{"false", "auto_merge: false\n", &off, false},
		{"malformed is off", "auto_merge: maybe\n", &off, true},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "ticket.md"), []byte("---\nstatus: open\n"+tc.line+"---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		e := LoadEpicTicketMD(dir)
		if !reflect.DeepEqual(e.AutoMerge, tc.want) {
			t.Errorf("%s: AutoMerge = %v, want %v", tc.name, e.AutoMerge, tc.want)
		}
		if got := strings.Contains(strings.Join(e.FrontmatterErrs, ";"), "auto_merge"); got != tc.wantErr {
			t.Errorf("%s: errors = %q, want one: %v", tc.name, e.FrontmatterErrs, tc.wantErr)
		}
	}
}

func TestResolveEpicHold_PREpicReleasesOnlyOnMergedAt(t *testing.T) {
	for _, release := range []EpicRelease{{}, {OnDone: true}, {OnDone: true, AutoFFMerge: true}} {
		open := wholeEpic(doneTicket(), true, false)
		open[0].PRNumber = 7
		if got := dependentStatus(release, open); got != StatusBlocked {
			t.Errorf("%+v: open PR: got %v, want blocked", release, got)
		}
		merged := wholeEpic(doneTicket(), true, true)
		merged[0].PRNumber = 7
		if got := dependentStatus(release, merged); got != StatusOpen {
			t.Errorf("%+v: merged PR: got %v, want open", release, got)
		}
	}
}

func TestResolveEpicHold_WholeEpicBlocksWhileATicketIsOpen(t *testing.T) {
	reopened := append(doneTicket(), Ticket{Number: 2, Identifier: "02", Status: "open"})
	for _, release := range []EpicRelease{{}, {OnDone: true}, {OnDone: true, AutoFFMerge: true}} {
		if got := dependentStatus(release, wholeEpic(reopened, true, true)); got != StatusBlocked {
			t.Errorf("%+v: ticket added to a stamped epic: got %v, want blocked", release, got)
		}
	}
}

// design is a Design that lists the epics names as its Slices.
func design(name string, names ...string) Epic {
	d := Epic{Name: name, IsMap: true}
	for _, n := range names {
		d.Slices = append(d.Slices, sliceslist.Entry{Epic: n})
	}
	return d
}

func TestResolveEpicHold_SliceOfASplitWaitsForTheMerge(t *testing.T) {
	on, off := true, false
	for _, release := range []EpicRelease{{}, {OnDone: true}, {OnDone: true, AutoFFMerge: true}} {
		for _, autoMerge := range []*bool{nil, &on, &off} {
			for merged, want := range map[bool]RenderedStatus{false: StatusBlocked, true: StatusOpen} {
				epics := append(wholeEpic(doneTicket(), true, merged), design("m", "a", "d"))
				epics[0].AutoMerge = autoMerge
				if got := dependentStatus(release, epics); got != want {
					t.Errorf("%+v auto_merge %v merged %v: got %v, want %v", release, autoMerge, merged, got, want)
				}
			}
		}
	}
}

func TestResolveEpicHold_SliceOfASplitWaitsOnAMergedBlockersOpenTicket(t *testing.T) {
	reopened := append(doneTicket(), Ticket{Number: 2, Identifier: "02", Status: "open"})
	epics := append(wholeEpic(reopened, true, true), design("m", "a", "d"))
	if got := dependentStatus(EpicRelease{OnDone: true}, epics); got != StatusBlocked {
		t.Errorf("got %v, want blocked", got)
	}
}

func TestResolveEpicHold_SliceOfASplitWaitsForAnOutsideMerge(t *testing.T) {
	for name, designs := range map[string][]Epic{
		"plain epic":              {design("m", "x", "d")},
		"Slice of another Design": {design("m", "x", "d"), design("n", "a", "y")},
	} {
		epics := append(wholeEpic(doneTicket(), true, false), designs...)
		if got := dependentStatus(EpicRelease{OnDone: true}, epics); got != StatusBlocked {
			t.Errorf("%s: got %v, want blocked", name, got)
		}
	}
}

func TestResolveEpicHold_NoSliceOfASplitKeepsThePolicy(t *testing.T) {
	notMap := design("m", "a", "d")
	notMap.IsMap = false
	for name, holder := range map[string]Epic{
		"only the blocker is listed": design("m", "a", "x"),
		"one Slice":                  design("m", "d"),
		"holder is no Design":        notMap,
	} {
		epics := append(wholeEpic(doneTicket(), true, false), holder)
		if got := dependentStatus(EpicRelease{OnDone: true}, epics); got != StatusOpen {
			t.Errorf("%s: got %v, want open", name, got)
		}
	}
}

func TestResolveEpicHold_EmptyEpicBlocksUntilStamped(t *testing.T) {
	if got := dependentStatus(EpicRelease{}, wholeEpic(nil, false, false)); got != StatusBlocked {
		t.Errorf("unstamped empty epic: got %v, want blocked", got)
	}
	if got := dependentStatus(EpicRelease{}, wholeEpic(nil, false, true)); got != StatusOpen {
		t.Errorf("merged empty epic: got %v, want open", got)
	}
}

func TestResolveBlocker_TokenSyntax(t *testing.T) {
	g := newProjectGraph("p", []Epic{
		{Name: "a", Tickets: doneTicket()},
		{Name: "12", Tickets: doneTicket()},
		{Name: "d", Tickets: doneTicket()},
	}, nil)
	for ref, want := range map[string]string{
		"a":    "a",
		"p:a":  "a",
		"p:12": "12",
		"01":   "d/1",
	} {
		if got, err := g.resolveBlocker("d", ref); err != nil || got != want {
			t.Errorf("%q: got (%q, %v), want %q", ref, got, err, want)
		}
	}
	// An all-numeric token is always a ticket id, never the epic "12".
	if _, err := g.resolveBlocker("d", "12"); err == nil || strings.Contains(err.Error(), CodeUnknownEpic) {
		t.Errorf(`"12": err = %v, want a missing-ticket error`, err)
	}
}

func TestResolveBlocker_RejectsWithCodes(t *testing.T) {
	g := newProjectGraph("p", []Epic{
		{Name: "a", Tickets: doneTicket()},
		{Name: "m", IsMap: true, Tickets: doneTicket()},
		{Name: "d", Tickets: doneTicket()},
	}, nil)
	for ref, code := range map[string]string{
		"q:a": CodeBlockedByOtherProject,
		"d":   CodeBlockedByOwnEpic,
		"p:d": CodeBlockedByOwnEpic,
		"m":   CodeBlockedByMapEpic,
		"zz":  CodeUnknownEpic,
	} {
		_, err := g.resolveBlocker("d", ref)
		var ae *AddressError
		if !errors.As(err, &ae) || ae.Code != code {
			t.Errorf("%q: err = %v, want code %s", ref, err, code)
		}
	}
}

func TestResolveEpicHold_ArchivedEpicIsSatisfied(t *testing.T) {
	archived := map[string]bool{"gone": true}
	for _, ref := range []string{"gone", "p:gone"} {
		epics := wholeEpic(doneTicket(), true, true)
		epics[1].BlockedBy = []string{ref}
		d := resolveEpicHold("p", EpicRelease{}, epics, archived)[1]
		if got := d.RenderedStatus(d.Tickets[0]); got != StatusOpen {
			t.Errorf("%q: got %v, want open", ref, got)
		}
	}
	// A typo still errors, and a live epic wins a name clash.
	epics := wholeEpic(nil, false, false)
	epics[1].BlockedBy = []string{"zz"}
	if d := resolveEpicHold("p", EpicRelease{}, epics, archived)[1]; d.RenderedStatus(d.Tickets[0]) != StatusError {
		t.Errorf("typo: got %v, want error", d.RenderedStatus(d.Tickets[0]))
	}
	epics = wholeEpic(nil, false, false)
	if got := resolveEpicHold("p", EpicRelease{}, epics, map[string]bool{"a": true})[1]; got.RenderedStatus(got.Tickets[0]) != StatusBlocked {
		t.Errorf("live epic with archived twin: got %v, want blocked", got.RenderedStatus(got.Tickets[0]))
	}
}

func TestValidateProject_ArchivedBlockerEpic(t *testing.T) {
	root := t.TempDir()
	write := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, path)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, path), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".archive/old/ticket.md", "---\ntype: epic\n---\n# old\n")
	write("live/ticket.md", "---\ntype: epic\nblocked_by: [old]\n---\n# live\n")
	write("live/issues/01-a.md", "---\nid: \"01\"\nstatus: open\ntype: implement\n---\n# a\n")
	if err := ValidateProject(root); err != nil {
		t.Errorf("archived blocker: %v", err)
	}
	write("live/ticket.md", "---\ntype: epic\nblocked_by: [typo]\n---\n# live\n")
	if err := ValidateProject(root); err == nil || !strings.Contains(err.Error(), CodeUnknownEpic) {
		t.Errorf("typo: err = %v, want unknown-epic", err)
	}
}

func TestResolveEpicHold_UnknownEpicIsError(t *testing.T) {
	epics := wholeEpic(doneTicket(), true, true)
	epics[1].BlockedBy = []string{"zz"}
	if got := dependentStatus(EpicRelease{}, epics); got != StatusError {
		t.Errorf("got %v, want error", got)
	}
}

func TestResolveEpicHold_EpicLevelErrorSkipsTerminalTickets(t *testing.T) {
	epics := []Epic{{Name: "d", BlockedBy: []string{"zz"}, Tickets: []Ticket{
		{Number: 1, Identifier: "01", Status: "done"},
		{Number: 2, Identifier: "02", Status: "open"},
	}}}
	d := resolveEpicHold("p", EpicRelease{}, epics, nil)[0]
	if got := d.Tickets[0].BlockedByErr; got != "" {
		t.Errorf("done ticket: BlockedByErr = %q, want none", got)
	}
	if got := d.RenderedStatus(d.Tickets[1]); got != StatusError {
		t.Errorf("open ticket: got %v, want error", got)
	}
}

func TestResolveEpicHold_TicketCycleSetsCycleErrNotBlockedByErr(t *testing.T) {
	epics := []Epic{{Name: "d", Tickets: []Ticket{
		{Number: 1, Identifier: "01", Status: "open", BlockedBy: []string{"02"}},
		{Number: 2, Identifier: "02", Status: "open", BlockedBy: []string{"01"}},
	}}}
	d := resolveEpicHold("p", EpicRelease{}, epics, nil)[0]
	for _, tk := range d.Tickets {
		if tk.CycleErr == "" {
			t.Errorf("ticket %s: CycleErr is empty", tk.Identifier)
		}
		if tk.BlockedByErr != "" {
			t.Errorf("ticket %s: BlockedByErr = %q, want none", tk.Identifier, tk.BlockedByErr)
		}
		if got := d.RenderedStatus(tk); got != StatusBlocked {
			t.Errorf("ticket %s: got %v, want blocked", tk.Identifier, got)
		}
	}
}

func TestValidateRefs_WholeEpicCycleNamesTheEpic(t *testing.T) {
	epics := []Epic{
		{Name: "a", BlockedBy: []string{"d"}, Tickets: []Ticket{{Number: 1, Identifier: "01", Status: "open"}}},
		{Name: "d", BlockedBy: []string{"a"}, Tickets: []Ticket{{Number: 1, Identifier: "01", Status: "open"}}},
	}
	errs := ValidateRefs("p", epics, nil)
	msg := errors.Join(errs...).Error()
	if !strings.Contains(msg, "a → d → d/01 → d → a") || !strings.Contains(msg, "d → a → a/01 → a → d") {
		t.Errorf("errs = %v, want a cycle chain naming both epics", errs)
	}
}

func TestLoadResolved_ReadsReleasePolicyFromProjectFile(t *testing.T) {
	dir := t.TempDir()
	write := func(path, body string) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(dir, "a", "ticket.md"), "---\nstatus: open\ncompleted_at: 2026-01-02T03:04:05Z\n---\n")
	write(filepath.Join(dir, "a", "issues", "01-x.md"), "---\nid: \"01\"\nstatus: done\ntype: implement\n---\n")
	write(filepath.Join(dir, "d", "ticket.md"), "---\nstatus: open\nblocked_by: [a]\n---\n")
	write(filepath.Join(dir, "d", "issues", "01-y.md"), "---\nid: \"01\"\nstatus: open\ntype: implement\n---\n")

	status := func() RenderedStatus {
		epics, err := LoadResolved("p", dir)
		if err != nil {
			t.Fatal(err)
		}
		d := epics[1]
		return d.RenderedStatus(d.Tickets[0])
	}
	if got := status(); got != StatusBlocked {
		t.Errorf("default on-merge, completed_at only: got %v, want blocked", got)
	}
	write(filepath.Join(dir, "project.json"), `{"landing":"on-done"}`)
	if got := status(); got != StatusOpen {
		t.Errorf("on-done, completed_at: got %v, want open", got)
	}
}

func TestFlagDanglingBlockers_CrossEpicRefDoesNotHideDoneTickets(t *testing.T) {
	e := Epic{Name: "d", BlockedBy: []string{"p:other"}, Tickets: []Ticket{
		{Number: 1, Identifier: "01", Status: "done"},
		{Number: 2, Identifier: "02", Status: "open"},
	}}
	e.flagDanglingBlockers()
	if got := e.RenderedStatus(e.Tickets[0]); got != StatusDone {
		t.Errorf("done ticket: got %v, want done", got)
	}
	if got := e.RenderedStatus(e.Tickets[1]); got != StatusError {
		t.Errorf("open ticket: got %v, want error (fails closed)", got)
	}
}

func epicBlockerRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	write := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, path)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, path), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const issue = "---\nid: \"01\"\nstatus: open\ntype: implement\n---\n# x\n"
	write("a/ticket.md", "---\ntype: epic\n---\n# a\n")
	write("a/issues/01-x.md", issue)
	write("b/ticket.md", "---\ntype: epic\nblocked_by: [a]\n---\n# b\n")
	write("b/issues/01-x.md", issue)
	write("c/ticket.md", "---\ntype: epic\n---\n# c\n")
	write("c/issues/01-x.md", issue)
	return root
}

func TestCheckEpicBlockerAdd_IgnoresStaleEntries(t *testing.T) {
	md := filepath.Join(epicBlockerRoot(t), "c", "ticket.md")
	refs := []string{"gone", "a/01", "b"}
	if err := CheckEpicBlockerAdd(md, refs, "b"); err != nil {
		t.Errorf("good blocker refused by stale entries: %v", err)
	}
	if err := CheckEpicBlockedByWrite(md, refs); err == nil {
		t.Error("CheckEpicBlockedByWrite accepted stale entries")
	}
}

func TestCheckEpicBlockerAdd_TypedCycle(t *testing.T) {
	// b waits on a, so a waiting on b closes a cycle.
	md := filepath.Join(epicBlockerRoot(t), "a", "ticket.md")
	err := CheckEpicBlockerAdd(md, []string{"b"}, "b")
	var cyc *BlockedByCycleError
	if !errors.As(err, &cyc) {
		t.Fatalf("err = %v, want *BlockedByCycleError", err)
	}
	if cyc.Epic != "a" || cyc.Blocker != "b" || len(cyc.Chain) == 0 {
		t.Errorf("cycle = %+v", cyc)
	}
	if !strings.Contains(err.Error(), "closes a cycle") {
		t.Errorf("message changed: %v", err)
	}
}

func TestCheckEpicBlockerAdd_UnknownEpic(t *testing.T) {
	md := filepath.Join(epicBlockerRoot(t), "c", "ticket.md")
	err := CheckEpicBlockerAdd(md, []string{"nope"}, "nope")
	var ae *AddressError
	if !errors.As(err, &ae) || ae.Code != CodeUnknownEpic {
		t.Errorf("err = %v, want unknown-epic", err)
	}
}
