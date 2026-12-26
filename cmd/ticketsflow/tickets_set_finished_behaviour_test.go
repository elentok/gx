package ticketsflow

import (
	"path/filepath"
	"strings"
	"testing"

	reviewdata "github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/schema"
)

func TestTicketsSet_AFixCannotFinishWithoutTheBehaviourReport(t *testing.T) {
	repo, project := setupShowProject(t)
	epic := filepath.Join(project, "epic")
	path := func(name string) string { return filepath.Join(epic, "issues", name+".md") }
	writeTicketFile(t, path("02-fix"), "---\nid: \"02\"\nstatus: claimed\ntype: implement\n---\n# Fix\n")
	writeTicketFile(t, path("03-other"), "---\nid: \"03\"\nstatus: claimed\ntype: implement\n---\n# Other\n")
	if err := reviewdata.Update(epic, func(d *reviewdata.Data) error { d.FixTickets = []string{"02"}; return nil }); err != nil {
		t.Fatal(err)
	}
	finish := func(id string, extra ...string) error {
		_, err := runIn(t, repo, append([]string{"tickets", "set", "mine:epic/" + id, "--iteration-status", "finished"}, extra...)...)
		return err
	}

	refusal := finish("02")
	for _, want := range []string{
		"--behaviour-changed yes|no",
		"A change of words only is look, also when the text follows the state of a step.",
		"a change in what a button does, when something appears, or what gx saves",
	} {
		if refusal == nil || !strings.Contains(refusal.Error(), want) {
			t.Errorf("finish of a fix without the report: err = %v, want a refusal with %q", refusal, want)
		}
	}
	if err := finish("03"); err != nil {
		t.Errorf("finish of another ticket: %v", err)
	}
	if err := finish("02", "--behaviour-changed", "yes"); err != nil {
		t.Fatalf("finish with the report: %v", err)
	}
	ticket, err := schema.ParseTicket(path("02-fix"))
	if err != nil {
		t.Fatal(err)
	}
	if ticket.BehaviourChanged != "yes" || !ticket.ReportedFinished() {
		t.Errorf("behaviour_changed = %q, finished = %v, want yes and finished", ticket.BehaviourChanged, ticket.ReportedFinished())
	}
}
