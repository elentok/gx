package stats_test

import (
	"encoding/json"
	"github.com/elentok/gx/server/servertest/rigs"
	"log/slog"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/server/broker"
	"github.com/elentok/gx/server/index"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/rest"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire/statspage"
	"github.com/elentok/gx/tokenledger"
)

// statsToday is read once, so a run that crosses midnight keeps its day names.
var statsToday = time.Now()

// statsNoon is local noon n days before today: a stamp that stays on its day in any zone.
func statsNoon(n int) time.Time {
	return time.Date(statsToday.Year(), statsToday.Month(), statsToday.Day()-n, 12, 0, 0, 0, time.Local)
}

func statsStamp(n int) string { return statsNoon(n).UTC().Format(time.RFC3339) }

func statsDate(n int) string { return statsNoon(n).Format("2006-01-02") }

func statsAt(t *testing.T, s statspage.Stats, series []int, n int) int {
	t.Helper()
	i := slices.Index(s.Days, statsDate(n))
	if i < 0 {
		t.Fatalf("day %s not in %v", statsDate(n), s.Days)
	}
	return series[i]
}

func statsFixture(t *testing.T) (get func(query string) statspage.Stats) {
	t.Helper()
	loop := "---\nstatus: open\n---\n"
	return statsStore(t, func(store string) {
		rigs.WriteProjectEpic(t, store, "proj", "loop", loop, map[string]string{
			"01-a.md": rigs.IssueMD("01", "done", "done_at: "+statsStamp(1)+"\n", "A"),
			"02-b.md": rigs.IssueMD("02", "done", "done_at: "+statsStamp(1)+"\n", "B"),
			"03-c.md": rigs.IssueMD("03", "done", "", "C"),
			"04-d.md": rigs.IssueMD("04", "open", "", "D"),
			"05-e.md": rigs.IssueMD("05", "done", "done_at: "+statsStamp(100)+"\n", "E"),
		})
		rigs.WriteProjectEpic(t, store, "proj", "design", "---\nkind: map\nstatus: open\n---\n", map[string]string{
			"01-a.md": rigs.IssueMD("01", "done", "done_at: "+statsStamp(1)+"\n", "A"),
		})
		// 01:00 local on day 3 is still day 4 in UTC.
		local := statsNoon(3).Add(-11 * time.Hour).UTC().Format(time.RFC3339)
		rigs.WriteProjectEpic(t, store, "proj", "zone", loop, map[string]string{
			"01-a.md": rigs.IssueMD("01", "done", "done_at: "+local+"\n", "A"),
		})
		rigs.WriteProjectEpic(t, store, "proj", "merged", "---\nstatus: done\nmerged_at: "+statsStamp(2)+"\n---\n", map[string]string{
			"01-a.md": rigs.IssueMD("01", "done", "done_at: "+statsStamp(2)+"\n", "A"),
		})
		rigs.WriteProjectEpic(t, store, "proj", ".archive/old", "---\nstatus: done\nmerged_at: "+statsStamp(2)+"\n---\n", map[string]string{
			"01-a.md": rigs.IssueMD("01", "done", "done_at: "+statsStamp(2)+"\n", "A"),
		})
		rigs.WriteProjectEpic(t, store, "other", "loop", loop, map[string]string{
			"01-a.md": rigs.IssueMD("01", "done", "done_at: "+statsStamp(1)+"\n", "A"),
		})
	})
}

// statsStore serves the store built by setup. TestMain keeps the local zone
// away from UTC, so a UTC-day bucket would disagree with the local one.
func statsStore(t *testing.T, setup func(store string)) (get func(query string) statspage.Stats) {
	t.Helper()
	h, base := rigs.StartEpicDetail(t, setup)
	return func(query string) statspage.Stats {
		t.Helper()
		code, body := servertest.WebDo(t, h, http.MethodGet, base+"/v1/stats"+query)
		if code != http.StatusOK {
			t.Fatalf("GET /v1/stats%s = %d: %s", query, code, body)
		}
		var s statspage.Stats
		if err := json.Unmarshal([]byte(body), &s); err != nil {
			t.Fatalf("body %q: %v", body, err)
		}
		return s
	}
}

func TestStats_ATicketChangedBetweenRequestsChangesTheSecondPayload(t *testing.T) {
	t.Parallel()
	var ticket string
	get := statsStore(t, func(store string) {
		ticket = filepath.Join(store, "proj", "loop", "issues", "01-a.md")
		rigs.WriteProjectEpic(t, store, "proj", "loop", "---\nstatus: open\n---\n", map[string]string{
			"01-a.md": rigs.IssueMD("01", "done", "done_at: "+statsStamp(1)+"\n", "A"),
		})
	})
	first := get("?range=30")
	if n := statsAt(t, first, first.Throughput.TicketsMerged, 1); n != 1 {
		t.Fatalf("tickets merged on day 1 = %d, want 1", n)
	}

	moved := rigs.IssueMD("01", "done", "done_at: "+statsStamp(2)+"\n", "A")
	if err := fsutil.WriteFileAtomic(ticket, []byte(moved)); err != nil {
		t.Fatal(err)
	}
	// Parallel requests share the one cache.
	for i := range 4 {
		t.Run("request"+strconv.Itoa(i), func(t *testing.T) {
			t.Parallel()
			second := get("?range=30")
			if d1, d2 := statsAt(t, second, second.Throughput.TicketsMerged, 1), statsAt(t, second, second.Throughput.TicketsMerged, 2); d1 != 0 || d2 != 1 {
				t.Errorf("tickets merged on days 1 and 2 = %d, %d, want 0, 1", d1, d2)
			}
		})
	}
}

func TestStats_AgingOutOneOffsChangesNoNumber(t *testing.T) {
	t.Parallel()
	var store string
	get := statsStore(t, func(dir string) {
		store = dir
		rigs.WriteProjectEpic(t, dir, "proj", "loop", "---\nstatus: open\n---\n", nil)
		// Finished too recently for the server's own sweep, which runs on the real clock.
		done := servertest.TicketOpts{
			Type: "prompt", Status: "done", CreatedAt: statsStamp(6), DoneAt: statsStamp(5),
			TotalTokens: 100, ActualCost: 1.5,
		}
		servertest.WriteTicketWith(t, dir, "proj", "one-offs", "01", "a", done)
		servertest.WriteTicketWith(t, dir, "proj", "one-offs-archived", "01", "b", done)
		cancelled := servertest.TicketOpts{
			Type: "prompt", Status: "cancelled", CreatedAt: statsStamp(6), CancelledAt: statsStamp(4),
			OriginalAddress: "proj:follow-ups/01",
		}
		servertest.WriteTicketWith(t, dir, "proj", "one-offs", "02", "c", cancelled)
	})
	before := get("?range=30")
	if n := statsAt(t, before, before.Throughput.TicketsMerged, 5); n != 2 {
		t.Fatalf("tickets merged before the sweep = %d, want 2", n)
	}

	log := slog.New(slog.DiscardHandler)
	reg, _, err := runs.Open(t.TempDir(), log)
	if err != nil {
		t.Fatal(err)
	}
	queue.NewOneOffs(queue.OneOffsDeps{
		Queue:       &queue.Queue{},
		Index:       index.New(store, broker.New(16), log),
		Registry:    reg,
		Log:         log,
		TicketStore: store,
	}).SweepAt(statsNoon(0).AddDate(0, 0, 40))
	left, err := filepath.Glob(filepath.Join(store, "proj", "one-offs*", "issues", "*.md"))
	if err != nil || len(left) != 0 {
		t.Fatalf("live one-offs after the sweep = %v (err %v), want none", left, err)
	}

	if after := get("?range=30"); !reflect.DeepEqual(after, before) {
		t.Errorf("stats changed by the age-out:\nbefore %+v\nafter  %+v", before, after)
	}
}

func TestStats_TicketsMergedFollowTheCountingRules(t *testing.T) {
	t.Parallel()
	get := statsFixture(t)
	s := get("?range=30")
	// day 1: loop 01+02 and other/loop 01; the map ticket, the unstamped done
	// ticket and the open ticket are left out.
	if got := statsAt(t, s, s.Throughput.TicketsMerged, 1); got != 3 {
		t.Errorf("tickets merged on day 1 = %d, want 3", got)
	}
	// the local-time bucket, not the UTC one.
	if got := statsAt(t, s, s.Throughput.TicketsMerged, 3); got != 1 {
		t.Errorf("tickets merged on local day 3 = %d, want 1", got)
	}
	// loop/05 is outside the 30-day range; merged and archived epics' tickets count.
	if got := statsAt(t, s, s.Throughput.TicketsMerged, 2); got != 2 {
		t.Errorf("tickets merged on day 2 = %d, want 2 (live and archived epic)", got)
	}
	if len(s.Days) != 30 || s.Days[len(s.Days)-1] != statsDate(0) {
		t.Errorf("days = %v, want 30 ending today %s", s.Days, statsDate(0))
	}
}

func TestStats_EpicsMergedIncludeArchives(t *testing.T) {
	t.Parallel()
	s := statsFixture(t)("?range=30")
	if got := statsAt(t, s, s.Throughput.EpicsMerged, 2); got != 2 {
		t.Errorf("epics merged on day 2 = %d, want 2 (live and archived)", got)
	}
	if got := statsAt(t, s, s.Throughput.EpicsMerged, 1); got != 0 {
		t.Errorf("epics merged on day 1 = %d, want 0", got)
	}
}

func TestStats_MapsCountAsDesignsCompletedNotEpicsMerged(t *testing.T) {
	t.Parallel()
	s := statsStore(t, func(store string) {
		// A done map carries the merged_at copied from its impl epic.
		rigs.WriteProjectEpic(t, store, "proj", "feat", "---\nkind: map\nstatus: done\ndesign_step: done\ncompleted_at: "+statsStamp(3)+"\nmerged_at: "+statsStamp(1)+"\n---\n", nil)
		rigs.WriteProjectEpic(t, store, "proj", "emptied", "---\nkind: map\nstatus: done\ncompleted_at: "+statsStamp(5)+"\n---\n", nil)
		rigs.WriteProjectEpic(t, store, "proj", "feat-impl", "---\nstatus: done\nmerged_at: "+statsStamp(1)+"\n---\n", nil)
		rigs.WriteProjectEpic(t, store, "proj", "open-map", "---\nkind: map\nstatus: open\n---\n", nil)
		rigs.WriteProjectEpic(t, store, "proj", "an-backlog", "---\nkind: backlog\nstatus: done\ncompleted_at: "+statsStamp(4)+"\nmerged_at: "+statsStamp(1)+"\n---\n", nil)
	})("?range=30")
	for _, c := range []struct {
		name   string
		series []int
		day    int
		want   int
	}{
		{"backlog is not a completed design", s.Throughput.DesignsCompleted, 4, 0},
		{"emptied charting map is not a completed design", s.Throughput.DesignsCompleted, 5, 0},
		{"epics merged: impl only", s.Throughput.EpicsMerged, 1, 1},
		{"epics merged: map completion is not a merge", s.Throughput.EpicsMerged, 3, 0},
		{"designs completed: on completed_at", s.Throughput.DesignsCompleted, 3, 1},
		{"designs completed: not on merged_at", s.Throughput.DesignsCompleted, 1, 0},
	} {
		if got := statsAt(t, s, c.series, c.day); got != c.want {
			t.Errorf("%s: day %d = %d, want %d", c.name, c.day, got, c.want)
		}
	}
}

func TestStats_ProjectFilter(t *testing.T) {
	t.Parallel()
	get := statsFixture(t)
	s := get("?range=30&project=other")
	if got := statsAt(t, s, s.Throughput.TicketsMerged, 1); got != 1 {
		t.Errorf("other: tickets merged on day 1 = %d, want 1", got)
	}
	if got := statsAt(t, s, s.Throughput.EpicsMerged, 2); got != 0 {
		t.Errorf("other: epics merged on day 2 = %d, want 0", got)
	}
}

func TestStats_Ranges(t *testing.T) {
	t.Parallel()
	get := statsFixture(t)
	// The length of the two-week window depends on the weekday.
	for _, query := range []string{"", "?range=14"} {
		s := get(query)
		n := len(s.Days)
		if s.Range != 14 || n < 8 || n > 14 || len(s.Throughput.TicketsMerged) != n {
			t.Fatalf("%q: range %d, %d days, %d points", query, s.Range, n, len(s.Throughput.TicketsMerged))
		}
		first, err := time.ParseInLocation("2006-01-02", s.Days[0], time.Local)
		if err != nil || first.Weekday() != time.Sunday {
			t.Errorf("%q: first day = %q (%v), want a Sunday", query, s.Days[0], err)
		}
		if today := time.Now().Format("2006-01-02"); s.Days[n-1] != today {
			t.Errorf("%q: last day = %q, want %q", query, s.Days[n-1], today)
		}
	}
	for query, want := range map[string]int{"?range=30": 30, "?range=90": 90} {
		s := get(query)
		if len(s.Days) != want || len(s.Throughput.TicketsMerged) != want || s.ComingDays != nil {
			t.Errorf("%q: %d days, %d points, coming %v, want %d and none", query, len(s.Days), len(s.Throughput.TicketsMerged), s.ComingDays, want)
		}
	}
}

func TestStats_BadRangeIs400(t *testing.T) {
	t.Parallel()
	h, base := servertest.StartWeb(t)
	code, body := servertest.WebDo(t, h, http.MethodGet, base+"/v1/stats?range=7")
	if code != http.StatusBadRequest || !strings.Contains(body, "range must be 14, 30 or 90") {
		t.Errorf("range=7 = %d %q, want 400 naming 14, 30 and 90", code, body)
	}
}

func TestStats_NeedsTheWebCookie(t *testing.T) {
	t.Parallel()
	_, base := servertest.StartWeb(t)
	if code, _ := servertest.WebDoCookie(t, http.MethodGet, base+"/v1/stats", nil); code != http.StatusUnauthorized {
		t.Errorf("GET /v1/stats without cookie = %d, want 401", code)
	}
}

func TestStats_LinesOfCodeLandOnTheMergeDay(t *testing.T) {
	t.Parallel()
	s := statsStore(t, func(store string) {
		rigs.WriteProjectEpic(t, store, "proj", "a", "---\nstatus: done\nmerged_at: "+statsStamp(2)+"\nlines_added: 120\nlines_removed: 30\n---\n", nil)
		rigs.WriteProjectEpic(t, store, "proj", "b", "---\nstatus: done\nmerged_at: "+statsStamp(2)+"\nlines_added: 5\nlines_removed: 1\n---\n", nil)
		rigs.WriteProjectEpic(t, store, "proj", "unmerged", "---\nstatus: open\nlines_added: 999\nlines_removed: 999\n---\n", nil)
	})("?range=30")
	if got := statsAt(t, s, s.Throughput.LinesAdded, 2); got != 125 {
		t.Errorf("lines added on day 2 = %d, want 125", got)
	}
	if got := statsAt(t, s, s.Throughput.LinesRemoved, 2); got != 31 {
		t.Errorf("lines removed on day 2 = %d, want 31", got)
	}
	if got := statsAt(t, s, s.Throughput.LinesAdded, 1); got != 0 {
		t.Errorf("lines added on day 1 = %d, want 0", got)
	}
}

func TestStats_FollowUpsCountByOriginalAddress(t *testing.T) {
	t.Parallel()
	s := statsStore(t, func(store string) {
		created := func(n int) string { return "created_at: " + statsStamp(n) + "\n" }
		rigs.WriteProjectEpic(t, store, "proj", "follow-ups", "---\nstatus: open\n---\n", map[string]string{
			"01-a.md": rigs.IssueMD("01", "open", created(1), "A"),
			"02-b.md": rigs.IssueMD("02", "done", created(1)+"done_at: "+statsStamp(0)+"\n", "B"),
			"03-c.md": rigs.IssueMD("03", "cancelled", created(2)+"cancelled_at: "+statsStamp(1)+"\n", "C"),
		})
		rigs.WriteProjectEpic(t, store, "proj", "follow-ups-archived", "---\nstatus: open\n---\n", map[string]string{
			"10-j.md": rigs.IssueMD("10", "cancelled", "original_address: proj:follow-ups/10\n"+created(2)+"cancelled_at: "+statsStamp(1)+"\n", "J"),
			"12-l.md": rigs.IssueMD("12", "done", created(1)+"done_at: "+statsStamp(0)+"\n", "L"),
		})
		rigs.WriteProjectEpic(t, store, "proj", "loop", "---\nstatus: open\n---\n", map[string]string{
			// moved into another epic: counts by where it began.
			"09-i.md": rigs.IssueMD("09", "done", "original_address: proj:follow-ups/09\n"+created(1)+"done_at: "+statsStamp(0)+"\n", "I"),
			// a move alone does not finish it.
			"11-k.md": rigs.IssueMD("11", "open", "original_address: proj:follow-ups/11\n"+created(1), "K"),
			"13-m.md": rigs.IssueMD("13", "done", created(1)+"done_at: "+statsStamp(0)+"\n", "M"),
		})
	})("?range=30")
	for _, c := range []struct {
		name   string
		series []int
		day    int
		want   int
	}{
		{"created", s.Throughput.FollowUpsCreated, 1, 4},
		{"created", s.Throughput.FollowUpsCreated, 2, 2},
		{"finished", s.Throughput.FollowUpsFinished, 0, 2},
		{"finished", s.Throughput.FollowUpsFinished, 1, 2},
	} {
		if got := statsAt(t, s, c.series, c.day); got != c.want {
			t.Errorf("follow-ups %s on day %d = %d, want %d", c.name, c.day, got, c.want)
		}
	}
}

func TestStats_PromotedFollowUpsCountOnceByTheirOwnDates(t *testing.T) {
	t.Parallel()
	promoted := func(id string, created int) string {
		return rigs.IssueMD(id, "cancelled", "original_address: proj:follow-ups/"+id+"\ncreated_at: "+statsStamp(created)+"\ncancelled_at: "+statsStamp(created-1)+"\n", "P"+id) +
			"\n## Resolution\n\n- reason: promoted\n"
	}
	made := func(id, orig string, done int) string {
		return rigs.IssueMD(id, "done", "original_address: "+orig+"\ncreated_at: "+statsStamp(10)+"\ndone_at: "+statsStamp(done)+"\n", "T"+id)
	}
	s := statsStore(t, func(store string) {
		rigs.WriteProjectEpic(t, store, "proj", "follow-ups-archived", "---\nstatus: open\n---\n", map[string]string{
			"01-a.md": promoted("01", 9), // single
			"02-b.md": promoted("02", 8), // split into 2 tickets
			"03-c.md": promoted("03", 7), // group of 3 (with 04, 05)
			"04-d.md": promoted("04", 7),
			"05-e.md": promoted("05", 6),
		})
		rigs.WriteProjectEpic(t, store, "proj", "loop", "---\nstatus: open\n---\n", map[string]string{
			"01-a.md": made("01", "proj:follow-ups/01", 5),
			"02-b.md": made("02", "proj:follow-ups/02", 4),
			"03-c.md": made("03", "proj:follow-ups/02", 2),
			"04-d.md": made("04", "[proj:follow-ups/03, proj:follow-ups/04, proj:follow-ups/05]", 3),
		})
	})("?range=30")
	for _, c := range []struct {
		name   string
		series []int
		day    int
		want   int
	}{
		{"created", s.Throughput.FollowUpsCreated, 9, 1},
		{"created", s.Throughput.FollowUpsCreated, 8, 1},
		{"created", s.Throughput.FollowUpsCreated, 7, 2},
		{"created", s.Throughput.FollowUpsCreated, 6, 1},
		{"created", s.Throughput.FollowUpsCreated, 10, 0},
		{"finished", s.Throughput.FollowUpsFinished, 5, 1},
		{"finished", s.Throughput.FollowUpsFinished, 4, 0},
		{"finished", s.Throughput.FollowUpsFinished, 3, 3},
		{"finished", s.Throughput.FollowUpsFinished, 2, 1},
	} {
		if got := statsAt(t, s, c.series, c.day); got != c.want {
			t.Errorf("follow-ups %s on day %d = %d, want %d", c.name, c.day, got, c.want)
		}
	}
}

func TestStats_WaitingForDesignCountsOpenMapDays(t *testing.T) {
	t.Parallel()
	mapMD := func(status string, created int, completed int) string {
		md := "---\nkind: map\nstatus: " + status + "\ncreated_at: " + statsStamp(created) + "\n"
		if completed >= 0 {
			md += "completed_at: " + statsStamp(completed) + "\n"
		}
		return md + "---\n"
	}
	s := statsStore(t, func(store string) {
		rigs.WriteProjectEpic(t, store, "proj", "draft", mapMD("draft", 10, -1), nil)
		rigs.WriteProjectEpic(t, store, "proj", "open", mapMD("open", 5, -1), nil)
		rigs.WriteProjectEpic(t, store, "proj", "done", mapMD("done", 8, 4), nil)
		rigs.WriteProjectEpic(t, store, "proj", "old", mapMD("open", 100, -1), nil)
		rigs.WriteProjectEpic(t, store, "proj", "not-a-map", "---\nstatus: open\ncreated_at: "+statsStamp(5)+"\n---\n", nil)
	})("?range=30")
	// old always; open from day 5; done from day 8 until it completes on day 4.
	for day, want := range map[int]int{9: 1, 8: 2, 6: 2, 5: 3, 4: 2, 0: 2} {
		if got := statsAt(t, s, s.Throughput.WaitingForDesign, day); got != want {
			t.Errorf("waiting for design on day %d = %d, want %d", day, got, want)
		}
	}
}

func TestStats_ForksCountPerDayByDirectParentType(t *testing.T) {
	t.Parallel()
	md := func(id, typ, status, parent string, created int, body string) string {
		front := "---\nid: \"" + id + "\"\nstatus: " + status + "\ntype: " + typ + "\ncreated_at: " + statsStamp(created) + "\n"
		if parent != "" {
			front += "parent: \"" + parent + "\"\n"
		}
		return front + "---\n\n# T" + id + "\n" + body
	}
	child := func(id, parent string) string { return md(id, "implement", "open", parent, 1, "") }
	get := statsStore(t, func(store string) {
		loop := "---\nstatus: open\n---\n"
		rigs.WriteProjectEpic(t, store, "proj", "loop", loop, map[string]string{
			"01-a.md": md("01", "code-review", "open", "", 2, ""),
			"02-b.md": md("02", "verify", "open", "", 2, ""),
			"03-c.md": md("03", "implement", "open", "", 2, ""),
			"04-d.md": child("04", "01"),
			"05-e.md": child("05", "02"),
			"06-f.md": child("06", "03"),
			"07-g.md": md("07", "implement", "cancelled", "01", 1, ""),
			"08-h.md": md("08", "investigate", "open", "03", 1, ""),
			"09-i.md": md("09", "conflict-resolution", "open", "03", 1, ""),
			"10-j.md": md("10", "verify", "open", "02", 1, "\nRole: collect\n"),
			"11-k.md": md("11", "verify", "open", "02", 1, ""),
			"12-l.md": child("12", "04"),
			"13-m.md": md("13", "implement", "cancelled", "03", 1, "\n## Resolution\n\n- reason: promoted\n"),
		})
		rigs.WriteProjectEpic(t, store, "proj", ".archive/old", loop, map[string]string{
			"01-a.md": md("01", "code-review", "done", "", 4, ""),
			"02-b.md": md("02", "implement", "done", "01", 3, ""),
		})
		rigs.WriteProjectEpic(t, store, "other", "loop", loop, map[string]string{
			"01-a.md": md("01", "verify", "open", "", 2, ""),
			"02-b.md": child("02", "01"),
		})
	})
	for _, c := range []struct {
		query                     string
		day                       int
		codeReview, verify, other int
	}{
		{"?range=30", 1, 2, 3, 3}, // both projects
		{"?range=30", 2, 0, 0, 0},
		{"?range=30", 3, 1, 0, 0},
		{"?range=30&project=other", 1, 0, 1, 0},
		{"?range=30&project=other", 3, 0, 0, 0},
	} {
		s := get(c.query)
		tp := s.Throughput
		got := [3]int{statsAt(t, s, tp.ForksCodeReview, c.day), statsAt(t, s, tp.ForksVerify, c.day), statsAt(t, s, tp.ForksOther, c.day)}
		if want := [3]int{c.codeReview, c.verify, c.other}; got != want {
			t.Errorf("%s day %d: forks [code-review verify other] = %v, want %v", c.query, c.day, got, want)
		}
	}
}

func statsAmountAt(t *testing.T, s statspage.Stats, series []statspage.StatsAmount, n int) statspage.StatsAmount {
	t.Helper()
	i := slices.Index(s.Days, statsDate(n))
	if i < 0 {
		t.Fatalf("day %s not in %v", statsDate(n), s.Days)
	}
	return series[i]
}

func costGroupOf(t *testing.T, s statspage.Stats, name string) statspage.StatsCostGroup {
	t.Helper()
	for _, g := range s.Cost.Groups {
		if g.Group == name {
			return g
		}
	}
	t.Fatalf("no cost group %q in %+v", name, s.Cost.Groups)
	return statspage.StatsCostGroup{}
}

func TestStats_CostFollowsTheLedgerAndProjectFilter(t *testing.T) {
	t.Parallel()
	h, base := rigs.StartEpicDetail(t, func(string) {})
	today := time.Now().Format("2006-01-02")
	add := func(project, group, harness string, tokens int64, dollars float64) {
		t.Helper()
		err := h.Server.Limits().AddLedgerTokens(tokenledger.Delta{
			Key:    tokenledger.Key{Day: today, Project: project, Group: group, Harness: harness},
			Tokens: tokens, Dollars: dollars,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	add("proj", tokenledger.GroupQueue, "claude", 100, 1)
	add("proj", tokenledger.GroupQueue, "codex", 50, 0)
	add("other", tokenledger.GroupOneOff, "claude", 7, 0.5)
	get := func(query string) statspage.Stats {
		t.Helper()
		code, body := servertest.WebDo(t, h, http.MethodGet, base+"/v1/stats"+query)
		if code != http.StatusOK {
			t.Fatalf("GET /v1/stats%s = %d: %s", query, code, body)
		}
		var s statspage.Stats
		if err := json.Unmarshal([]byte(body), &s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	last := func(a []statspage.StatsAmount) statspage.StatsAmount { return a[len(a)-1] }

	all := get("?range=30")
	// The web legend follows this order.
	var order []string
	for _, g := range all.Cost.Groups {
		order = append(order, g.Group)
	}
	if want := []string{"Queue", "Design", "Triage", "Judge", "One-off", "Other"}; !slices.Equal(order, want) {
		t.Errorf("cost group order = %v, want %v", order, want)
	}
	if q := costGroupOf(t, all, tokenledger.GroupQueue); last(q.Tokens).Value != 150 || last(q.Spend).Value != 1 || q.Harness[len(q.Harness)-1]["codex"].Tokens != 50 {
		t.Errorf("queue today = %+v", q)
	}
	if o := costGroupOf(t, all, tokenledger.GroupOneOff); last(o.Tokens).Value != 7 {
		t.Errorf("one-off today = %+v", o)
	}
	if got := all.Cost.Sources[len(all.Cost.Sources)-1]; got != "live" {
		t.Errorf("today source = %q, want live", got)
	}
	if !all.Cost.Partial || all.Cost.Sources[0] != "stamp" {
		t.Errorf("partial = %v, first source = %q, want partial stamp days", all.Cost.Partial, all.Cost.Sources[0])
	}

	filtered := get("?range=30&project=proj")
	if o := costGroupOf(t, filtered, tokenledger.GroupOneOff); last(o.Tokens).Value != 0 {
		t.Errorf("one-off under project=proj = %+v, want none", o)
	}
	if q := costGroupOf(t, filtered, tokenledger.GroupQueue); last(q.Tokens).Value != 150 {
		t.Errorf("queue under project=proj = %+v", q)
	}
}

func TestStats_TokensAndSpendSplitDesignAndImplementation(t *testing.T) {
	t.Parallel()
	stamp := func(tokens int, cost string) string {
		return "total_tokens: " + strconv.Itoa(tokens) + "\nactual_cost: " + cost + "\n"
	}
	done := func(day int) string { return "done_at: " + statsStamp(day) + "\n" }
	s := statsStore(t, func(store string) {
		rigs.WriteProjectEpic(t, store, "proj", "design", "---\nkind: map\nstatus: done\ncompleted_at: "+statsStamp(2)+"\n"+stamp(100, "1.0")+"---\n", map[string]string{
			"01-a.md": rigs.IssueMD("01", "done", done(3)+stamp(30, "0.3"), "A"),
			"02-b.md": rigs.IssueMD("02", "done", done(2)+stamp(20, "0.2"), "B"),
		})
		rigs.WriteProjectEpic(t, store, "proj", "old-map", "---\nkind: map\nstatus: done\ncompleted_at: "+statsStamp(8)+"\n---\n", nil)
		rigs.WriteProjectEpic(t, store, "proj", "loop", "---\nstatus: open\n---\n", map[string]string{
			"01-a.md": rigs.IssueMD("01", "done", done(4)+stamp(100, "1.0"), "A"),
			"02-b.md": rigs.IssueMD("02", "done", done(4), "B"),
			"03-c.md": rigs.IssueMD("03", "done", done(5), "C"),
			"04-d.md": rigs.IssueMD("04", "cancelled", "cancelled_at: "+statsStamp(6)+"\n", "D"),
			"05-e.md": rigs.IssueMD("05", "done", done(7)+stamp(0, "0"), "E"),
		})
	})("?range=30")
	design, queue := costGroupOf(t, s, tokenledger.GroupDesign), costGroupOf(t, s, tokenledger.GroupQueue)
	cases := []struct {
		name   string
		series []statspage.StatsAmount
		day    int
		want   statspage.StatsAmount
	}{
		{"design tokens: ticket", design.Tokens, 3, statspage.StatsAmount{Value: 30}},
		{"design tokens: ticket plus map remainder", design.Tokens, 2, statspage.StatsAmount{Value: 70}},
		{"design spend: ticket plus map remainder", design.Spend, 2, statspage.StatsAmount{Value: 0.7}},
		{"design: unstamped pre-recording map", design.Tokens, 8, statspage.StatsAmount{NoData: true}},
		{"design: no finished items", design.Tokens, 4, statspage.StatsAmount{}},
		{"queue tokens: mixed day is data", queue.Tokens, 4, statspage.StatsAmount{Value: 100}},
		{"queue spend: mixed day is data", queue.Spend, 4, statspage.StatsAmount{Value: 1}},
		{"queue: only unstamped is no data", queue.Tokens, 5, statspage.StatsAmount{NoData: true}},
		{"queue spend: only unstamped is no data", queue.Spend, 5, statspage.StatsAmount{NoData: true}},
		{"queue: only a cancel is zero", queue.Tokens, 6, statspage.StatsAmount{}},
		{"queue: stamped zero is data", queue.Tokens, 7, statspage.StatsAmount{}},
		{"queue: no finished items", queue.Tokens, 9, statspage.StatsAmount{}},
		{"queue: map days are not queue", queue.Tokens, 2, statspage.StatsAmount{}},
	}
	for _, c := range cases {
		got := statsAmountAt(t, s, c.series, c.day)
		if math.Abs(got.Value-c.want.Value) > 1e-9 || got.NoData != c.want.NoData {
			t.Errorf("%s on day %d = %+v, want %+v", c.name, c.day, got, c.want)
		}
	}
}

func TestStats_BacklogDoneTicketsAreNotMergedOrCosted(t *testing.T) {
	t.Parallel()
	s := statsStore(t, func(store string) {
		rigs.WriteProjectEpic(t, store, "proj", "an-backlog", "---\nkind: backlog\nstatus: open\n---\n", map[string]string{
			"01-a.md": rigs.IssueMD("01", "done", "done_at: "+statsStamp(2)+"\ntotal_tokens: 50\nactual_cost: 0.5\n", "A"),
		})
	})("?range=30")
	if got := statsAt(t, s, s.Throughput.TicketsMerged, 2); got != 0 {
		t.Errorf("TicketsMerged = %d, want 0", got)
	}
	queue := costGroupOf(t, s, tokenledger.GroupQueue)
	if got := statsAmountAt(t, s, queue.Tokens, 2); got != (statspage.StatsAmount{}) {
		t.Errorf("queue tokens = %+v, want zero", got)
	}
}

func TestStats_InitiativeDoneTicketsAreNotMergedOrCosted(t *testing.T) {
	t.Parallel()
	s := statsStore(t, func(store string) {
		rigs.WriteProjectEpic(t, store, "proj", "an-initiative", "---\nkind: initiative\nstatus: open\n---\n", map[string]string{
			"01-a.md": rigs.IssueMD("01", "done", "done_at: "+statsStamp(2)+"\ntotal_tokens: 50\nactual_cost: 0.5\n", "A"),
		})
	})("?range=30")
	if got := statsAt(t, s, s.Throughput.TicketsMerged, 2); got != 0 {
		t.Errorf("TicketsMerged = %d, want 0", got)
	}
	queue := costGroupOf(t, s, tokenledger.GroupQueue)
	if got := statsAmountAt(t, s, queue.Tokens, 2); got != (statspage.StatsAmount{}) {
		t.Errorf("queue tokens = %+v, want zero", got)
	}
}

func frictionYAML(body string) string { return "friction:\n" + body }

func TestStats_FrictionLandsOnTheStampDayAndSplitsReasons(t *testing.T) {
	t.Parallel()
	done := func(day int) string { return "done_at: " + statsStamp(day) + "\n" }
	reasons := []string{"a", "b", "c", "d", "e", "f"}
	s := statsStore(t, func(store string) {
		var pauses string
		for i, r := range reasons {
			pauses += "    " + r + ": " + strconv.Itoa(10-i) + "\n"
		}
		rigs.WriteProjectEpic(t, store, "proj", "loop", "---\nstatus: open\n---\n", map[string]string{
			"01-a.md": rigs.IssueMD("01", "done", done(2)+frictionYAML("  pauses_by_reason:\n"+pauses+
				"  run_events:\n    conflict_hit: 2\n  pause_endings:\n    web: 3\n    tui: 1\n    cli: 1\n    gx: 4\n    unknown: 1\n"+
				"  person_pause_secs: [10, 30, 50, 70]\n"), "A"),

			"02-b.md": rigs.IssueMD("02", "cancelled", "cancelled_at: "+statsStamp(3)+"\n"+
				frictionYAML("  pauses_by_reason:\n    f: 1\n"), "B"),

			"03-c.md": rigs.IssueMD("03", "done", done(2), "C"),
			"04-d.md": rigs.IssueMD("04", "done", done(100)+frictionYAML("  pauses_by_reason:\n    z: 9\n"), "D"),
		})
	})("?range=30")
	f := s.Friction
	if want := []string{"a", "b", "c", "d", "e", "other"}; !slices.Equal(f.PauseReasons, want) {
		t.Errorf("pause reasons = %v, want %v", f.PauseReasons, want)
	}
	i2, i3 := slices.Index(s.Days, statsDate(2)), slices.Index(s.Days, statsDate(3))
	if got := f.PausesByReason[i2]; got["a"] != 10 || got["f"] != 5 || len(got) != 6 {
		t.Errorf("day 2 pauses = %v, want every reason kept", got)
	}
	if got := f.PausesByReason[i3]; got["f"] != 1 || len(got) != 1 {
		t.Errorf("cancelled ticket pauses = %v, want f:1 on its cancel day", got)
	}
	if got := f.RunEvents[i2]["conflict_hit"]; got != 2 {
		t.Errorf("conflict_hit = %d, want 2", got)
	}
	if got := f.PauseEndings[i2]; got["gx"] != 4 || got["unknown"] != 1 || got["web"] != 3 {
		t.Errorf("endings = %v", got)
	}
	if f.WebShare == nil || math.Abs(*f.WebShare-0.6) > 1e-9 {
		t.Errorf("web share = %v, want 0.6 (3 of 5 person-ended)", f.WebShare)
	}
	if f.MedianResumeSec == nil || *f.MedianResumeSec != 40 {
		t.Errorf("median resume = %v, want 40", f.MedianResumeSec)
	}
}

func launchYAML(stamps ...[2]int) string {
	out := "launch:\n"
	for _, s := range stamps {
		out += "  - claimed_at: " + statsStamp(s[0]) + "\n    total_ms: " + strconv.Itoa(s[1]) +
			"\n    worktree_ms: 100\n    deps_ms: 200\n    agent_ms: 300\n    prompt_ms: 400\n"
	}
	return out
}

func TestStats_LaunchCountsEachLaunchOnItsClaimDay(t *testing.T) {
	t.Parallel()
	done := func(day int) string { return "done_at: " + statsStamp(day) + "\n" }
	s := statsStore(t, func(store string) {
		rigs.WriteProjectEpic(t, store, "proj", "loop", "---\nstatus: open\n---\n", map[string]string{
			"01-a.md": rigs.IssueMD("01", "done", done(3)+launchYAML([2]int{1, 10000}, [2]int{2, 30000}), "A"),
			"02-b.md": rigs.IssueMD("02", "done", done(3)+launchYAML([2]int{2, 20000}), "B"),
			"03-c.md": rigs.IssueMD("03", "open", launchYAML([2]int{2, 99999}), "C"),
		})
	})("?range=30")
	l := s.Launch
	if l.Count != 3 || l.MedianMs == nil || *l.MedianMs != 20000 {
		t.Errorf("count/median = %d, %v, want 3, 20000", l.Count, l.MedianMs)
	}
	if l.ShareUnderTgt == nil || math.Abs(*l.ShareUnderTgt-1.0/3) > 1e-9 {
		t.Errorf("share under target = %v, want 1/3", l.ShareUnderTgt)
	}
	i1, i2, i5 := slices.Index(s.Days, statsDate(1)), slices.Index(s.Days, statsDate(2)), slices.Index(s.Days, statsDate(5))
	if l.Days[i1].Value != 10000 || l.Days[i2].Value != 25000 || !l.Days[i5].NoData {
		t.Errorf("days = %+v %+v %+v, want 10000, 25000, no data", l.Days[i1], l.Days[i2], l.Days[i5])
	}
	if l.StepMedianMs["worktree"] != 100 || l.StepMedianMs["prompt"] != 400 || len(l.StepMedianMs) != 4 {
		t.Errorf("step medians = %v", l.StepMedianMs)
	}
}

func TestStats_LaunchSetupStepAppearsOnlyWhenStampsHaveIt(t *testing.T) {
	t.Parallel()
	withSetup := launchYAML([2]int{1, 10000}) + "    setup_ms: 700\n"
	withSetup2 := launchYAML([2]int{1, 10000}) + "    setup_ms: 900\n"
	s := statsStore(t, func(store string) {
		rigs.WriteProjectEpic(t, store, "proj", "loop", "---\nstatus: open\n---\n", map[string]string{
			"01-a.md": rigs.IssueMD("01", "done", "done_at: "+statsStamp(3)+"\n"+withSetup, "A"),
			"02-b.md": rigs.IssueMD("02", "done", "done_at: "+statsStamp(3)+"\n"+withSetup2, "B"),
			"03-c.md": rigs.IssueMD("03", "done", "done_at: "+statsStamp(3)+"\n"+launchYAML([2]int{1, 10000}), "C"),
		})
	})("?range=30")
	if got := s.Launch.StepMedianMs["setup"]; got != 800 || len(s.Launch.StepMedianMs) != 5 {
		t.Errorf("step medians = %v, want setup 800 over the two stamps with it, five steps", s.Launch.StepMedianMs)
	}
}

func TestStats_LaunchExactlyAtTargetIsUnderTarget(t *testing.T) {
	t.Parallel()
	s := statsStore(t, func(store string) {
		rigs.WriteProjectEpic(t, store, "proj", "loop", "---\nstatus: open\n---\n", map[string]string{
			"01-a.md": rigs.IssueMD("01", "done", "done_at: "+statsStamp(3)+"\n"+launchYAML([2]int{1, 15000}), "A"),
			"02-b.md": rigs.IssueMD("02", "done", "done_at: "+statsStamp(3)+"\n"+launchYAML([2]int{1, 15001}), "B"),
		})
	})("?range=30")
	if s.Launch.ShareUnderTgt == nil || *s.Launch.ShareUnderTgt != 0.5 {
		t.Errorf("share under target = %v, want 0.5", s.Launch.ShareUnderTgt)
	}
}

func TestStats_LaunchEmptyRangeIsNoData(t *testing.T) {
	t.Parallel()
	s := statsStore(t, func(store string) {
		rigs.WriteProjectEpic(t, store, "proj", "loop", "---\nstatus: open\n---\n", map[string]string{
			"01-a.md": rigs.IssueMD("01", "done", "done_at: "+statsStamp(2)+"\n", "A"),
		})
	})("?range=30")
	l := s.Launch
	if l.Count != 0 || l.MedianMs != nil || l.ShareUnderTgt != nil || len(l.StepMedianMs) != 0 || !l.Days[0].NoData {
		t.Errorf("launch = %+v, want no data", l)
	}
}

func TestStats_FrictionWithoutPersonEndingsHasNoHeadlines(t *testing.T) {
	t.Parallel()
	s := statsStore(t, func(store string) {
		rigs.WriteProjectEpic(t, store, "proj", "loop", "---\nstatus: open\n---\n", map[string]string{
			"01-a.md": rigs.IssueMD("01", "done", "done_at: "+statsStamp(1)+"\n"+
				frictionYAML("  pause_endings:\n    gx: 2\n"), "A"),

			"02-b.md": rigs.IssueMD("02", "done", "done_at: "+statsStamp(1)+"\n", "B"),
		})
	})("?range=30")
	if s.Friction.WebShare != nil || s.Friction.MedianResumeSec != nil {
		t.Errorf("headlines = %v, %v, want none", s.Friction.WebShare, s.Friction.MedianResumeSec)
	}
	if len(s.Friction.PauseReasons) != 0 {
		t.Errorf("reasons = %v, want none", s.Friction.PauseReasons)
	}
	if got := s.Friction.PausesByReason[0]; got == nil || len(got) != 0 {
		t.Errorf("empty day = %v, want {}", got)
	}
}

func TestStats_MentalHealthCountsRestRecordsPerLocalDay(t *testing.T) {
	t.Parallel()
	h, base := rigs.StartEpicDetail(t, func(string) {})
	// Written in UTC, so bucketing by the UTC day would misplace it.
	nearMidnight := statsNoon(2).Add(-11*time.Hour - 30*time.Minute).UTC()
	recs := []rest.Record{
		{Kind: rest.RecordBreakStart, Time: statsNoon(1)},
		{Kind: rest.RecordBreakStart, Time: statsNoon(1).Add(time.Hour)},
		{Kind: rest.RecordBreakDropped, Time: statsNoon(1).Add(2 * time.Hour), Started: statsNoon(1).Add(time.Hour)},
		{Kind: rest.RecordUnlock, Time: statsNoon(1), Rest: rest.KindBreak},
		{Kind: rest.RecordUnlock, Time: statsNoon(1), Rest: rest.KindBedtime},
		{Kind: rest.RecordUnlock, Time: statsNoon(1), Rest: rest.KindBedtime},
		{Kind: rest.RecordBreakStart, Time: nearMidnight},
		{Kind: rest.RecordBreakStart, Time: statsNoon(20)},
	}
	dir := filepath.Join(h.StateDir, rest.RecordsDirName)
	byFile := map[string][]string{}
	for _, r := range recs {
		line, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		f := r.Time.Format("2006-01-02") + ".jsonl"
		byFile[f] = append(byFile[f], string(line))
	}
	for f, lines := range byFile {
		if err := os.WriteFile(filepath.Join(dir, f), []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	get := func(query string) statspage.Stats {
		code, body := servertest.WebDo(t, h, http.MethodGet, base+"/v1/stats"+query)
		if code != http.StatusOK {
			t.Fatalf("GET /v1/stats%s = %d: %s", query, code, body)
		}
		var s statspage.Stats
		if err := json.Unmarshal([]byte(body), &s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := get("?range=14&project=nope")
	m := s.MentalHealth
	if n := len(s.Days); len(m.BreakStarts) != n || len(m.BreakUnlocks) != n || len(m.BedtimeUnlocks) != n {
		t.Fatalf("series lengths = %d/%d/%d, want %d", len(m.BreakStarts), len(m.BreakUnlocks), len(m.BedtimeUnlocks), n)
	}
	if got := statsAt(t, s, m.BreakStarts, 1); got != 1 {
		t.Errorf("break starts day 1 = %d, want 1 (two starts minus one dropped)", got)
	}
	if got := statsAt(t, s, m.BreakUnlocks, 1); got != 1 {
		t.Errorf("break unlocks day 1 = %d, want 1", got)
	}
	if got := statsAt(t, s, m.BedtimeUnlocks, 1); got != 2 {
		t.Errorf("bedtime unlocks day 1 = %d, want 2", got)
	}
	if got := statsAt(t, s, m.BreakStarts, 2); got != 1 {
		t.Errorf("break starts day 2 = %d, want 1 (local day, not UTC day)", got)
	}
	if slices.Max(m.BreakStarts) > 1 {
		t.Errorf("day 20 start leaked into range 14: %v", m.BreakStarts)
	}
	month := get("?range=30")
	if got := statsAt(t, month, month.MentalHealth.BreakStarts, 20); got != 1 {
		t.Errorf("break starts day 20 in range 30 = %d, want 1", got)
	}
}

func TestStats_MentalHealthIsZeroFilledWithoutRecords(t *testing.T) {
	t.Parallel()
	s := statsStore(t, func(string) {})("?range=14")
	m := s.MentalHealth
	for name, series := range map[string][]int{"starts": m.BreakStarts, "break": m.BreakUnlocks, "bed": m.BedtimeUnlocks} {
		if series == nil || len(series) != len(s.Days) || slices.Max(series) != 0 {
			t.Errorf("%s = %v, want %d zeros", name, series, len(s.Days))
		}
	}
}
