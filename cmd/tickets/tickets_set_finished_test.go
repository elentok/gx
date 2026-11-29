package tickets

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdtest"
)

func TestExecute_TicketsSet_FinishedOneOffStaysFinished(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	issues := filepath.Join(project, "one-offs", "issues")
	if err := os.MkdirAll(issues, 0o755); err != nil {
		t.Fatal(err)
	}
	for id, finished := range map[string]string{"01": "done", "02": "cancelled"} {
		path := filepath.Join(issues, id+"-x.md")
		original := "---\nid: \"" + id + "\"\nstatus: " + finished + "\ntype: prompt\n---\n\n# " + id + "\n\nbody\n"
		cmdtest.WriteTicketFile(t, path, original)
		for _, target := range []string{"mine:one-offs/" + id, path} {
			for _, status := range []string{"open", "draft"} {
				_, err := runIn(t, repo, "tickets", "set", target, "--status", status)
				if err == nil || !strings.Contains(err.Error(), "is finished") {
					t.Errorf("set %s %s on a %s one-off: err = %v, want a finished refusal", target, status, finished, err)
				}
				if raw, _ := os.ReadFile(path); string(raw) != original {
					t.Errorf("set %s %s changed a %s one-off:\n%s", target, status, finished, raw)
				}
			}
		}
	}

	epic := filepath.Join(project, "epic", "issues", "06-hello.md")
	cmdtest.WriteTicketFile(t, epic, strings.Replace(showTicketFixture, "status: open", "status: done", 1))
	if _, err := runIn(t, repo, "tickets", "set", "mine:epic/06", "--status", "open"); err != nil {
		t.Errorf("reopening a done epic ticket: %v", err)
	}
}
