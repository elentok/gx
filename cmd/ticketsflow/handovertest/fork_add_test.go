package handovertest_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/mockapprovals"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/ticketlog"
)

func TestTicketsAdd_FailedMockCopyLeavesNoChild(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	// A repo without the fixture is exempt from mock checks, so no state would move.
	testutil.WriteFile(t, repo, "testutil/gxfixture/fixture.go", "package gxfixture\n")
	testutil.CommitAll(t, repo, "add the fixture")
	add := func(args ...string) error {
		return runTickets(t, mockEnv(t, repo, &bytes.Buffer{}), append([]string{"add", "mine:inbox"}, args...)...)
	}
	if err := add("--slug", "parent", "--body", "# Parent\n\ntext\n"); err != nil {
		t.Fatal(err)
	}
	mock := filepath.Join(project, "mocks", "01.html")
	testutil.WriteFile(t, project, "mocks/01.html", `<div data-mock-state="down">d</div>`)
	matches, _ := filepath.Glob(filepath.Join(project, "inbox", "issues", "01-*.md"))
	parent := matches[0]
	// A hand-written log line may hold a summary that no gx writer can copy.
	a := mockapprovals.Approval{Mock: mock, State: "down", Part: "pill", Property: strings.Repeat("x", 170), Citation: "ticket mine:inbox/01"}
	line, err := json.Marshal(ticketlog.LogEvent{Seq: 1, Type: ticketlog.EventMockApproval, Summary: a.Key(), Note: a.Citation})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ticketlog.LogPath(parent), append(line, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(parent)
	if err != nil {
		t.Fatal(err)
	}
	before := string(raw) + fmt.Sprintf("\n## Mock check\n\n- `%s`, down, 390px, parts: pill\n", mock)
	cmdtest.WriteTicketFile(t, parent, before+"\n## "+mockapprovals.Heading+"\n\n"+a.Line()+"\n")
	fork := []string{"--slug", "x", "--parent", "01", "--expected-context-window", "30000", "--body", "# Child\n\ntext\n"}

	err = add(fork...)
	if err == nil || !strings.Contains(err.Error(), "nothing was added") {
		t.Fatalf("fork add err = %v, want it to say nothing was added", err)
	}
	if left, _ := filepath.Glob(filepath.Join(project, "inbox", "issues", "01a*")); len(left) != 0 {
		t.Errorf("failed fork add left %v", left)
	}

	cmdtest.WriteTicketFile(t, parent, before)
	if err := add(fork...); err != nil {
		t.Errorf("retry after removing the cause: %v", err)
	}
}
