package limitseed

import (
	"fmt"
	"time"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tokenledger"
)

// ChatSessionRoot is the root of the Chat session whose conversation record
// carries a name, and ChatSessionName is that name.
const (
	ChatSessionRoot = "seed-sessions-chat"
	ChatSessionName = "Sort out the billing export"
)

// SessionsSpikeDollars is the spike bar's spend: far above the other bars.
const SessionsSpikeDollars = 24.0

// SessionsStore holds records for the bar dialog: several sessions in one bar,
// a step per Design record, an "unknown" record with an empty root, and a run
// of hourly bars (at least 6 with the spike) so the weekly card can mark a
// spike. Records sit 2 to 9 hours back, one bar each, so they fall inside the
// open Claude weekly window.
func SessionsStore(now time.Time) *StoreSeed {
	var records []spendstore.Record
	n := 0
	add := func(hoursAgo int, root, group, step string, dollars float64) {
		n++
		at := now.Add(-time.Duration(hoursAgo)*time.Hour - time.Duration(n)*time.Second)
		records = append(records, spendstore.Record{
			ID: fmt.Sprintf("sessions-%02d", n), Harness: spendstore.HarnessClaude, At: at,
			Day: at.Local().Format(time.DateOnly), Root: root, Project: Project, Cwd: "/work/fixture",
			Group: group, Model: "claude-sonnet-4-5", Input: int64(1_000 * n), Output: int64(100 * n),
			Dollars: dollars, Step: step,
		})
	}
	none := spendstore.StepNone
	// The busy bar: four sessions, one of them unknown.
	add(2, "seed-sessions-design", tokenledger.GroupDesign, schema.KeySpec, 1.4)
	add(2, "seed-sessions-design", tokenledger.GroupDesign, schema.KeyTickets, 0.6)
	add(2, ChatSessionRoot, tokenledger.GroupChat, none, 0.9)
	add(2, "seed-sessions-judge", tokenledger.GroupJudge, none, 0.5)
	add(2, "", tokenledger.GroupChat, none, 0.3)
	// Quieter bars, then the spike.
	for i, h := range []int{3, 4, 5, 6, 7} {
		add(h, "seed-sessions-design", tokenledger.GroupDesign, schema.KeySpec, 0.8+0.1*float64(i))
	}
	add(9, "seed-sessions-judge", tokenledger.GroupJudge, none, 0.7)
	add(8, "seed-sessions-spike", tokenledger.GroupDesign, schema.KeyReview, SessionsSpikeDollars)
	return &StoreSeed{Records: records}
}

// SessionsConversations is the conversation record of the named Chat session:
// a session with no ticket, marked as such.
func SessionsConversations(now time.Time) (time.Time, []conversations.Record) {
	rec := conversations.Record{
		ID: ChatSessionRoot, Dir: "/tmp/" + ChatSessionRoot, Harness: "claude",
		Name: ChatSessionName, Kind: conversations.KindSession,
	}
	return now.Add(-30 * 24 * time.Hour), []conversations.Record{rec}
}
