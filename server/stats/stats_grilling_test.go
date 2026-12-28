package stats_test

import (
	"encoding/json"
	"fmt"
	"github.com/elentok/gx/server/servertest/rigs"
	"net/http"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire/statspage"
)

func grillItem(id string, at time.Time, q, w int) conversations.GrillingItem {
	return conversations.GrillingItem{MessageID: id, At: at, Questions: q, Words: w}
}

// grillingStats serves /v1/stats with the given records seeded straight into
// the conversations dir.
func grillingStats(t *testing.T, recs []conversations.Record) (get func(query string) statspage.Stats) {
	t.Helper()
	h, base := rigs.StartEpicDetail(t, func(store string) {
		rigs.WriteProjectEpic(t, store, "proj", "design", "---\nkind: map\nstatus: open\n---\n", nil)
	})

	for _, r := range recs {
		if r.RecordedAt.IsZero() {
			r.RecordedAt = time.Now()
		}
		if err := conversations.Save(h.ConversationsDir, r); err != nil {
			t.Fatal(err)
		}
	}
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

func amountAt(t *testing.T, s statspage.Stats, series []statspage.StatsAmount, n int) statspage.StatsAmount {
	t.Helper()
	i := slices.Index(s.Days, statsDate(n))
	if i < 0 {
		t.Fatalf("day %s not in %v", statsDate(n), s.Days)
	}
	return series[i]
}

func TestStats_GrillingCountsLandOnTheirLocalDays(t *testing.T) {
	t.Parallel()
	late := statsNoon(3).Add(11*time.Hour + 59*time.Minute) // 23:59 local
	early := late.Add(2 * time.Minute)                      // 00:01 next local day
	get := grillingStats(t, []conversations.Record{
		{ID: "a", Ticket: "proj:design/01", Design: true, Grilling: []conversations.GrillingItem{
			grillItem("m1", late, 2, 40), grillItem("m2", early, 1, 10), grillItem("m3", early, 3, 5),
		}},
	})
	s := get("?range=30")
	if got := amountAt(t, s, s.Grilling.Words, 3); got.Value != 40 || got.NoData {
		t.Errorf("words before midnight = %+v, want 40", got)
	}
	if got := amountAt(t, s, s.Grilling.Words, 2); got.Value != 15 {
		t.Errorf("words after midnight = %+v, want 15", got)
	}
	if got := amountAt(t, s, s.Grilling.Questions, 2); got.Value != 4 {
		t.Errorf("questions after midnight = %+v, want 4", got)
	}
}

func TestStats_AMarkedSessionRecordChangesNoGrillingCount(t *testing.T) {
	t.Parallel()
	real := conversations.Record{ID: "a", Ticket: "proj:design/01", Design: true, Grilling: []conversations.GrillingItem{grillItem("m1", statsNoon(3), 2, 40)}}
	marked := conversations.Record{ID: "m", Ticket: "proj:design/01", Design: true, Kind: conversations.KindSession,
		Grilling: []conversations.GrillingItem{grillItem("m2", statsNoon(3), 5, 90)}}
	without := grillingStats(t, []conversations.Record{real})("?range=30")
	with := grillingStats(t, []conversations.Record{real, marked})("?range=30")
	if !reflect.DeepEqual(with.Grilling, without.Grilling) {
		t.Errorf("grilling with a marked record = %+v, want %+v", with.Grilling, without.Grilling)
	}
}

func TestStats_GrillingHatchesBeforeTheFirstItemAndZeroesAfter(t *testing.T) {
	t.Parallel()
	get := grillingStats(t, []conversations.Record{
		{ID: "a", Ticket: "proj:design/01", Design: true, Grilling: []conversations.GrillingItem{grillItem("m1", statsNoon(5), 1, 9)}},
	})
	s := get("?range=30")
	if got := amountAt(t, s, s.Grilling.Words, 6); !got.NoData {
		t.Errorf("day before first item = %+v, want no_data", got)
	}
	if got := amountAt(t, s, s.Grilling.Words, 5); got.NoData || got.Value != 9 {
		t.Errorf("first item day = %+v, want 9", got)
	}
	if got := amountAt(t, s, s.Grilling.Questions, 2); got.NoData || got.Value != 0 {
		t.Errorf("empty later day = %+v, want 0", got)
	}
}

func TestStats_GrillingNothingCountedIsAllNoData(t *testing.T) {
	t.Parallel()
	get := grillingStats(t, []conversations.Record{
		{ID: "uncounted", Ticket: "proj:design/01", Design: true},
		{ID: "impl", Ticket: "proj:loop/01", Grilling: []conversations.GrillingItem{grillItem("m1", statsNoon(2), 1, 9)}},
	})
	s := get("?range=30")
	for _, series := range [][]statspage.StatsAmount{s.Grilling.Words, s.Grilling.Questions} {
		if len(series) != len(s.Days) {
			t.Fatalf("series has %d points, want %d", len(series), len(s.Days))
		}
		for i, a := range series {
			if !a.NoData {
				t.Errorf("day %s = %+v, want no_data", s.Days[i], a)
			}
		}
	}
}

func TestStats_GrillingCountsAMessageOnce(t *testing.T) {
	t.Parallel()
	item := grillItem("same", statsNoon(2), 1, 7)
	get := grillingStats(t, []conversations.Record{
		{ID: "a", Ticket: "proj:design/01", Design: true, Grilling: []conversations.GrillingItem{item}},
		{ID: "b", Ticket: "proj:design/02", Design: true, Grilling: []conversations.GrillingItem{item}},
	})
	s := get("?range=30")
	if got := amountAt(t, s, s.Grilling.Words, 2); got.Value != 7 {
		t.Errorf("words = %+v, want 7", got)
	}
}

func TestStats_GrillingCountsEveryItemOfAMessageInOneRecord(t *testing.T) {
	t.Parallel()
	items := []conversations.GrillingItem{
		grillItem("same", statsNoon(2), 0, 59), grillItem("same", statsNoon(2), 1, 125),
	}
	get := grillingStats(t, []conversations.Record{
		{ID: "a", Ticket: "proj:design/01", Design: true, Grilling: items},
		{ID: "b", Ticket: "proj:design/02", Design: true, Grilling: items},
	})
	s := get("?range=30")
	if got := amountAt(t, s, s.Grilling.Words, 2); got.Value != 184 {
		t.Errorf("words = %+v, want 184", got)
	}
	if got := amountAt(t, s, s.Grilling.Questions, 2); got.Value != 1 {
		t.Errorf("questions = %+v, want 1", got)
	}
}

func TestStats_GrillingProjectFilterKeepsTheGlobalBoundary(t *testing.T) {
	t.Parallel()
	get := grillingStats(t, []conversations.Record{
		{ID: "a", Ticket: "proj:design/01", Design: true, Grilling: []conversations.GrillingItem{grillItem("m1", statsNoon(2), 1, 7)}},
		{ID: "b", Ticket: "other:design/01", Design: true, Grilling: []conversations.GrillingItem{grillItem("m2", statsNoon(6), 1, 30)}},
	})
	s := get("?range=30&project=proj")
	if got := amountAt(t, s, s.Grilling.Words, 2); got.Value != 7 {
		t.Errorf("proj day 2 = %+v, want 7", got)
	}
	if got := amountAt(t, s, s.Grilling.Words, 6); got.NoData || got.Value != 0 {
		t.Errorf("other project's day = %+v, want 0 (counted, not hatched)", got)
	}
	if got := amountAt(t, s, s.Grilling.Words, 7); !got.NoData {
		t.Errorf("day before the global first item = %+v, want no_data", got)
	}
}

func TestStats_GrillingQuestionsPerEpic(t *testing.T) {
	t.Parallel()
	rec := func(id, ticket string, daysAgo, questions int) conversations.Record {
		return conversations.Record{ID: id, Ticket: ticket, Design: true, Grilling: []conversations.GrillingItem{
			grillItem(id, statsNoon(daysAgo), questions, 1),
		}}
	}
	get := grillingStats(t, []conversations.Record{
		// Epic a: 5 questions over two records, one before the range, on day 5.
		rec("a1", "proj:a", 40, 3),
		rec("a2", "proj:a/01", 5, 2),
		// A later summary with no question does not move the epic.
		rec("a3", "proj:a", 1, 0),
		rec("b", "proj:b", 8, 2),
		rec("old", "proj:old", 32, 9),
		rec("silent", "proj:silent", 5, 0),
		rec("loose", "", 5, 50),
		rec("other", "other:x", 5, 11),
	})
	s := get("?range=30&project=proj")
	for _, tc := range []struct {
		day      int
		avg, max float64
		noData   bool
	}{
		{day: 29, avg: 9, max: 9},  // looks back before the range
		{day: 25, noData: true},    // day 32 has left the window
		{day: 8, avg: 2, max: 2},   // a is not yet on day 40
		{day: 2, avg: 3.5, max: 5}, // a and b, 6 days apart
		{day: 1, avg: 5, max: 5},   // b has left the window
	} {
		avg, most := amountAt(t, s, s.Grilling.EpicAvg, tc.day), amountAt(t, s, s.Grilling.EpicMax, tc.day)
		wantAvg := statspage.StatsAmount{Value: tc.avg, NoData: tc.noData}
		wantMax := statspage.StatsAmount{Value: tc.max, NoData: tc.noData}
		if avg != wantAvg || most != wantMax {
			t.Errorf("day %d = %+v / %+v, want %+v / %+v", tc.day, avg, most, wantAvg, wantMax)
		}
	}
	// The range holds a and b, not old.
	g := s.Grilling
	if g.RangeEpicAvg == nil || g.RangeEpicMax == nil || *g.RangeEpicAvg != 3.5 || *g.RangeEpicMax != 5 {
		t.Errorf("range avg / max = %v / %v, want 3.5 / 5", g.RangeEpicAvg, g.RangeEpicMax)
	}
}

// With 20 epics, nearest-rank p95 would skip the biggest one.
func TestStats_GrillingMaxKeepsTheBiggestOfTwentyEpics(t *testing.T) {
	t.Parallel()
	var recs []conversations.Record
	for i := range 20 {
		id := fmt.Sprintf("e%d", i)
		questions := 1
		if i == 0 {
			questions = 100
		}
		recs = append(recs, conversations.Record{ID: id, Ticket: "proj:" + id, Design: true,
			Grilling: []conversations.GrillingItem{grillItem(id, statsNoon(2), questions, 1)}})
	}
	s := grillingStats(t, recs)("?range=30")
	if got := amountAt(t, s, s.Grilling.EpicMax, 2); got.Value != 100 {
		t.Errorf("day max = %+v, want 100", got)
	}
	if got := s.Grilling.RangeEpicMax; got == nil || *got != 100 {
		t.Errorf("range max = %v, want 100", got)
	}
}
