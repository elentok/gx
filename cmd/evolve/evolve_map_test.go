package evolve

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/conversations"
)

// mapFixture is a map whose tickets each carry one condition.
func mapFixture(t *testing.T) *evolveFixture {
	t.Helper()
	f := newEvolveFixture(t, config.EvolveContributor, false, "kind: map\n")
	issues := filepath.Join(f.epic, "issues")
	write := func(name, status, body string) {
		t.Helper()
		fm := "---\nid: \"" + name[:2] + "\"\nstatus: " + status + "\ntype: research\n---\n" + body
		if err := os.WriteFile(filepath.Join(issues, name), []byte(fm), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("01-a.md", "done", "Body.\n")
	write("02-spec-round-1.md", "done", "Body.\n")
	write("03-spec-round-2.md", "done", "Body.\n")
	write("04-many.md", "done", "Body.\n")
	write("05-huh.md", "done", "Body.\n")
	write("06-quiet.md", "done", "Body.\n")
	return f
}

func saveConv(t *testing.T, dir, id, ticket string, grilling []conversations.GrillingItem, huh ...string) {
	t.Helper()
	rec := conversations.Record{ID: id, Ticket: ticket, Grilling: grilling}
	if err := conversations.Save(dir, rec); err != nil {
		t.Fatal(err)
	}
	var items []conversations.HuhItem
	for i, q := range huh {
		items = append(items, conversations.HuhItem{Question: q, MessageID: id + string(rune('a'+i)), At: time.Now()})
	}
	if len(items) > 0 {
		if err := conversations.AppendHuh(dir, id, items); err != nil {
			t.Fatal(err)
		}
	}
}

func rounds(n int) []conversations.GrillingItem {
	var items []conversations.GrillingItem
	for i := range n {
		items = append(items, conversations.GrillingItem{MessageID: "m" + string(rune('a'+i)), Questions: 2, Words: 10})
	}
	return items
}

func runMapInputs(t *testing.T, f *evolveFixture) InputsTable {
	t.Helper()
	var out bytes.Buffer
	if err := runEvolveInputs(f.env, &out, "proj:epic", true); err != nil {
		t.Fatal(err)
	}
	var table InputsTable
	if err := json.Unmarshal(out.Bytes(), &table); err != nil {
		t.Fatal(err)
	}
	return table
}

func TestEvolveInputs_MapRowsAndFlags(t *testing.T) {
	t.Parallel()
	f := mapFixture(t)
	f.env.convDir = t.TempDir()
	saveConv(t, f.env.convDir, "c4", "proj:epic/04", rounds(3))
	saveConv(t, f.env.convDir, "c5", "proj:epic/05", rounds(1), "q1?", "q2?")
	saveConv(t, f.env.convDir, "c6", "proj:epic/06", rounds(2), "q3?")

	table := runMapInputs(t, f)
	if len(table.Rows) != 6 {
		t.Fatalf("rows = %d, want 6", len(table.Rows))
	}
	rows := map[string]InputsRow{}
	for _, r := range table.Rows {
		rows[r.ID] = r
	}
	want := map[string][]string{
		"01": {},
		"02": {},
		"03": {"spec-round-cap"},
		"04": {"many-rounds"},
		"05": {"huh-cluster"},
		"06": {"huh-cluster"}, // below the per-ticket count, but 3 across the map
	}
	for id, flags := range want {
		if got := rows[id].Flags; !reflect.DeepEqual(got, flags) {
			t.Errorf("ticket %s flags = %v, want %v", id, got, flags)
		}
	}
	if r := rows["04"]; r.GrillingRounds != 3 || r.Words != 30 {
		t.Errorf("ticket 04 rounds/words = %d/%d, want 3/30", r.GrillingRounds, r.Words)
	}
	if len(table.HuhClusters) != 2 {
		t.Fatalf("huh clusters = %+v, want 2", table.HuhClusters)
	}
	if c := table.HuhClusters[0]; c.Ticket != "05" || len(c.Questions) != 2 || c.Questions[0].Question != "q1?" {
		t.Errorf("first cluster = %+v", c)
	}
}

func TestEvolveInputs_MapCloseRoundNotInManyRounds(t *testing.T) {
	t.Parallel()
	f := mapFixture(t)
	f.env.convDir = t.TempDir()
	// Message ids count once across records, so each record needs its own.
	withClose := func(id string, n int) []conversations.GrillingItem {
		items := append(rounds(n), conversations.GrillingItem{MessageID: "close", Questions: 1, Words: 10, Shared: true})
		for i := range items {
			items[i].MessageID = id + items[i].MessageID
		}
		return items
	}
	saveConv(t, f.env.convDir, "c4", "proj:epic/04", withClose("c4", 2))
	saveConv(t, f.env.convDir, "c6", "proj:epic/06", withClose("c6", 3))

	rows := map[string]InputsRow{}
	for _, r := range runMapInputs(t, f).Rows {
		rows[r.ID] = r
	}
	if r := rows["04"]; r.GrillingRounds != 3 || !reflect.DeepEqual(r.Flags, []string{}) {
		t.Errorf("ticket 04 rounds/flags = %d/%v, want 3 and no flags", r.GrillingRounds, r.Flags)
	}
	if r := rows["06"]; r.GrillingRounds != 4 || !reflect.DeepEqual(r.Flags, []string{"many-rounds"}) {
		t.Errorf("ticket 06 rounds/flags = %d/%v, want 4 and many-rounds", r.GrillingRounds, r.Flags)
	}
}

func TestEvolveInputs_MapCountsEveryItemOfAMessageInOneRecord(t *testing.T) {
	t.Parallel()
	f := mapFixture(t)
	f.env.convDir = t.TempDir()
	items := []conversations.GrillingItem{{MessageID: "m", Words: 59}, {MessageID: "m", Questions: 1, Words: 125}}
	saveConv(t, f.env.convDir, "c4", "proj:epic/04", items)
	saveConv(t, f.env.convDir, "c4-fork", "proj:epic/04", items)

	for _, r := range runMapInputs(t, f).Rows {
		if r.ID == "04" && (r.GrillingRounds != 1 || r.Words != 184) {
			t.Errorf("ticket 04 rounds/words = %d/%d, want 1/184", r.GrillingRounds, r.Words)
		}
	}
}

func TestEvolveInputs_MapDesignSessionRows(t *testing.T) {
	t.Parallel()
	f := mapFixture(t)
	f.env.convDir = t.TempDir()
	// Message ids count once across records, so each record needs its own.
	own := func(id string, n int) []conversations.GrillingItem {
		items := rounds(n)
		for i := range items {
			items[i].MessageID = id + items[i].MessageID
		}
		return items
	}
	saveConv(t, f.env.convDir, "c4", "proj:epic/04", own("c4", 3))
	saveConv(t, f.env.convDir, "c6", "proj:epic/06", nil, "ticket q?")
	saveConv(t, f.env.convDir, "d-big", "proj:epic", own("d-big", 4))
	saveConv(t, f.env.convDir, "d-huh", "proj:epic", own("d-huh", 1), "q1?", "q2?")
	saveConv(t, f.env.convDir, "d-quiet", "proj:epic", nil)
	saveConv(t, f.env.convDir, "other", "proj:epic2", own("other", 3))
	f.env.homeDir = t.TempDir()
	// A real record id is a UUID, too long to be a ticket identifier, and a real
	// machine has a state dir.
	f.env.stateDir = t.TempDir()
	const uuid = "3f2b9c1e-8a4d-4e7b-9f10-2c6d5a8b7e41"
	saveConv(t, f.env.convDir, uuid, "proj:epic", nil)
	transcript := filepath.Join(f.env.homeDir, ".claude", "projects", "p", uuid+".jsonl")
	if err := os.MkdirAll(filepath.Dir(transcript), 0o755); err != nil {
		t.Fatal(err)
	}
	turn := `{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"design talk"}]}}` + "\n"
	if err := os.WriteFile(transcript, []byte(turn), 0o644); err != nil {
		t.Fatal(err)
	}

	table := runMapInputs(t, f)
	if len(table.Rows) != 10 {
		t.Fatalf("rows = %d, want 6 tickets and 4 sessions", len(table.Rows))
	}
	rows := map[string]InputsRow{}
	var order []string
	for _, r := range table.Rows {
		rows[r.ID] = r
		order = append(order, r.ID)
	}
	if r := rows[uuid]; r.Type != "design-session" || len(r.Digests) != 1 || r.Digests[0].File == "" {
		t.Errorf("uuid row = %+v, want a design-session with one digest file", r)
	}
	if want := []string{"d-big", "04", "d-huh"}; !reflect.DeepEqual(order[:3], want) {
		t.Errorf("row order = %v, want %v first", order, want)
	}
	for i := 1; i < len(table.Rows); i++ {
		if len(table.Rows[i-1].Flags) == 0 && len(table.Rows[i].Flags) > 0 {
			t.Errorf("flagged row after an unflagged one: %v", order)
		}
	}
	want := map[string][]string{
		"d-big":   {"many-rounds"},
		"d-huh":   {"huh-cluster"},
		"d-quiet": {},
		"06":      {"huh-cluster"}, // 3 across the map only with the session's answers
	}
	for id, flags := range want {
		if got := rows[id].Flags; !reflect.DeepEqual(got, flags) {
			t.Errorf("row %s flags = %v, want %v", id, got, flags)
		}
	}
	big := rows["d-big"]
	if big.Type != "design-session" || big.GrillingRounds != 4 || big.Words != 40 || !reflect.DeepEqual(big.Sessions, []string{"d-big"}) {
		t.Errorf("d-big row = %+v", big)
	}
	digests := rows[uuid].Digests
	if len(digests) != 1 || digests[0].File == "" {
		t.Fatalf("uuid digests = %+v, want one file", digests)
	}
	if _, err := os.Stat(filepath.Join(table.DigestDir, digests[0].File)); err != nil {
		t.Error(err)
	}
	if d := rows["d-quiet"].Digests; len(d) != 1 || d[0].Source != "missing" {
		t.Errorf("d-quiet digests = %+v, want missing", d)
	}
	clustered := map[string]int{}
	for _, c := range table.HuhClusters {
		clustered[c.Ticket] = len(c.Questions)
	}
	if want := map[string]int{"06": 1, "d-huh": 2}; !reflect.DeepEqual(clustered, want) {
		t.Errorf("huh clusters = %v, want %v", clustered, want)
	}
}

// specRoundFixture makes spec-round tickets 02 and 03 with created_at 10 and 30
// minutes after specBase.
var specBase = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func specRoundFixture(t *testing.T) *evolveFixture {
	t.Helper()
	f := mapFixture(t)
	f.env.convDir = t.TempDir()
	f.env.homeDir = t.TempDir()
	f.env.stateDir = t.TempDir()
	for name, minutes := range map[string]int{"02-spec-round-1.md": 10, "03-spec-round-2.md": 30} {
		fm := "---\nid: \"" + name[:2] + "\"\nstatus: done\ntype: research\ncreated_at: " +
			specBase.Add(time.Duration(minutes)*time.Minute).Format(time.RFC3339) + "\n---\nBody.\n"
		if err := os.WriteFile(filepath.Join(f.epic, "issues", name), []byte(fm), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

// saveAsked saves a record whose one item asked questions minutes after specBase.
func saveAsked(t *testing.T, f *evolveFixture, id, ticket string, minutes int) {
	t.Helper()
	at := specBase.Add(time.Duration(minutes) * time.Minute)
	items := []conversations.GrillingItem{{MessageID: id + "-m", At: at, Questions: 2, Words: 10}}
	rec := conversations.Record{ID: id, Ticket: ticket, RecordedAt: at, Grilling: items}
	if err := conversations.Save(f.env.convDir, rec); err != nil {
		t.Fatal(err)
	}
}

func sessionsOf(table InputsTable) map[string][]string {
	got := map[string][]string{}
	for _, r := range table.Rows {
		got[r.ID] = r.Sessions
	}
	return got
}

func TestEvolveInputs_MapSpecRoundRowShowsAskingSession(t *testing.T) {
	t.Parallel()
	f := specRoundFixture(t)
	const asker = "3f2b9c1e-8a4d-4e7b-9f10-2c6d5a8b7e41"
	saveAsked(t, f, asker, "proj:epic/01", 5)   // filed under a ticket address
	saveAsked(t, f, "late", "proj:epic/04", 15) // after round 1's created_at
	saveAsked(t, f, "second", "proj:epic", 25)
	saveAsked(t, f, "other-epic", "proj:epic2", 9) // later than asker, not this map
	// A fork repeats the second record's message id and is recorded after it.
	fork := conversations.Record{ID: "fork", Ticket: "proj:epic/05", RecordedAt: specBase.Add(28 * time.Minute),
		Grilling: []conversations.GrillingItem{{MessageID: "second-m", At: specBase.Add(25 * time.Minute), Questions: 2}}}
	if err := conversations.Save(f.env.convDir, fork); err != nil {
		t.Fatal(err)
	}
	transcript := filepath.Join(f.env.homeDir, ".claude", "projects", "p", asker+".jsonl")
	if err := os.MkdirAll(filepath.Dir(transcript), 0o755); err != nil {
		t.Fatal(err)
	}
	turn := `{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"design talk"}]}}` + "\n"
	if err := os.WriteFile(transcript, []byte(turn), 0o644); err != nil {
		t.Fatal(err)
	}

	table := runMapInputs(t, f)
	got := sessionsOf(table)
	if want := []string{asker}; !reflect.DeepEqual(got["02"], want) {
		t.Errorf("round 1 sessions = %v, want %v", got["02"], want)
	}
	if want := []string{"second"}; !reflect.DeepEqual(got["03"], want) {
		t.Errorf("round 2 sessions = %v, want %v", got["03"], want)
	}
	if !reflect.DeepEqual(got["01"], []string{asker}) || !reflect.DeepEqual(got["04"], []string{"late"}) || len(got["05"]) != 0 {
		t.Errorf("ticket rows sessions = %v, want 01 the asker, 04 late and 05 none", got)
	}
	for _, r := range table.Rows {
		if r.ID != "02" {
			continue
		}
		if len(r.Digests) != 1 || r.Digests[0].File == "" {
			t.Fatalf("round 1 digests = %+v, want one file", r.Digests)
		}
		if _, err := os.Stat(filepath.Join(table.DigestDir, r.Digests[0].File)); err != nil {
			t.Error(err)
		}
	}
}

func TestEvolveInputs_MapTicketRowListsCountedSessions(t *testing.T) {
	t.Parallel()
	f := specRoundFixture(t)
	// Ids sort against recorded time, so only the latter gives this order.
	saveAsked(t, f, "z-first", "proj:epic/04", 1)
	saveAsked(t, f, "a-second", "proj:epic/04", 2)
	fork := conversations.Record{ID: "fork", Ticket: "proj:epic/04", RecordedAt: specBase.Add(3 * time.Minute),
		Grilling: []conversations.GrillingItem{{MessageID: "z-first-m", Questions: 2, Words: 10}}}
	if err := conversations.Save(f.env.convDir, fork); err != nil {
		t.Fatal(err)
	}
	saveConv(t, f.env.convDir, "huh-only", "proj:epic/05", nil, "q?")
	transcript := filepath.Join(f.env.homeDir, ".claude", "projects", "p", "huh-only.jsonl")
	if err := os.MkdirAll(filepath.Dir(transcript), 0o755); err != nil {
		t.Fatal(err)
	}
	turn := `{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"huh talk"}]}}` + "\n"
	if err := os.WriteFile(transcript, []byte(turn), 0o644); err != nil {
		t.Fatal(err)
	}

	table := runMapInputs(t, f)
	got := sessionsOf(table)
	if want := []string{"z-first", "a-second"}; !reflect.DeepEqual(got["04"], want) {
		t.Errorf("ticket 04 sessions = %v, want %v", got["04"], want)
	}
	if want := []string{"huh-only"}; !reflect.DeepEqual(got["05"], want) {
		t.Errorf("ticket 05 sessions = %v, want %v", got["05"], want)
	}
	for _, r := range table.Rows {
		if r.ID != "05" {
			continue
		}
		if len(r.Digests) != 1 || r.Digests[0].File == "" {
			t.Fatalf("ticket 05 digests = %+v, want one file", r.Digests)
		}
		if _, err := os.Stat(filepath.Join(table.DigestDir, r.Digests[0].File)); err != nil {
			t.Error(err)
		}
	}
}

func TestEvolveInputs_MapSpecRoundUncountedLaterRecordLeavesNoSession(t *testing.T) {
	t.Parallel()
	f := specRoundFixture(t)
	saveAsked(t, f, "asker", "proj:epic/01", 5)
	// Not counted yet (Grilling nil), recorded after the asked item and before created_at.
	pending := conversations.Record{ID: "pending", Ticket: "proj:epic/06", RecordedAt: specBase.Add(8 * time.Minute)}
	if err := conversations.Save(f.env.convDir, pending); err != nil {
		t.Fatal(err)
	}

	got := sessionsOf(runMapInputs(t, f))
	if len(got["02"]) != 0 {
		t.Errorf("round 1 sessions = %v, want none", got["02"])
	}
}

func TestEvolveInputs_MapBelowThresholdsNoFlags(t *testing.T) {
	t.Parallel()
	f := mapFixture(t)
	for _, name := range []string{"02-spec-round-1.md", "03-spec-round-2.md"} {
		if err := os.Remove(filepath.Join(f.epic, "issues", name)); err != nil {
			t.Fatal(err)
		}
	}
	f.env.convDir = t.TempDir()
	saveConv(t, f.env.convDir, "c4", "proj:epic/04", rounds(2), "only one?")
	saveConv(t, f.env.convDir, "c5", "proj:epic/05", rounds(1), "another?")

	for _, r := range runMapInputs(t, f).Rows {
		if len(r.Flags) != 0 {
			t.Errorf("ticket %s flags = %v, want none", r.ID, r.Flags)
		}
	}
}

func TestEvolveInputs_MapSpecRoundCapFlagsFromTheCappingRoundOn(t *testing.T) {
	t.Parallel()
	f := mapFixture(t)
	body := "---\nid: \"07\"\nstatus: done\ntype: research\n---\nBody.\n"
	if err := os.WriteFile(filepath.Join(f.epic, "issues", "07-spec-round-3.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	got := map[string][]string{}
	for _, r := range runMapInputs(t, f).Rows {
		got[r.ID] = r.Flags
	}
	for id, want := range map[string][]string{"02": {}, "03": {"spec-round-cap"}, "07": {"spec-round-cap"}} {
		if !reflect.DeepEqual(got[id], want) {
			t.Errorf("ticket %s flags = %v, want %v", id, got[id], want)
		}
	}
}

func TestEvolveInputs_MapBodyFlags(t *testing.T) {
	t.Parallel()
	const mark = "- fix it (stories/scope changed)\n"
	cases := []struct {
		name      string
		mapBody   string
		childBody string
		want      []string
	}{
		{name: "re-review section only", mapBody: "## Re-review findings\n\n- fix it\n", want: []string{"re-review"}},
		{name: "marker in first review", mapBody: "## Review findings\n\n" + mark, want: []string{"scope-changed"}},
		{name: "marker in re-review", mapBody: "## Re-review findings\n\n" + mark, want: []string{"re-review", "scope-changed"}},
		{name: "marker outside the sections", mapBody: "## Notes\n\n" + mark + "\n## Review findings\n\n- fix it\n"},
		{name: "child ticket only", childBody: "## Review findings\n\n" + mark + "\n## Re-review findings\n\n" + mark},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := mapFixture(t)
			write := func(path, content string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(f.epic, path), []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			write("ticket.md", "---\nstatus: open\nkind: map\n---\n\n# epic\n\n"+c.mapBody)
			write("issues/01-a.md", "---\nid: \"01\"\nstatus: done\ntype: research\n---\n"+c.childBody)

			table := runMapInputs(t, f)
			if !reflect.DeepEqual(table.MapFlags, c.want) {
				t.Errorf("map flags = %v, want %v", table.MapFlags, c.want)
			}
			for _, r := range table.Rows {
				for _, fl := range r.Flags {
					if fl == "re-review" || fl == "scope-changed" {
						t.Errorf("ticket %s carries a map flag: %v", r.ID, r.Flags)
					}
				}
			}

			var out bytes.Buffer
			if err := runEvolveInputs(f.env, &out, "proj:epic", false); err != nil {
				t.Fatal(err)
			}
			line := "map flags: " + strings.Join(c.want, ",") + "\n"
			if got := strings.Contains(out.String(), "map flags:"); got != (c.want != nil) {
				t.Errorf("map flags line present = %v in:\n%s", got, out.String())
			} else if got && !strings.Contains(out.String(), line) {
				t.Errorf("output lacks %q:\n%s", line, out.String())
			}
		})
	}
}

func TestEvolveInputs_MapHasNoQueueFlags(t *testing.T) {
	t.Parallel()
	f := mapFixture(t) // no run log, no metrics: done tickets must not read metrics-missing
	for _, r := range runMapInputs(t, f).Rows {
		for _, fl := range r.Flags {
			if fl == "metrics-missing" {
				t.Errorf("ticket %s carries a queue flag: %v", r.ID, r.Flags)
			}
		}
	}
}
