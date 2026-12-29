package mockrun_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/mockrun"
	"github.com/elentok/gx/tickets/ticketlog"
)

var errProofsAccepted = errors.New("the proofs were accepted")

// The removed part is also listed by a later ticket, and differs.
func TestRepair_ARemovedPartNeitherWaitsForALaterTicketNorNeedsAProof(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	testutil.WriteFile(t, p.projectDir(), "demo/mocks/01.html", writableMock)
	check := "# T\n\n## Mock check\n\n- " + p.mock + ", down, 390px, parts: "
	testutil.WriteFile(t, p.epic, "issues/02-t.md", "---\nid: \"02\"\nstatus: claimed\ntype: implement\n---\n"+check+"pill\n")
	testutil.WriteFile(t, p.epic, "issues/03-l.md", "---\nid: \"03\"\nstatus: open\ntype: implement\nblocked_by: [\"02\"]\n---\n"+check+"strip\n")
	p.approveRemoval(t, "down | strip")

	err := p.repair("ticket demo:map/05", tickets.Ticket{Status: "done"},
		mockreview.Difference{Part: "pill", Property: "border-radius"},
		mockreview.Difference{Part: "strip", Property: "color"})

	if !errors.Is(err, errProofsAccepted) {
		t.Errorf("repair = %v, want the proofs accepted", err)
	}
}

// repair runs a repair of state "down" that stops with errProofsAccepted once
// the proofs pass. The compare finds one difference on each part it is asked for
// that found names.
func (p project) repair(proof string, ticket tickets.Ticket, found ...mockreview.Difference) error {
	if len(found) == 0 {
		found = []mockreview.Difference{{Part: "pill", Property: "border-radius", MockValue: "4px", BuiltValue: "8px"}}
	}
	return mockrun.Repair(context.Background(), mockrun.RepairOptions{
		Options: mockrun.Options{
			TicketPath: p.ticket, ProjectDir: p.projectDir(),
			Browser: mockcapture.Browser{Dir: p.repo}, Out: io.Discard,
		},
		Mock: p.mock, State: "down",
		Proofs:     []string{"down | pill | border-radius=" + proof},
		FindTicket: func(string) (tickets.Ticket, bool, error) { return ticket, true, nil },
	}, p.repairDeps(func() error { return errProofsAccepted }, found))
}

// repairDeps fakes the slow parts of a repair: capture stands for the new
// picture.
func (p project) repairDeps(capture func() error, found []mockreview.Difference) mockrun.Deps {
	d := p.deps(nil)
	d.Compare = func(_ context.Context, _ mockcapture.Browser, req mockcapture.CompareRequest) (mockcapture.Compared, error) {
		var got mockcapture.Compared
		for _, name := range req.Parts {
			part := mockcapture.ComparedPart{Name: name}
			for _, d := range found {
				if d.Part == name {
					part.Differences = append(part.Differences, d)
				}
			}
			got.Parts = append(got.Parts, part)
		}
		return got, nil
	}
	d.Repair = func(context.Context, mockcapture.Browser, mockcapture.RepairRequest, io.Writer) error {
		return capture()
	}
	return d
}

func TestRepair_OnlyAnAnswerOfThePersonOnAQuestionIsAProof(t *testing.T) {
	t.Parallel()
	answer := func(source string, huh bool) *ticketlog.LogEvent {
		return &ticketlog.LogEvent{Type: ticketlog.EventPauseAnswer, Source: source, Huh: huh}
	}
	for _, c := range []struct {
		name string
		end  *ticketlog.LogEvent
		want string
	}{
		{"answered from the TUI", answer(ticketlog.SourceTUI, false), ""},
		{"Huh?", answer(ticketlog.SourceWeb, true), "Huh?"},
		{"answered from the CLI", answer(ticketlog.SourceCLI, false), "web or the TUI"},
		{"closed", &ticketlog.LogEvent{Type: ticketlog.EventPauseClosed}, "not answered"},
		{"open", nil, "not answered"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			p := newProject(t)
			q, err := ticketlog.AppendLog(p.ticket, ticketlog.LogEvent{Type: ticketlog.EventPauseQuestion, Summary: "Round?"})
			if err != nil {
				t.Fatal(err)
			}
			if c.end != nil {
				end := *c.end
				end.Question = q.Seq
				if _, err := ticketlog.AppendLog(p.ticket, end); err != nil {
					t.Fatal(err)
				}
			}

			err = p.repair(fmt.Sprintf("question %d", q.Seq), tickets.Ticket{})

			if c.want == "" {
				if !errors.Is(err, errProofsAccepted) {
					t.Errorf("repair = %v, want the proof accepted", err)
				}
			} else if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("repair = %v, want it to name %q", err, c.want)
			}
		})
	}
}

func TestRepair_TheProofOfAnUndoneRepairIsRefused(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	err := mockreview.Update(p.epic, func(d *mockreview.Data) error {
		d.Repairs = []mockreview.Repair{{
			ID: "r1", Screen: mockreview.Screen{File: p.mock, State: "down", Width: "390"},
			Proofs: []mockreview.Proof{{Part: "pill", Property: "border-radius", Proof: "ticket demo:map/05"}},
		}}
		d.Rounds = []mockreview.Round{{Number: 1, ShownRepairs: []string{"r1"}, Finished: true}}
		d.Marks = []mockreview.Mark{{Repair: "r1", Choice: mockreview.UndoRepair}}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	err = p.repair("ticket demo:map/05", tickets.Ticket{Status: "done"})

	if err == nil || !strings.Contains(err.Error(), "undid") {
		t.Errorf("repair = %v, want it to say the Person undid it", err)
	}
}

func TestRepair_ACancelledMapTicketIsNoProof(t *testing.T) {
	t.Parallel()
	p := newProject(t)

	err := p.repair("ticket demo:map/05", tickets.Ticket{Status: "cancelled"})

	if err == nil || !strings.Contains(err.Error(), "not closed") {
		t.Errorf("repair = %v, want it to say the ticket is not closed", err)
	}
}

func TestRepair_APropertyAndAHeadingMayHoldAnEqualsSign(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	testutil.WriteFile(t, p.repo, "spec.md", "# Spec\n\n## A=B\n")

	err := p.repair("spec=spec spec.md#A=B", tickets.Ticket{},
		mockreview.Difference{Part: "pill", Property: "border-radius=spec"})

	if !errors.Is(err, errProofsAccepted) {
		t.Errorf("repair = %v, want the proof accepted", err)
	}
}

func TestRepair_AHeadingInACodeFenceIsNoProof(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	testutil.WriteFile(t, p.repo, "spec.md", "# Spec\n\n```md\n## Fenced\n```\n\n###### Real\n")

	if err := p.repair("spec spec.md#Real", tickets.Ticket{}); !errors.Is(err, errProofsAccepted) {
		t.Errorf("repair with a real heading = %v, want the proof accepted", err)
	}
	if err := p.repair("spec spec.md#Fenced", tickets.Ticket{}); err == nil || !strings.Contains(err.Error(), "no heading") {
		t.Errorf("repair = %v, want it to say there is no such heading", err)
	}
}
