package ticketsflow

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/tickets/ticketlog"
)

func TestAddAndPublish_RefuseAMissingPartUnlessItsRemovalIsApproved(t *testing.T) {
	for name, tc := range map[string]struct {
		approved string
		refused  bool
	}{
		"its removal":            {approved: "down | gone"},
		"the whole state":        {approved: "down"},
		"another part's removal": {approved: "down | other", refused: true},
	} {
		t.Run(name, func(t *testing.T) {
			d, project, manifest := setupPublish(t)
			mock := filepath.Join(t.TempDir(), "01.html")
			writeTicketFile(t, mock, `<div data-mock-state="down"><b data-mock-part="pill"></b></div>`)
			holder := writeEpicTicket(t, project, "epic", "01-holder.md", ticketFrontmatter("01", "status: open\ntype: implement\n")+"# Holder\n")
			approveRemoval(t, holder, tc.approved)
			body := "\n## Mock check\n\n- `" + mock + "`, down, 390px, parts: pill, gone\n\n### Styling facts\n\nnone\n" + cmdtest.ShapeSections

			add := d
			add.Stdin = strings.NewReader("# Added\n" + body)
			err := execute(t, []string{"tickets", "add", "mine:epic", "--slug", "added", "--expected-context-window", "40000", "--body", "-"}, add)
			checkMissingPart(t, "add", err, "", tc.refused)

			writeTicketFile(t, filepath.Join(filepath.Dir(manifest), "a.md"), "# a\n"+body)
			out := &bytes.Buffer{}
			d.Env.Stdout = out
			err = execute(t, []string{"tickets", "publish", "mine:epic", "--manifest", manifest}, d)
			checkMissingPart(t, "publish", err, out.String(), tc.refused)
		})
	}
}

func checkMissingPart(t *testing.T, command string, err error, out string, refused bool) {
	t.Helper()
	if !refused {
		if err != nil {
			t.Errorf("%s = %v, want it accepted\n%s", command, err, out)
		}
		return
	}
	if err == nil || !strings.Contains(err.Error()+out, "names a part gone") {
		t.Errorf("%s = %v, want the missing part refused\n%s", command, err, out)
	}
}

// approveRemoval records on the ticket at path the Person's yes to removing unit.
func approveRemoval(t *testing.T, path, unit string) {
	t.Helper()
	q, err := ticketlog.AppendLog(path, ticketlog.LogEvent{Type: ticketlog.EventPauseQuestion, By: "agent", Summary: "remove?", Handoff: "h", Block: "type: yes-no\nunit: " + unit + "\n"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = ticketlog.AppendLog(path, ticketlog.LogEvent{Type: ticketlog.EventPauseAnswer, By: ticketlog.SourceWeb, Summary: "answer", Question: q.Seq, Source: ticketlog.SourceWeb, Choice: "yes"})
	if err != nil {
		t.Fatal(err)
	}
}
