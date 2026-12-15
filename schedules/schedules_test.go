package schedules

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func newStore(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "proj"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "proj", "project.json"), []byte(`{"name":"proj"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	return NewStore(dir), dir
}

func valid() Schedule {
	return Schedule{
		Name:   "Nightly Report",
		Prompt: "Summarise the day.\n\nBe brief.",
		Days:   []time.Weekday{time.Monday, time.Friday},
		Times:  []string{"09:30", "08:00"},
	}
}

func TestRoundTrip(t *testing.T) {
	st, dir := newStore(t)
	created, err := st.Create("proj", valid())
	if err != nil {
		t.Fatal(err)
	}
	if created.Slug != "nightly-report" || created.LateLimitHours != 2 {
		t.Fatalf("created = %+v", created)
	}
	if _, err := os.Stat(filepath.Join(dir, "proj", ".schedules", "nightly-report.md")); err != nil {
		t.Fatal(err)
	}
	got, err := st.Get("proj", "nightly-report")
	if err != nil {
		t.Fatal(err)
	}
	if got.Prompt != valid().Prompt || got.Project != "proj" || !reflect.DeepEqual(got.Times, []string{"08:00", "09:30"}) {
		t.Fatalf("got = %+v", got)
	}
	items, err := st.List()
	if err != nil || len(items) != 1 || !items[0].Registered || items[0].Slug != "nightly-report" {
		t.Fatalf("List = %+v, %v", items, err)
	}

	upd := valid()
	upd.Name = "Renamed"
	upd.LateLimitHours = 0.5
	updated, err := st.Update("proj", "nightly-report", upd)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Slug != "nightly-report" || updated.Name != "Renamed" || updated.LateLimitHours != 0.5 {
		t.Fatalf("updated = %+v", updated)
	}
	if !updated.CreatedAt.Equal(created.CreatedAt) || updated.UpdatedAt.Before(created.UpdatedAt) {
		t.Fatalf("times: created %v, updated %+v", created.CreatedAt, updated)
	}
	if again, _ := st.List(); len(again) != 1 {
		t.Fatalf("rename made %d files", len(again))
	}

	if err := st.Delete("proj", "nightly-report"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Get("proj", "nightly-report"); err != ErrNotFound {
		t.Fatalf("Get after delete = %v", err)
	}
}

func TestCreate_SlugCollisionRefused(t *testing.T) {
	st, _ := newStore(t)
	if _, err := st.Create("proj", valid()); err != nil {
		t.Fatal(err)
	}
	other := valid()
	other.Name = "nightly   report!"
	if _, err := st.Create("proj", other); ReasonOf(err) != ReasonSlugExists {
		t.Fatalf("err = %v, want %s", err, ReasonSlugExists)
	}
}

func TestUpdate_ProjectChangeRefused(t *testing.T) {
	st, _ := newStore(t)
	if _, err := st.Create("proj", valid()); err != nil {
		t.Fatal(err)
	}
	s := valid()
	s.Project = "other"
	if _, err := st.Update("proj", "nightly-report", s); ReasonOf(err) != ReasonInvalidProject {
		t.Fatalf("err = %v, want %s", err, ReasonInvalidProject)
	}
}

func TestCreate_UnknownProjectRefused(t *testing.T) {
	st, _ := newStore(t)
	for _, p := range []string{"missing", "", "../x", ".hidden"} {
		if _, err := st.Create(p, valid()); ReasonOf(err) != ReasonInvalidProject {
			t.Errorf("project %q: err = %v", p, err)
		}
	}
}

func TestValidate_Reasons(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Schedule)
		want   string
	}{
		{"empty name", func(s *Schedule) { s.Name = "  " }, ReasonEmptyName},
		{"empty prompt", func(s *Schedule) { s.Prompt = "" }, ReasonEmptyPrompt},
		{"no days", func(s *Schedule) { s.Days = nil }, ReasonNoDays},
		{"no times", func(s *Schedule) { s.Times = nil }, ReasonNoTimes},
		{"bad time 24:00", func(s *Schedule) { s.Times = []string{"24:00"} }, ReasonInvalidTime},
		{"bad time 9:30", func(s *Schedule) { s.Times = []string{"9:30"} }, ReasonInvalidTime},
		{"bad time minutes", func(s *Schedule) { s.Times = []string{"10:60"} }, ReasonInvalidTime},
		{"negative late limit", func(s *Schedule) { s.LateLimitHours = -1 }, ReasonInvalidLateLimit},
		{"bad harness", func(s *Schedule) { s.Harness = "gemini" }, ReasonInvalidHarness},
		{"ok codex", func(s *Schedule) { s.Harness = "codex" }, ""},
		{"bad tier", func(s *Schedule) { s.Tier = "huge" }, ReasonInvalidTier},
		{"ok strongest", func(s *Schedule) { s.Tier = "strongest" }, ""},
		{"ok decimal late limit", func(s *Schedule) { s.LateLimitHours = 1.5 }, ""},
		{"ok 23:59", func(s *Schedule) { s.Times = []string{"00:00", "23:59"} }, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := valid()
			tc.mutate(&s)
			if got := ReasonOf(Validate(&s)); got != tc.want {
				t.Fatalf("reason = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestValidate_DuplicateTimesCollapse(t *testing.T) {
	s := valid()
	s.Times = []string{"09:00", "09:00", "08:00"}
	s.Days = []time.Weekday{time.Friday, time.Friday}
	if err := Validate(&s); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(s.Times, []string{"08:00", "09:00"}) || len(s.Days) != 1 {
		t.Fatalf("times = %v, days = %v", s.Times, s.Days)
	}
}

func TestAction_RoundTripEachAction(t *testing.T) {
	for _, a := range Actions {
		t.Run(string(a), func(t *testing.T) {
			st, dir := newStore(t)
			s := valid()
			s.Action = a
			wantText := s.Prompt
			if a == ActionCleanup || a == ActionDailyFullCheck {
				s.Prompt, wantText = "", ""
			}
			created, err := st.Create("proj", s)
			if err != nil {
				t.Fatal(err)
			}
			got, err := st.Get("proj", created.Slug)
			if err != nil || got.Action != a || got.Prompt != wantText {
				t.Fatalf("got = %+v, %v", got, err)
			}
			if a != ActionAgentPrompt {
				raw, err := os.ReadFile(filepath.Join(dir, "proj", ".schedules", created.Slug+".md"))
				if err != nil {
					t.Fatal(err)
				}
				if _, body, _ := strings.Cut(strings.TrimPrefix(string(raw), "---\n"), "\n---\n"); strings.TrimSpace(body) != "" {
					t.Errorf("non-agent body = %q, want empty", body)
				}
			}
		})
	}
}

func TestAction_MissingMeansAgentPromptAndUnknownIsSkipped(t *testing.T) {
	st, dir := newStore(t)
	write := func(name, body string) {
		path := filepath.Join(dir, "proj", ".schedules", name+".md")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	head := "name: X\ndays: [1]\ntimes: [\"09:00\"]\nlate_limit_hours: 2\n"
	write("old", "---\nversion: 1\n"+head+"---\nDo it.\n")
	write("odd", "---\nversion: 2\naction: teleport\n"+head+"---\n")
	write("future", "---\nversion: 99\n"+head+"---\nDo it.\n")
	items, err := st.List()
	if err != nil || len(items) != 1 || items[0].Slug != "old" || items[0].Action.Normalized() != ActionAgentPrompt {
		t.Fatalf("items = %+v, %v", items, err)
	}
	for _, slug := range []string{"odd", "future"} {
		if _, err := st.Get("proj", slug); ReasonOf(err) != ReasonUnsupported {
			t.Errorf("Get(%s) err = %v", slug, err)
		}
	}
}

func TestAction_DailyFullCheckRules(t *testing.T) {
	st, _ := newStore(t)
	s := valid()
	s.Action = ActionDailyFullCheck
	if _, err := st.Create("proj", s); ReasonOf(err) != ReasonDailyCheckText {
		t.Fatalf("with text err = %v", err)
	}
	s.Prompt = ""
	s.Name = "Daily A"
	if _, err := st.Create("proj", s); err != nil {
		t.Fatal(err)
	}
	s.Name = "Daily B"
	if _, err := st.Create("proj", s); err != nil {
		t.Fatal(err)
	}
	s.Action, s.Prompt, s.Name = ActionShell, "", "Sh"
	if _, err := st.Create("proj", s); ReasonOf(err) != ReasonEmptyPrompt {
		t.Fatalf("empty shell err = %v", err)
	}
}

func TestAction_UpdateKeepsAction(t *testing.T) {
	st, _ := newStore(t)
	s := valid()
	s.Action = ActionShell
	created, err := st.Create("proj", s)
	if err != nil {
		t.Fatal(err)
	}
	created.Action = ActionCleanup
	if _, err := st.Update("proj", created.Slug, created); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.Get("proj", created.Slug); got.Action != ActionShell || got.Prompt == "" {
		t.Fatalf("got = %+v", got)
	}
}

func TestLoad_UnknownFutureKeyStillLoads(t *testing.T) {
	st, dir := newStore(t)
	path := filepath.Join(dir, "proj", ".schedules", "cron.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "---\nversion: 1\nname: Cron\ncron: \"0 9 * * 1\"\ndays: [1]\ntimes: [\"09:00\"]\nlate_limit_hours: 2\n---\nDo it.\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := st.Get("proj", "cron")
	if err != nil || got.Name != "Cron" || got.Prompt != "Do it." {
		t.Fatalf("got = %+v, %v", got, err)
	}
}

func TestGet_ReportsRegistered(t *testing.T) {
	st, dir := newStore(t)
	if _, err := st.Create("proj", valid()); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "gone", ".schedules", "a.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "---\nversion: 1\nname: A\ndays: [2]\ntimes: [\"10:00\"]\nlate_limit_hours: 2\n---\nHi\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		project, slug string
		want          bool
	}{{"proj", "nightly-report", true}, {"gone", "a", false}} {
		it, err := st.Get(c.project, c.slug)
		if err != nil || it.Registered != c.want {
			t.Fatalf("Get(%s) = %+v, %v; want Registered=%v", c.project, it, err, c.want)
		}
	}
}

func TestDays_FormatParseRoundTrip(t *testing.T) {
	all := []time.Weekday{time.Sunday, time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday, time.Saturday}
	names := FormatDays(all)
	if !reflect.DeepEqual(names, []string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"}) {
		t.Fatalf("FormatDays = %v", names)
	}
	got, err := ParseDays(names)
	if err != nil || !reflect.DeepEqual(got, all) {
		t.Fatalf("ParseDays = %v, %v", got, err)
	}
	if _, err := ParseDays([]string{"funday"}); err == nil {
		t.Fatal("want error for an unknown day")
	}
}

func TestList_UnregisteredProjectDirectory(t *testing.T) {
	st, dir := newStore(t)
	path := filepath.Join(dir, "gone", ".schedules", "a.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "---\nversion: 1\nname: A\ndays: [2]\ntimes: [\"10:00\"]\nlate_limit_hours: 2\n---\nHi\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	items, err := st.List()
	if err != nil || len(items) != 1 {
		t.Fatalf("items = %+v, %v", items, err)
	}
	if items[0].Registered || items[0].Project != "gone" || items[0].Slug != "a" {
		t.Fatalf("item = %+v", items[0])
	}
}
