package marketingflows

import (
	"context"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/schema"
)

const (
	webProject     = "acme-web"
	apiProject     = "acme-api"
	mobileProject  = "acme-mobile"
	oauthEpic      = webProject + ":oauth-groundwork"
	billingEpic    = webProject + ":billing-page-polish"
	pushEpic       = mobileProject + ":push-token-refresh"
	offlineEpic    = mobileProject + ":offline-cache"
	policyEpic     = apiProject + ":rate-limit-policy"
	middlewareEpic = apiProject + ":rate-limit-middleware"
	oneOffsEpic    = apiProject + ":one-offs"
	retryFollowUp  = apiProject + ":follow-ups/2001"
	oauthDesign    = webProject + ":add-oauth-login"
	webhookDesign  = apiProject + ":webhook-retries"
	darkModeDesign = mobileProject + ":dark-mode-for-settings"
	auditLogDesign = webProject + ":export-audit-log"
)

func sum(v []int) (n int) {
	for _, x := range v {
		n += x
	}
	return n
}

func (v marketingView) waitEpicRows(t *testing.T) map[string]wire.EpicListRow {
	t.Helper()
	var rows map[string]wire.EpicListRow
	if !testutil.Poll(10*time.Second, 100*time.Millisecond, func() bool {
		rows = v.epicRows(t)
		return rows[oauthEpic].State == wire.EpicListRunning &&
			rows[pushEpic].State == wire.EpicListRunning &&
			rows[billingEpic].State == wire.EpicListQueued &&
			rows[offlineEpic].State == wire.EpicListQueued
	}) {
		t.Fatalf("waiting for two running and two queued marketing epics, got %+v", rows)
	}
	return rows
}

func (v marketingView) epicRows(t *testing.T) map[string]wire.EpicListRow {
	t.Helper()
	list := v.epicList(t)
	rows := make(map[string]wire.EpicListRow, len(list.Epics))
	for _, row := range list.Epics {
		rows[row.Address] = row
	}
	return rows
}

func (v marketingView) epicList(t *testing.T) wire.EpicList {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	list, err := v.client.Reads.Epics(ctx)
	if err != nil {
		t.Fatalf("read marketing epic rows: %v", err)
	}
	return list
}

func (v marketingView) activeTickets(t *testing.T) []string {
	t.Helper()
	var active []string
	for _, session := range v.running.Sessions(t) {
		if session.Queue && (session.Status.State == wire.SessionIdle || session.Status.State == wire.SessionWorking) {
			active = append(active, session.Ticket)
		}
	}
	slices.Sort(active)
	return active
}

func (v marketingView) ticket(t *testing.T, addr string) wire.TicketInfo {
	t.Helper()
	for _, ticket := range v.running.Snapshot(t).Tickets {
		if ticket.Address == addr {
			return ticket
		}
	}
	t.Fatalf("ticket %s is missing from the marketing snapshot", addr)
	return wire.TicketInfo{}
}

func (v marketingView) storedTicket(t *testing.T, addr string) schema.Ticket {
	t.Helper()
	ticket := v.ticket(t, addr)
	stored, err := schema.ParseTicket(ticket.File)
	if err != nil {
		t.Fatalf("read %s at %q: %v", addr, ticket.File, err)
	}
	return stored
}

func (v marketingView) checkCaps(t *testing.T) {
	t.Helper()
	for _, want := range []struct {
		project, key string
		max          int
	}{
		{"global", "execution-queue.max-agents", 6},
		{webProject, "project.max-agents", 2},
		{mobileProject, "project.max-agents", 1},
		{apiProject, "project.max-agents", 0},
	} {
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		settings, err := v.client.Admin.Settings(ctx, want.project)
		cancel()
		if err != nil {
			t.Fatalf("read %q settings: %v", want.project, err)
		}
		at := slices.IndexFunc(settings.Entries, func(entry ops.SettingsEntry) bool { return entry.Key == want.key })
		if at < 0 {
			t.Errorf("%q settings have no %s", want.project, want.key)
			continue
		}
		entry := settings.Entries[at]
		if want.max == 0 {
			if entry.Set {
				t.Errorf("%s %s is set to %s, want no cap", want.project, want.key, entry.Value)
			}
		} else if !entry.Set || string(entry.Value) != fmt.Sprint(want.max) {
			t.Errorf("%q %s = %s (set: %t), want %d", want.project, want.key, entry.Value, entry.Set, want.max)
		}
	}
}

func (v marketingView) checkHold(t *testing.T) {
	t.Helper()
	if _, err := os.Stat(v.running.HoldFile); err != nil {
		t.Errorf("marketing fixture worker hold: %v", err)
	}
}
