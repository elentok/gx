package marketingflows

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
)

func TestMarketingInitiative(t *testing.T) {
	r := start(t)
	const addr = webProject + ":team-workspaces"
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	page, err := r.client.Reads.InitiativeDetail(ctx, addr)
	if err != nil {
		t.Fatalf("read Initiative %s: %v", addr, err)
	}
	want := []struct{ slug, name, state string }{
		{"accounts-and-login", "Accounts and login", "gated"},
		{"invites-and-roles", "Invites and roles", "designing"},
		{"billing", "Billing", "sketch"},
	}
	if page.Address != addr || len(page.Milestones) != len(want) {
		t.Fatalf("Initiative %q has Milestones %+v, want %s with %d Milestones", page.Address, page.Milestones, addr, len(want))
	}
	for i, m := range page.Milestones {
		if m.Slug != want[i].slug || m.Name != want[i].name || m.State != want[i].state {
			t.Errorf("Milestone %d = %+v, want %+v", i+1, m, want[i])
		}
	}
	if len(page.Assumptions) == 0 || len(page.Deferred) == 0 {
		t.Errorf("%s assumptions = %+v and deferred items = %+v, want both", addr, page.Assumptions, page.Deferred)
	}
	if len(page.GateNotes) != 1 {
		t.Fatalf("%s gate notes = %+v, want one for Accounts and login", addr, page.GateNotes)
	}
	gate := page.GateNotes[0]
	if gate.Slug != want[0].slug || gate.Outcome != "continue" || len(gate.Assumptions) == 0 ||
		len(gate.Taught) == 0 || len(gate.Placed) == 0 {
		t.Errorf("gate note = %+v, want an Accounts and login gate with a continue outcome, evidence, lesson, and placement", gate)
	} else if assumption := gate.Assumptions[0]; assumption.State != "confirmed" || assumption.Evidence == "" {
		t.Errorf("gate assumption = %+v, want confirmed with evidence", assumption)
	}
	m1, m2 := page.Milestones[0], page.Milestones[1]
	if !m1.DesignArchived || len(m1.Slices) != 1 || !m1.Slices[0].Archived || !m1.Slices[0].Exists || !m1.Slices[0].Merged {
		t.Fatalf("Accounts and login links = %+v, want an archived Design and one archived, merged Slice", m1)
	}
	implAddr := m1.Slices[0].Address
	for _, link := range []string{m1.DesignAddress, implAddr} {
		detail, err := r.client.Reads.ArchivedEpicDetail(ctx, link)
		if err != nil {
			t.Fatalf("read archive link %s: %v", link, err)
		}
		if detail.ArchivedAt.IsZero() || detail.Address != link {
			t.Errorf("archive link %s returned %q with archived_at %s", link, detail.Address, detail.ArchivedAt)
		}
		if link == m1.DesignAddress {
			if detail.Kind != wire.EpicKindMap || len(detail.Slices) != 1 || detail.Slices[0].Address != implAddr {
				t.Errorf("archived Design %s = %s with Slices %+v, want a map linking %s", link, detail.Kind, detail.Slices, implAddr)
			}
			continue
		}
		if detail.State != wire.EpicStateFinished || detail.Total == 0 || detail.Done != detail.Total || detail.CostTotal <= 0 || detail.AgentTime <= 0 {
			t.Errorf("archived implementation %s = %s, %d/%d done, cost %g and agent time %d, want finished with cost and agent time", link, detail.State, detail.Done, detail.Total, detail.CostTotal, detail.AgentTime)
		}
		for _, row := range detail.Rows {
			if row.RenderedStatus != "done" || row.Elapsed <= 0 || row.Cost <= 0 {
				t.Errorf("archived ticket %s = %s, elapsed %d, cost %g, want done with elapsed time and cost", row.Address, row.RenderedStatus, row.Elapsed, row.Cost)
			}
		}
	}
	list := r.epicList(t)
	var live wire.EpicListRow
	for _, row := range list.Epics {
		for _, archived := range []string{m1.DesignAddress, implAddr} {
			if row.Address == archived || slices.Contains(row.Addresses, archived) {
				t.Errorf("sidebar row %s includes archived epic %s", row.Address, archived)
			}
		}
		if row.Address == m2.DesignAddress {
			live = row
		}
	}
	if m2.DesignArchived || live.Kind != wire.EpicKindMap || live.ProgressStep != wire.ProgressChart || live.Working {
		t.Errorf("Invites and roles sidebar row = %+v, want a live, idle Design at Chart", live)
	}
	r.checkInitiativeStamps(t, m1.DesignAddress, implAddr, m2.DesignAddress, live.CreatedAt)
}

func (v marketingView) checkInitiativeStamps(t *testing.T, design, impl, live string, liveCreated time.Time) {
	t.Helper()
	store := filepath.Join(v.running.Root(), "data", "gx", "tickets", webProject)
	// The page responses omit the Initiative creation, archive merge and Design start stamps.
	initMeta, err := tickets.ReadEpicTicketMD(filepath.Join(store, "team-workspaces"))
	if err != nil {
		t.Fatalf("read Initiative metadata: %v", err)
	}
	designMeta, err := tickets.ReadEpicTicketMD(filepath.Join(store, ".archive", strings.TrimPrefix(design, webProject+":")))
	if err != nil {
		t.Fatalf("read archived Design metadata: %v", err)
	}
	if designMeta.DesignStep != string(tickets.StepDone) || designMeta.Initiative != "team-workspaces" || designMeta.Milestone != "accounts-and-login" {
		t.Errorf("archived Design step = %s, Initiative = %s, Milestone = %s, want a done Accounts and login Design", designMeta.DesignStep, designMeta.Initiative, designMeta.Milestone)
	}
	implMeta, err := tickets.ReadEpicTicketMD(filepath.Join(store, ".archive", strings.TrimPrefix(impl, webProject+":")))
	if err != nil {
		t.Fatalf("read archived implementation metadata: %v", err)
	}
	if implMeta.CompletedAt.IsZero() || !implMeta.CompletedAt.Before(implMeta.MergedAt) {
		t.Errorf("%s completed_at = %s, want before merged_at %s", impl, implMeta.CompletedAt, implMeta.MergedAt)
	}
	liveMeta, err := tickets.ReadEpicTicketMD(filepath.Join(store, strings.TrimPrefix(live, webProject+":")))
	if err != nil {
		t.Fatalf("read live Design metadata: %v", err)
	}
	for _, stamp := range []struct {
		name   string
		got    time.Time
		offset time.Duration
	}{
		{"team-workspaces created_at", initMeta.CreatedAt, -9 * 24 * time.Hour},
		{impl + " merged_at", implMeta.MergedAt, -6 * time.Hour},
		{live + " created_at", liveCreated, -time.Hour},
		{live + " design_started_at", liveMeta.DesignStartedAt, -time.Hour},
	} {
		want := v.running.SeededAt.Add(stamp.offset)
		if delta := stamp.got.Sub(want).Abs(); delta > 3*time.Second {
			t.Errorf("%s = %s, want %s within 3s (delta %s)", stamp.name, stamp.got, want, delta)
		}
	}
}
