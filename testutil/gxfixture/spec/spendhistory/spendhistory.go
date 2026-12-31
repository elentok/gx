// Package spendhistory builds the spend-history scenario.
package spendhistory

import (
	"os"
	"path/filepath"
	"time"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/tickets/schema"
)

// Scenario is a server whose one pending migration step is the spend history
// fill, with past work from 10 October 2026 on for it to take or leave.
func Scenario() spec.Scenario {
	return spec.Scenario{
		Projects:          []string{"alpha", "beta"},
		PendingMigrations: []string{"spend-history-fill"},
		Conversations:     designTalk,
		StoreSeed:         seed,
	}
}

func designTalk(now time.Time) (time.Time, []conversations.Record) {
	at := noon(2026, time.October, 26)
	return at, []conversations.Record{{
		ID: "design-talk", Harness: spendstore.HarnessClaude, Design: true,
		RecordedAt: at, Totals: &conversations.Totals{Cost: 4.75, TotalTokens: 400_000},
	}}
}

func noon(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 12, 0, 0, 0, time.Local)
}

// done is one done ticket. Its slug is also its session id.
type done struct {
	project, id, session, agent string
	at                          time.Time
	cost                        float64
	tokens                      int64
	models                      schema.ModelCosts
	// also is a second session of the ticket.
	also string
}

func seed(storeDir, stateDir string) error {
	now := time.Now()
	oct, nov := noon(2026, time.October, 10), noon(2026, time.November, 5)
	for _, d := range []done{
		{project: "alpha", id: "01", session: "oct-opus", at: oct, cost: 9.50, tokens: 1_900_000},
		{project: "beta", id: "01", session: "oct-no-tokens", at: oct, cost: 4.04},
		{project: "alpha", id: "02", session: "oct-sonnet", at: oct, cost: 1.00, tokens: 2_000_000},
		{project: "alpha", id: "03", session: "codex", agent: "codex", at: oct, cost: 5, tokens: 500_000},
		{
			project: "beta", id: "02", session: "nov-a", also: "nov-b", at: nov, cost: 8, tokens: 800_000,
			models: schema.ModelCosts{"claude-opus-4-1": 6, "claude-sonnet-4-5": 2},
		},
		{project: "beta", id: "03", session: "stored", at: nov, cost: 3, tokens: 300_000},
		{project: "alpha", id: "04", session: "recent", at: now.AddDate(0, 0, -40), cost: 2.50, tokens: 250_000},
		{project: "alpha", id: "05", session: "too-recent", at: now.AddDate(0, 0, -5), cost: 2, tokens: 200_000},
	} {
		if err := writeTicket(storeDir, d); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return err
	}
	// The transcript import counts as run today, in the form it writes.
	imported := now.UTC().Format(time.RFC3339) + "\n"
	if err := os.WriteFile(filepath.Join(stateDir, "spend-import-done"), []byte(imported), 0o644); err != nil {
		return err
	}
	st, err := spendstore.Open(filepath.Join(stateDir, spendstore.FileName))
	if err != nil {
		return err
	}
	defer st.Close()
	return st.InsertAll([]spendstore.Record{{
		ID: "stored", Harness: spendstore.HarnessClaude, At: nov, Day: nov.Format(time.DateOnly), Root: "stored",
		Project: "beta", Group: "Queue implement", Step: spendstore.StepNone, Dollars: 3,
	}})
}

// writeTicket sets the cost fields after the write: TicketOpts drops the cost of
// a ticket with no tokens, and has no model costs.
func writeTicket(storeDir string, d done) error {
	sessions := []string{d.session}
	if d.also != "" {
		sessions = append(sessions, d.also)
	}
	opts := servertest.TicketOpts{
		Status: "done", Agent: d.agent, DoneAt: d.at.Format(time.RFC3339), SessionIDs: sessions,
	}
	if err := servertest.WriteTicketFile(storeDir, d.project, "past", d.id, d.session, opts); err != nil {
		return err
	}
	path := filepath.Join(storeDir, d.project, "past", "issues", d.id+"-"+d.session+".md")
	return schema.UpdateTicket(path, func(t *schema.Ticket) {
		t.ActualCost, t.ModelCosts = d.cost, d.models
		if d.tokens > 0 {
			t.TotalTokens = &d.tokens
		}
	})
}
