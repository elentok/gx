package marketingflows

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/epicslice"
	"github.com/elentok/gx/server/wire/followuplist"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/server/wire/spendlimit"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/gxfixture/spec/statspage"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tokenledger"
	"github.com/elentok/gx/transcript"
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

// Large: starting the fixture exercises transcript import and the served Spend page data.
func TestMarketingWeeklyGatewaySpend(t *testing.T) {
	// Coverage is seeded through the next local midnight. Run the read on the fixture's start day.
	now := time.Now()
	r := start(t)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	spend, err := r.client.Reads.StatsSpend(ctx, "", "", "", nil, "", "")
	if err != nil {
		t.Fatalf("read marketing Spend: %v", err)
	}
	if len(spend.Windows) == 0 {
		t.Fatalf("marketing Spend has no windows, want a weekly Claude gateway window (lines: %v)", spend.Lines)
	}
	window := spend.Windows[0]
	if !window.Gateway || !window.Open || window.Harness != "Claude" ||
		window.GatewayPeriod != string(spendlimit.SpendPeriodWeekly) || window.GatewaySymbol != "$" ||
		window.GatewayUsed != 20 || window.GatewayLimit != 50 || window.Percent != 40 || window.BarMinutes != 60 {
		t.Fatalf("marketing Spend first window: gateway=%t open=%t harness=%q period=%q spend=%s%.2f of %s%.2f percent=%g bar minutes=%d; want open Claude weekly gateway, $20.00 of $50.00, 40%% and hourly bars",
			window.Gateway, window.Open, window.Harness, window.GatewayPeriod, window.GatewaySymbol, window.GatewayUsed,
			window.GatewaySymbol, window.GatewayLimit, window.Percent, window.BarMinutes)
	}
	totals := make(map[string]float64)
	for _, bar := range window.Bars {
		for group, dollars := range bar.Groups {
			totals[group] += dollars
		}
	}
	design, judge, other := totals[tokenledger.GroupDesign], totals[tokenledger.GroupJudge], totals[tokenledger.GroupOther]
	if len(totals) != 3 || design <= 0 || judge <= 0 || other <= 0 || math.Abs(design+judge+other-20) > 1e-6 {
		t.Errorf("marketing Spend bar totals = %v, want Design, Judge and Other adding to $20.00", totals)
	}

	if window.GapMark || len(window.Outages) != 0 || len(window.Segments) != 1 {
		t.Fatalf("marketing Spend limit line: gap=%t outages=%v segments=%d, want one continuous segment",
			window.GapMark, window.Outages, len(window.Segments))
	}
	segment := window.Segments[0]
	points := segment.Points
	next := window.Start
	for _, point := range points {
		if !point.At.Equal(next) {
			t.Fatalf("marketing Spend limit sample at %s, want hourly sample at %s", point.At, next)
		}
		next = next.Add(time.Hour)
	}
	if len(points) == 0 {
		t.Fatal("marketing Spend limit line has no points, want hourly samples")
	}
	last := points[len(points)-1]
	if !last.At.Equal(window.SampleAt) || last.Percent != 40 || next.Before(now) || segment.End.Before(now.Truncate(time.Second)) {
		t.Errorf("marketing Spend last limit point = %+v, sample time = %s, line end = %s, want a current 40%% sample and line through %s",
			last, window.SampleAt, segment.End, now)
	}

	for _, day := range spend.Coverage {
		if day.Claude != "observed" {
			t.Errorf("marketing Spend coverage on %s = %q, want observed", day.Day, day.Claude)
		}
	}
	if today := now.Format(time.DateOnly); len(spend.Coverage) == 0 || spend.Coverage[len(spend.Coverage)-1].Day != today {
		t.Errorf("marketing Spend coverage = %+v, want it to end on %s", spend.Coverage, today)
	}
	if window.AtLeast {
		t.Error("marketing Spend total is marked at least, want full coverage")
	}
}

// Large: the sidebar combines live worker claims, the queue and project caps.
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

// Large: the judging row only appears after the server claims the judge.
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
	if policy.Project != apiProject || policy.StatusWords != "Not started" || policy.Queued ||
		policy.Kind != wire.EpicKindLoop || policy.Total != 1 || policy.Done != 0 {
		t.Errorf("rate-limit policy = %+v, want an unqueued loop with one open ticket and status Not started", policy)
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

// Large: only the live agents list shows which ticket workers reached the held state.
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

// Large: the Design card needs a live session to reach its scripted Grilling round.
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

func TestMarketingSeededStamps(t *testing.T) {
	r := start(t)
	rows := r.waitEpicRows(t)
	// The snapshot identifies ticket files without exposing all stored timestamps.
	done := r.storedTicket(t, oauthEpic+"/01")
	followUp := r.storedTicket(t, retryFollowUp)
	// A Needs you row shows when the question began waiting.
	decision := r.ticket(t, oauthDesign+"/01")
	oauthMap, err := tickets.ReadEpicTicketMD(filepath.Dir(filepath.Dir(decision.File)))
	if err != nil {
		t.Fatalf("read Design metadata for %s: %v", oauthDesign, err)
	}
	seededAt := r.running.SeededAt
	if seededAt.IsZero() {
		t.Fatal("marketing fixture has no seeded_at")
	}
	for _, stamp := range []struct {
		name   string
		got    time.Time
		offset time.Duration
	}{
		{oauthEpic + " started_at", rows[oauthEpic].TimeStart, -40 * time.Minute},
		{pushEpic + " started_at", rows[pushEpic].TimeStart, -15 * time.Minute},
		{oauthEpic + "/01 claimed_at", done.ClaimedAt, -90 * time.Minute},
		{oauthEpic + "/01 done_at", done.DoneAt, -30 * time.Minute},
		{middlewareEpic + " created_at", rows[middlewareEpic].CreatedAt, -2 * time.Hour},
		{retryFollowUp + " created_at", followUp.CreatedAt, -6 * time.Minute},
		{oauthDesign + " created_at", rows[oauthDesign].CreatedAt, -48 * time.Hour},
		{oauthDesign + " design_started_at", oauthMap.DesignStartedAt, -48 * time.Hour},
		{webhookDesign + " created_at", rows[webhookDesign].CreatedAt, -24 * time.Hour},
		{webhookDesign + " design_started_at", rows[webhookDesign].TimeStart, -24 * time.Hour},
		{darkModeDesign + " created_at", rows[darkModeDesign].CreatedAt, -72 * time.Hour},
		{darkModeDesign + " design_started_at", rows[darkModeDesign].TimeStart, -72 * time.Hour},
	} {
		want := seededAt.Add(stamp.offset)
		if delta := stamp.got.Sub(want).Abs(); delta > 3*time.Second {
			t.Errorf("%s = %s, want %s within 3s (delta %s)", stamp.name, stamp.got, want, delta)
		}
	}
	r.checkHistory(t)
}

func sum(v []int) (n int) {
	for _, x := range v {
		n += x
	}
	return n
}

// checkHistory checks the Throughput series and the history's stored stamps.
func (v marketingView) checkHistory(t *testing.T) {
	t.Helper()
	s := v.running.Stats(t, 30, "")
	first := len(s.Days) - 8
	tp := s.Throughput
	for name, series := range map[string][]int{
		"tickets_merged": tp.TicketsMerged, "epics_merged": tp.EpicsMerged, "designs_completed": tp.DesignsCompleted,
		"lines_added": tp.LinesAdded, "lines_removed": tp.LinesRemoved,
		"follow_ups_created": tp.FollowUpsCreated, "follow_ups_finished": tp.FollowUpsFinished,
		"forks_code_review": tp.ForksCodeReview, "forks_verify": tp.ForksVerify, "forks_other": tp.ForksOther,
	} {
		if sum(series[first:]) == 0 {
			t.Errorf("%s is all zero in the last 8 days", name)
		}
	}
	if w := tp.WaitingForDesign[first:]; slices.Min(w) == slices.Max(w) {
		t.Errorf("waiting_for_design is flat: %v", w)
	}

	day := statspage.NewBuilder(v.running.SeededAt).At
	wantAt := func(name string, got time.Time, ago int) {
		t.Helper()
		if want := day(ago); got.Format(time.RFC3339) != want {
			t.Errorf("%s = %s, want %s", name, got.Format(time.RFC3339), want)
		}
	}
	root := filepath.Join(v.running.Root(), "data", "gx", "tickets")
	for _, project := range []string{webProject, apiProject, mobileProject} {
		store := filepath.Join(root, project)
		impl := tickets.LoadEpicAt(filepath.Join(store, ".archive", "history-impl"))
		design := tickets.LoadEpicAt(filepath.Join(store, ".archive", "history-design"))
		if len(impl.Tickets) != 6 || design.CompletedAt.IsZero() || design.CreatedAt.Equal(design.CompletedAt) {
			t.Fatalf("%s history = %d tickets, map created %s completed %s, want 6 tickets and a map completed on another day", project, len(impl.Tickets), design.CreatedAt, design.CompletedAt)
		}
		if impl.MergedAt.IsZero() || impl.LinesAdded == nil || impl.LinesRemoved == nil {
			t.Errorf("%s history epic = merged %s, lines %v/%v, want merged with lines", project, impl.MergedAt, impl.LinesAdded, impl.LinesRemoved)
		}
		for _, row := range v.epicList(t).Epics {
			if strings.HasPrefix(row.Address, project+":history-") {
				t.Errorf("sidebar lists archived history epic %s", row.Address)
			}
		}
		var doneAgo, forkAgo, forkCreatedAgo = -1, -1, -1
		for ago := 0; ago <= 7; ago++ {
			for _, tk := range impl.Tickets {
				if tk.Identifier == "03" && tk.DoneAt.Format(time.RFC3339) == day(ago) {
					doneAgo = ago
				}
				if tk.Identifier == "03a" && tk.DoneAt.Format(time.RFC3339) == day(ago) {
					forkAgo = ago
				}
				if tk.Identifier == "03a" && tk.CreatedAt.Format(time.RFC3339) == day(ago) {
					forkCreatedAgo = ago
				}
			}
		}
		if doneAgo < 0 || forkAgo < 0 || forkCreatedAgo < 0 {
			t.Errorf("%s done ticket, fork done and fork created days = %d/%d/%d, want each on a day of the rule", project, doneAgo, forkAgo, forkCreatedAgo)
		}
		wantAt(project+" merged_at", impl.MergedAt, mergedAgoOf(project))
		wantAt(project+" Design completed_at", design.CompletedAt, designDoneAgoOf(project))

		followUps := tickets.LoadEpicAt(filepath.Join(store, "follow-ups"))
		wantTickets := 2
		if project == apiProject {
			wantTickets = 3 // the judging follow-up and two done ones
			entries, err := os.ReadDir(store)
			if err != nil {
				t.Fatalf("read %s store: %v", project, err)
			}
			n := 0
			for _, e := range entries {
				if strings.HasPrefix(e.Name(), "follow-ups") {
					n++
				}
			}
			if n != 1 {
				t.Errorf("%s has %d follow-ups epics, want 1", project, n)
			}
		}
		if len(followUps.Tickets) != wantTickets {
			t.Errorf("%s follow-ups epic has %d follow-ups, want %d", project, len(followUps.Tickets), wantTickets)
		}
		for _, tk := range followUps.Tickets {
			if tk.IsDone() && tk.CreatedAt.Format("2006-01-02") == tk.DoneAt.Format("2006-01-02") {
				t.Errorf("%s/%s created and finished on the same day %s", project, tk.Identifier, tk.DoneAt)
			}
		}
	}
}

func mergedAgoOf(project string) int {
	return map[string]int{webProject: 5, apiProject: 3, mobileProject: 1}[project]
}

func designDoneAgoOf(project string) int {
	return map[string]int{webProject: 3, apiProject: 1, mobileProject: 0}[project]
}

func TestMarketing(t *testing.T) {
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
