package marketingflows

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/epicslice"
	"github.com/elentok/gx/server/wire/followuplist"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/transcript"
)

// Large: live claims, the queue and project caps could combine into wrong status words or slots; only a running server joins them.
func TestMarketingSidebarWords(t *testing.T) {
	r := start(t)
	rows := r.waitEpicRows(t)
	for _, want := range []struct {
		project, name, words string
		slot                 int
	}{
		{webProject, "oauth-groundwork", "Implementing...", 1},
		{webProject, "billing-page-polish", "Queued #2", 2},
		{mobileProject, "push-token-refresh", "Implementing...", 3},
		{mobileProject, "offline-cache", "Queued #4", 4},
	} {
		addr := want.project + ":" + want.name
		row := rows[addr]
		if row.Project != want.project || row.Name != want.name || row.Section != wire.SectionImplementing ||
			row.StatusWords != want.words || row.QueueSlot != want.slot {
			t.Errorf("%s: got %s:%s in %s with %q at slot %d, want %s in %s with %q at slot %d",
				addr, row.Project, row.Name, row.Section, row.StatusWords, row.QueueSlot,
				addr, wire.SectionImplementing, want.words, want.slot)
		}
	}
	r.checkCaps(t)
	r.checkHold(t)
}

// Large: the Judging row or a blocked epic's wait could be missing; only a running server claims the judge.
func TestMarketingWaitingAndJudging(t *testing.T) {
	r := start(t)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	items, err := r.client.Queue.Items(ctx)
	cancel()
	if err != nil {
		t.Fatalf("read marketing queue: %v", err)
	}
	var queue []string
	for _, item := range items {
		queue = append(queue, item.Address)
	}
	if want := []string{oauthEpic, billingEpic, pushEpic, offlineEpic, oneOffsEpic}; !slices.Equal(queue, want) {
		t.Errorf("marketing queue = %v, want %v", queue, want)
	}

	list := r.epicList(t)
	var policy, middleware wire.EpicListRow
	for _, row := range list.Epics {
		switch row.Address {
		case policyEpic:
			policy = row
		case middlewareEpic:
			middleware = row
		}
		if row.Address != middlewareEpic && len(row.Blockers) != 0 {
			t.Errorf("%s has unexpected blockers: %+v", row.Address, row.Blockers)
		}
	}
	if policy.Project != apiProject || policy.StatusWords != "Ready to queue" || policy.Queued ||
		policy.Kind != wire.EpicKindLoop || policy.Total != 1 || policy.Done != 0 {
		t.Errorf("rate-limit policy = %+v, want an unqueued loop with one open ticket and status Ready to queue", policy)
	} else if got := r.ticket(t, policyEpic+"/01").Status; got != string(schema.StatusOpen) {
		t.Errorf("%s/01 status = %q, want open", policyEpic, got)
	}
	if middleware.Project != apiProject || !middleware.WaitingOnEpic || middleware.StatusWords != "Waiting on rate-limit-policy" ||
		len(middleware.Blockers) != 1 || middleware.Blockers[0].Address != policyEpic {
		t.Errorf("rate-limit middleware = %+v, want Waiting on rate-limit-policy", middleware)
	}
	apiFollowUps := 0
	for _, entry := range list.FollowUps {
		if entry.Project == apiProject {
			apiFollowUps++
		}
	}
	if apiFollowUps != 1 {
		t.Errorf("acme-api follow-ups epics = %d, want 1", apiFollowUps)
	}

	var judging []followuplist.FollowUpRow
	if !testutil.Poll(10*time.Second, 100*time.Millisecond, func() bool {
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		list, err := r.client.Reads.FollowUps(ctx, followuplist.FollowUpQuery{})
		if err != nil {
			t.Fatalf("read marketing follow-ups: %v", err)
		}
		judging = list.Judging
		return len(judging) == 1 && judging[0].Address == retryFollowUp &&
			judging[0].Title == "Retry storms on webhook timeouts" && judging[0].Project == apiProject
	}) {
		t.Errorf("waiting for only Retry storms on webhook timeouts to be Judging in acme-api, got %+v", judging)
	}
}

// Large: the seeded workers could never reach the held state the screenshots need; only the live agents list shows it.
func TestMarketingRunningTickets(t *testing.T) {
	r := start(t)
	want := []string{oneOffsEpic + "/01", pushEpic + "/01", oauthEpic + "/02", oauthEpic + "/03"}
	var active []string
	if !testutil.Poll(10*time.Second, 100*time.Millisecond, func() bool {
		active = r.activeTickets(t)
		return slices.Equal(active, want)
	}) {
		t.Fatalf("waiting for running tickets %v, got %v", want, active)
	}
	if got := r.ticket(t, oauthEpic+"/01").Status; got != string(schema.StatusDone) {
		t.Errorf("%s/01 status = %s, want done", oauthEpic, got)
	}
	titles := []string{"Create the OAuth client config", "Add Google sign-in button", "Store refresh tokens", "Add the session expiry check"}
	for i, want := range titles {
		addr := fmt.Sprintf("%s/%02d", oauthEpic, i+1)
		if got := r.ticket(t, addr).Title; got != want {
			t.Errorf("%s title = %q, want %q", addr, got, want)
		}
	}
	blocked := r.ticket(t, oauthEpic+"/04")
	if blocked.Status != string(schema.StatusOpen) || !slices.Equal(blocked.BlockedBy, []string{"03"}) {
		t.Errorf("%s/04 status = %s, blocked by %v, want open after 03", oauthEpic, blocked.Status, blocked.BlockedBy)
	}
}

// Large: the Design could miss needs-you or its scripted Grilling round; only a live session reaches it.
func TestMarketingDesigns(t *testing.T) {
	r := start(t)
	rows := r.epicRows(t)
	for _, addr := range []string{oauthDesign, webhookDesign, darkModeDesign} {
		if rows[addr].Kind != wire.EpicKindMap {
			t.Errorf("%s is missing from the marketing sidebar as a map", addr)
		}
	}
	if t.Failed() {
		return
	}
	for _, addr := range []string{webhookDesign, darkModeDesign} {
		row := rows[addr]
		if row.Section != wire.SectionDesigning || row.StatusWords != "Designing" || row.Working {
			t.Errorf("%s: got %s with %q (working: %t), want idle Designing", addr, row.Section, row.StatusWords, row.Working)
		}
	}
	r.checkOAuthMap(t)

	var section wire.CardSection
	if !testutil.Poll(5*time.Second, 100*time.Millisecond, func() bool {
		section = r.epicRows(t)[oauthDesign].Section
		return section == wire.SectionNeedsYou
	}) {
		t.Errorf("%s is in sidebar section %q, want %q", oauthDesign, section, wire.SectionNeedsYou)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	opened, err := r.client.Sessions.OpenDesign(ctx, wire.DesignOpenRequest{Epic: oauthDesign})
	if err != nil || opened.Session == nil || opened.Session.ID == "" {
		t.Fatalf("open %s: %+v, %v", oauthDesign, opened, err)
	}
	r.checkOAuthChat(t, opened.Session.ID)
}

func (v marketingView) checkOAuthChat(t *testing.T, sessionID string) {
	t.Helper()
	var chat wire.SessionChatResponse
	if !testutil.Poll(5*time.Second, 100*time.Millisecond, func() bool {
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		var err error
		chat, err = v.client.Sessions.Chat(ctx, sessionID)
		if err != nil {
			t.Fatalf("read chat for %s: %v", oauthDesign, err)
		}
		return len(chat.Questions) > 0
	}) {
		t.Fatalf("waiting for %s Grilling questions, got chat %+v", oauthDesign, chat)
	}
	const note = "I mapped 6 decisions. Two need you before I can write the spec."
	if !slices.ContainsFunc(chat.Messages, func(m wire.SessionChatMessage) bool {
		return m.Role == transcript.ChatRoleAgent && strings.Contains(m.Text, note)
	}) {
		t.Errorf("%s chat has no agent message with %q: %+v", oauthDesign, note, chat.Messages)
	}
	if len(chat.Questions) != 1 || chat.Questions[0].Source != wire.CardSourceRound {
		t.Fatalf("%s chat questions = %+v, want one Grilling round", oauthDesign, chat.Questions)
	}
	questions := chat.Questions[0].Questions
	want := []struct {
		title   string
		options []string
	}{
		{"Which providers should sign-in support first?", []string{"Google only", "Google and GitHub", "Google, GitHub and Microsoft"}},
		{"What happens to existing password accounts?", []string{"Keep both login methods", "Link by email on the first OAuth sign-in", "Move everyone to OAuth"}},
	}
	if len(questions) != len(want) {
		t.Fatalf("%s Grilling round has %d questions, want %d: %+v", oauthDesign, len(questions), len(want), questions)
	}
	for i, q := range questions {
		var labels []string
		recommended := 0
		for _, option := range q.Options {
			labels = append(labels, option.Label)
			if option.ID == q.Recommended {
				recommended++
			}
		}
		if q.Title != want[i].title || !slices.Equal(labels, want[i].options) {
			t.Errorf("question %d = %q with %q, want %q with %q", i+1, q.Title, labels, want[i].title, want[i].options)
		}
		if recommended != 1 || q.Recommended == "" || q.Options[0].ID != q.Recommended {
			t.Errorf("question %d recommends %q, want only the first option recommended: %+v", i+1, q.Recommended, q.Options)
		}
	}
}

func (v marketingView) checkOAuthMap(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	detail, err := v.client.Reads.EpicDetail(ctx, oauthDesign)
	if err != nil {
		t.Fatalf("read map for %s: %v", oauthDesign, err)
	}
	const idea = "Let people sign in with Google instead of a password. Keep existing accounts working."
	if !slices.Contains(detail.Sections, wire.MapSection{Heading: "Initial prompt", Markdown: idea}) {
		t.Errorf("%s Initial prompt does not contain %q: %+v", oauthDesign, idea, detail.Sections)
	}
	counts := map[string]int{}
	for _, row := range detail.Rows {
		counts[row.RenderedStatus]++
	}
	if len(detail.Rows) != 6 || counts["done"] != 4 || counts["open"] != 2 {
		t.Errorf("%s decision tickets = %v, want four done and two open", oauthDesign, counts)
	}
}

func TestMarketingAuditLogSlices(t *testing.T) {
	r := start(t)
	want := []struct {
		epic, title string
		tickets     [2]string
	}{
		{"export-audit-log-impl", "Audit event storage", [2]string{"Add the audit_events table", "Write audit events from the API layer"}},
		{"export-audit-log-impl-2", "Audit log API", [2]string{"Add the GET /audit-log endpoint", "Add cursor pagination to the audit log"}},
		{"export-audit-log-impl-3", "CSV export", [2]string{"Stream audit events as CSV", "Add an Export button to settings"}},
		{"export-audit-log-impl-4", "Scheduled export and retention", [2]string{"Add a nightly export job", "Delete audit events older than 400 days"}},
	}
	readDetail := func(addr string) wire.EpicDetail {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		detail, err := r.client.Reads.EpicDetail(ctx, addr)
		if err != nil {
			t.Fatalf("read epic detail for %s: %v", addr, err)
		}
		return detail
	}
	design := readDetail(auditLogDesign)
	branch := slices.ContainsFunc(design.Steps, func(step wire.MapStep) bool {
		return step.Step == wire.ProgressBranch && step.State == wire.MapStepCurrent
	})
	if design.Kind != wire.EpicKindMap || !branch || design.Working {
		t.Errorf("%s kind = %q, steps = %+v, working = %t, want an idle Design at Branch", auditLogDesign, design.Kind, design.Steps, design.Working)
	}
	if len(design.Slices) != len(want) {
		t.Fatalf("%s Slices = %+v, want %d", auditLogDesign, design.Slices, len(want))
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	snapshot, err := r.client.Snapshot(ctx)
	if err != nil {
		t.Fatalf("read marketing ticket statuses: %v", err)
	}
	statuses := make(map[string]string, len(snapshot.Tickets))
	for _, ticket := range snapshot.Tickets {
		statuses[ticket.Address] = ticket.Status
	}
	for i, slice := range design.Slices {
		addr := webProject + ":" + want[i].epic
		var previous []string
		if i > 0 {
			previous = []string{webProject + ":" + want[i-1].epic}
		}
		if slice.Address != addr || slice.Title != want[i].title || !slice.Exists || !slices.Equal(slice.Needs, previous) ||
			slice.State != epicslice.SliceStateWaiting || slice.Queued || slice.Done != 0 || slice.Total != len(want[i].tickets) {
			t.Errorf("Slice %d = %+v, want %s titled %q, waiting with two open tickets and needs %v", i+1, slice, addr, want[i].title, previous)
		}
		detail := readDetail(addr)
		var blockers []string
		for _, blocker := range detail.Blockers {
			blockers = append(blockers, blocker.Address)
		}
		if !slices.Equal(blockers, previous) || detail.WallClock != 0 {
			t.Errorf("%s blockers = %v, wall clock = %d, want blockers %v and no start time", addr, blockers, detail.WallClock, previous)
		}
		var titles []string
		for _, row := range detail.Rows {
			titles = append(titles, row.Title)
			if status := statuses[row.Address]; status != string(schema.StatusOpen) || !row.ClaimedAt.IsZero() {
				t.Errorf("%s status = %q, claimed at %s, want open and unclaimed", row.Address, status, row.ClaimedAt)
			}
		}
		if !slices.Equal(titles, want[i].tickets[:]) {
			t.Errorf("%s ticket titles = %q, want %q", addr, titles, want[i].tickets)
		}
	}
	sessions, err := r.client.Sessions.List(ctx)
	if err != nil {
		t.Fatalf("list marketing sessions: %v", err)
	}
	for _, session := range sessions {
		if session.FlowKey == auditLogDesign {
			t.Errorf("%s has session %s, want no session", auditLogDesign, session.ID)
		}
	}
}

func TestMarketingAuditLogSidebar(t *testing.T) {
	r := start(t)
	first := auditLogDesign + "-impl"
	wantSlices := []string{first, first + "-2", first + "-3", first + "-4"}
	var designs []wire.EpicListRow
	for _, row := range r.epicList(t).Epics {
		if row.Address == auditLogDesign {
			designs = append(designs, row)
		} else if slices.Contains(wantSlices, row.Address) {
			t.Errorf("sidebar lists %s separately from its Design", row.Address)
		}
	}
	if len(designs) != 1 {
		t.Fatalf("sidebar has %d rows for %s, want one", len(designs), auditLogDesign)
	}
	row := designs[0]
	if !slices.Equal(row.Slices, wantSlices) || len(row.Addresses) == 0 || row.Addresses[0] != first ||
		row.State != wire.EpicListReady || row.WaitingOnEpic || row.Queued || row.Working {
		t.Errorf("%s sidebar row = %+v, want the first Slice active and unstarted with Slices %v", auditLogDesign, row, wantSlices)
	}
	wantCreated := r.running.SeededAt.Add(-5 * 24 * time.Hour)
	if delta := row.CreatedAt.Sub(wantCreated).Abs(); delta > 3*time.Second {
		t.Errorf("%s created_at = %s, want %s within 3s (delta %s)", auditLogDesign, row.CreatedAt, wantCreated, delta)
	}
}
