package mockanswer_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/elentok/gx/mockapprovals"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/mockapprove"
	"github.com/elentok/gx/tickets/ticketlog"
)

const yesNoAsk = "type: yes-no\n"

// Story 49: each pause path of the Slice gate ends on a web question card. The
// ask opens the card (an open round the ticket page lists), the Person's web
// answer ends it, and that answer is what unlocks the approval or the removal.
func TestQuestionCard_EachMockPauseAskOpensAndAWebAnswerEndsIt(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		block, choice string
		removeUnit    bool
		noApprove     bool
		wantKind      string
		settled       func(t *testing.T, raw string)
	}{
		"fork chain": {
			block:  "type: options\nfork: chain\noptions:\n  - {id: approve, label: Approve}\n  - {id: reach, label: Reach}\n",
			choice: "reach", noApprove: true, wantKind: ticketlog.QuestionOptions,
			settled: func(*testing.T, string) {},
		},
		"slice gate unapproved fail": {
			block: yesNoAsk + "difference: \"" + keyDifference + "\"\n", choice: "yes", wantKind: ticketlog.QuestionYesNo,
			settled: func(t *testing.T, raw string) {
				if _, after, _ := strings.Cut(raw, "## Mock approvals"); strings.Count(after, "\n- ") != 1 {
					t.Errorf("approval lines != 1 in %q", after)
				}
			},
		},
		"wrong mock": {
			block: yesNoAsk + "unit: \"empty\"\n", choice: "yes", removeUnit: true, wantKind: ticketlog.QuestionYesNo,
			settled: func(t *testing.T, raw string) {
				if check, _, _ := strings.Cut(strings.SplitN(raw, "## Mock check", 2)[1], "## Mock results"); strings.Contains(check, "empty") {
					t.Errorf("## Mock check still lists the unit: %q", check)
				}
			},
		},
		"premise rejected": {
			block:  "type: options\noptions:\n  - {id: " + mockapprovals.ApproveOption + ", label: Remove the unit}\n  - {id: target, label: Name a target ticket}\nunit: \"empty\"\n",
			choice: mockapprovals.ApproveOption, removeUnit: true, wantKind: ticketlog.QuestionOptions,
			settled: func(t *testing.T, raw string) {
				if check, _, _ := strings.Cut(strings.SplitN(raw, "## Mock check", 2)[1], "## Mock results"); strings.Contains(check, "empty") {
					t.Errorf("## Mock check still lists the unit: %q", check)
				}
			},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h, path := fixture(t)
			state := servertest.PauseWithQuestion(t, path, c.block)
			open, err := h.Client.Reads.Detail(context.Background(), addr)
			if err != nil || open.Latest == nil || open.Latest.Kind != c.wantKind || open.Latest.Answer != nil {
				t.Fatalf("open card = %+v, %v; want an unanswered %s round", open.Latest, err, c.wantKind)
			}
			if res, err := h.Server.TicketOps().Answer(wire.QueueRequest{Address: addr, State: state, Choice: c.choice, Source: ticketlog.SourceWeb}); err != nil || res.Refused {
				t.Fatalf("answer = %+v, %v", res, err)
			}
			done, err := h.Client.Reads.Detail(context.Background(), addr)
			if err != nil || done.Latest == nil || done.Latest.Answer == nil {
				t.Fatalf("ended card = %+v, %v; want an answered round", done.Latest, err)
			}
			if c.noApprove {
				return
			}
			if res, err := h.Client.Tickets.MockApprove(context.Background(), mockapprove.Request{Address: addr, Question: open.Latest.Seq, RemoveUnit: c.removeUnit}); err != nil || res.Refused {
				t.Fatalf("approve = %+v, %v", res, err)
			}
			raw, _ := os.ReadFile(path)
			c.settled(t, string(raw))
		})
	}
}
