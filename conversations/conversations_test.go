package conversations_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/conversations"
)

var at = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

func TestGrillingAndDesignRoundTrip(t *testing.T) {
	root := t.TempDir()
	items := []conversations.GrillingItem{{MessageID: "m1", At: at, Questions: 2, Words: 9}}
	if err := conversations.Save(root, conversations.Record{ID: "c1", Design: true, Grilling: items}); err != nil {
		t.Fatal(err)
	}
	got, err := conversations.Read(root, "c1")
	if err != nil {
		t.Fatal(err)
	}
	if !got.Design || !reflect.DeepEqual(got.Grilling, items) {
		t.Errorf("record = %+v, want Design and %+v", got, items)
	}
}

func TestSessionFieldsRoundTripAndMarkerIsOmittedWhenEmpty(t *testing.T) {
	root := t.TempDir()
	want := conversations.Record{ID: "c1", Name: "n", Flow: "design", Initiative: "i", InitiativeStep: "s", Kind: conversations.KindSession}
	if err := conversations.Save(root, want); err != nil {
		t.Fatal(err)
	}
	got, err := conversations.Read(root, "c1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "n" || got.Flow != "design" || got.Initiative != "i" || got.InitiativeStep != "s" || got.Kind != conversations.KindSession {
		t.Errorf("record = %+v, want the saved session fields", got)
	}
	// A ticketed save drops the marker.
	if err := conversations.Save(root, conversations.Record{ID: "c1", Ticket: "x"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := conversations.Read(root, "c1"); got.Kind != "" {
		t.Errorf("Kind = %q after a ticketed save, want empty", got.Kind)
	}
	data, err := json.Marshal(conversations.Record{ID: "c2"})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"kind"`, `"name"`, `"flow"`, `"initiative"`, `"initiative_step"`} {
		if strings.Contains(string(data), key) {
			t.Errorf("empty record JSON %s has key %s", data, key)
		}
	}
}

func TestLaterWritesKeepTheCloseFields(t *testing.T) {
	root := t.TempDir()
	closed := &conversations.Closed{PlainChat: true, At: at, Project: "p"}
	if err := conversations.Save(root, conversations.Record{ID: "c1", ChatID: "c0", LastUsedAt: at, Closed: closed, Kind: conversations.KindSession}); err != nil {
		t.Fatal(err)
	}
	for name, write := range map[string]func() error{
		"Save": func() error {
			return conversations.Save(root, conversations.Record{ID: "c1", Kind: conversations.KindSession})
		},
		"AppendHuh":    func() error { return conversations.AppendHuh(root, "c1", []conversations.HuhItem{{Title: "t"}}) },
		"SaveGrilling": func() error { return conversations.SaveGrilling(root, "c1", nil) },
		"SaveTotals":   func() error { return conversations.SaveTotals(root, "c1", conversations.Totals{TotalTokens: 1}) },
	} {
		if err := write(); err != nil {
			t.Fatal(err)
		}
		got, err := conversations.Read(root, "c1")
		if err != nil {
			t.Fatal(err)
		}
		if got.ChatID != "c0" || !got.LastUsedAt.Equal(at) || !reflect.DeepEqual(got.Closed, closed) {
			t.Errorf("after %s: record = %+v, want chat c0, last use and %+v", name, got, *closed)
		}
	}
}

// chatOnTwo saves chat "a", which closed on conversation c2 after it used c0
// and then c1. c1 holds target, the details of an earlier close, or nil.
func chatOnTwo(t *testing.T, root string, target *conversations.Closed) {
	t.Helper()
	for _, r := range []conversations.Record{
		{ID: "c0", ChatID: "a", LastUsedAt: at},
		{ID: "c1", ChatID: "a", LastUsedAt: at.Add(time.Hour), Closed: target},
		{ID: "c2", ChatID: "a", LastUsedAt: at.Add(2 * time.Hour), Closed: &conversations.Closed{At: at.Add(2 * time.Hour), Name: "taken"}},
	} {
		if err := conversations.Save(root, r); err != nil {
			t.Fatal(err)
		}
	}
}

// take saves conversation c2 for chat "b".
func take(root string) error {
	return conversations.Save(root, conversations.Record{ID: "c2", ChatID: "b", LastUsedAt: at.Add(3 * time.Hour)})
}

func readRecord(t *testing.T, root, id string) conversations.Record {
	t.Helper()
	r, err := conversations.Read(root, id)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestTakeoverKeepsTheOldChatsCloseDetails(t *testing.T) {
	for name, tc := range map[string]struct {
		target *conversations.Closed
		want   string
	}{
		"target has none":           {nil, "taken"},
		"target has an earlier one": {&conversations.Closed{At: at, Name: "earlier"}, "taken"},
		"target has a later one":    {&conversations.Closed{At: at.Add(4 * time.Hour), Name: "later"}, "later"},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			chatOnTwo(t, root, tc.target)

			if err := take(root); err != nil {
				t.Fatal(err)
			}

			got := readRecord(t, root, "c1")
			if got.Closed == nil || got.Closed.Name != tc.want {
				t.Errorf("c1 Closed = %+v, want the %q details", got.Closed, tc.want)
			}
			if !got.LastUsedAt.Equal(at.Add(time.Hour)) {
				t.Errorf("c1 LastUsedAt = %v, want it unchanged", got.LastUsedAt)
			}
			if older := readRecord(t, root, "c0"); older.Closed != nil {
				t.Errorf("c0 Closed = %+v, want none", older.Closed)
			}
			if taken := readRecord(t, root, "c2"); taken.Closed != nil || taken.ChatID != "b" {
				t.Errorf("c2 = %+v, want chat b with no close details", taken)
			}
		})
	}
}

func TestTakeoverOfAChatsOnlyConversationCopiesNothing(t *testing.T) {
	root := t.TempDir()
	for _, r := range []conversations.Record{
		{ID: "c2", ChatID: "a", LastUsedAt: at, Closed: &conversations.Closed{At: at}},
		{ID: "other", ChatID: "x", LastUsedAt: at},
	} {
		if err := conversations.Save(root, r); err != nil {
			t.Fatal(err)
		}
	}

	if err := take(root); err != nil {
		t.Fatal(err)
	}

	if got := readRecord(t, root, "other"); got.Closed != nil {
		t.Errorf("another chat's Closed = %+v, want none", got.Closed)
	}
}

func TestTakeoverWithABrokenRecordStillCopies(t *testing.T) {
	root := t.TempDir()
	chatOnTwo(t, root, nil)
	if err := os.WriteFile(filepath.Join(root, "broken.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Only a takeover reads the other records.
	if err := conversations.Save(root, conversations.Record{ID: "c2", ChatID: "a"}); err != nil {
		t.Fatalf("same chat save = %v, want no error", err)
	}
	late := conversations.Record{ID: "c2", ChatID: "b", LastUsedAt: at}
	if err := conversations.Save(root, late); err != nil {
		t.Fatalf("late save = %v, want no error", err)
	}

	err := take(root)

	if err == nil || !strings.Contains(err.Error(), "broken.json") {
		t.Errorf("takeover = %v, want the broken record's error", err)
	}
	if got := readRecord(t, root, "c1"); got.Closed == nil {
		t.Error("c1 has no close details")
	}
	if got := readRecord(t, root, "c2"); got.ChatID != "b" {
		t.Errorf("c2 chat = %q, want b", got.ChatID)
	}
}

func TestOldJSONReadsWithEmptySessionFields(t *testing.T) {
	root := t.TempDir()
	old := `{"id":"c3","dir":"/d","harness":"claude","ticket":"p:e/01","recorded_at":"2026-01-02T03:04:05Z","grilling":null}`
	if err := os.WriteFile(filepath.Join(root, "c3.json"), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := conversations.Read(root, "c3")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "" || got.Flow != "" || got.Initiative != "" || got.InitiativeStep != "" || got.Kind != "" {
		t.Errorf("old record = %+v, want empty session fields", got)
	}
}

func TestHuhRoundTripsAndOldRecordLoads(t *testing.T) {
	root := t.TempDir()
	if err := conversations.Save(root, conversations.Record{ID: "c1"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := conversations.Read(root, "c1"); got.Huh != nil {
		t.Fatalf("old record has Huh %+v, want nil", got.Huh)
	}
	items := []conversations.HuhItem{{Question: "q", Title: "t", MessageID: "m1", At: at}}
	if err := conversations.AppendHuh(root, "c1", items); err != nil {
		t.Fatal(err)
	}
	// A re-link save must keep the list.
	if err := conversations.Save(root, conversations.Record{ID: "c1", Ticket: "x"}); err != nil {
		t.Fatal(err)
	}
	got, _ := conversations.Read(root, "c1")
	if !reflect.DeepEqual(got.Huh, items) {
		t.Errorf("Huh = %+v, want %+v", got.Huh, items)
	}
}

func TestEmptyGrillingStaysCounted(t *testing.T) {
	root := t.TempDir()
	if err := conversations.Save(root, conversations.Record{ID: "c1"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := conversations.Read(root, "c1"); got.Grilling != nil {
		t.Fatalf("uncounted record has Grilling %+v, want nil", got.Grilling)
	}
	if err := conversations.SaveGrilling(root, "c1", nil); err != nil {
		t.Fatal(err)
	}
	got, _ := conversations.Read(root, "c1")
	if got.Grilling == nil || len(got.Grilling) != 0 {
		t.Errorf("Grilling = %#v, want empty non-nil", got.Grilling)
	}
}

func TestTotalsAndGrillingSavesKeepEachOther(t *testing.T) {
	root := t.TempDir()
	if err := conversations.Save(root, conversations.Record{ID: "c1", Ticket: "p:e/01"}); err != nil {
		t.Fatal(err)
	}
	items := []conversations.GrillingItem{{MessageID: "m1", At: at, Questions: 1, Words: 3}}
	if err := conversations.SaveGrilling(root, "c1", items); err != nil {
		t.Fatal(err)
	}
	if err := conversations.SaveTotals(root, "c1", conversations.Totals{TotalTokens: 7, Cost: 1.5}); err != nil {
		t.Fatal(err)
	}
	got, _ := conversations.Read(root, "c1")
	if !reflect.DeepEqual(got.Grilling, items) || got.Totals == nil || got.Totals.TotalTokens != 7 {
		t.Errorf("after totals save: %+v", got)
	}
	if err := conversations.SaveGrilling(root, "c1", nil); err != nil {
		t.Fatal(err)
	}
	if got, _ = conversations.Read(root, "c1"); got.Totals == nil || got.Totals.TotalTokens != 7 {
		t.Errorf("counts save cleared totals: %+v", got)
	}
	// A re-link save keeps both.
	if err := conversations.Save(root, conversations.Record{ID: "c1", Ticket: "p:e/02"}); err != nil {
		t.Fatal(err)
	}
	if got, _ = conversations.Read(root, "c1"); got.Totals == nil || got.Grilling == nil {
		t.Errorf("re-link save cleared fields: %+v", got)
	}
}

func TestRecordWithoutTotalsStillUndercounts(t *testing.T) {
	root := t.TempDir()
	if err := conversations.Save(root, conversations.Record{ID: "c1", Ticket: "p:e/01"}); err != nil {
		t.Fatal(err)
	}
	if err := conversations.SaveGrilling(root, "c1", nil); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := conversations.SumRecordedTotals(root, "p:e/01"); ok {
		t.Error("counts must not make a no-totals record complete")
	}
}
