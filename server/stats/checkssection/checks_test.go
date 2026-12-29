package checkssection_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/check"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire/statschecks"
	"github.com/elentok/gx/server/wire/statspage"
)

// at is the local time of hour o'clock, n days ago.
func at(n, hour int) time.Time {
	now := time.Now()
	return time.Date(now.Year(), now.Month(), now.Day()-n, hour, 0, 0, 0, time.Local)
}

// run is a record n days ago; record times are written in UTC.
func run(n, hour, exit int, r check.Record) check.Record {
	r.Time = at(n, hour).UTC().Format(time.RFC3339)
	r.Exit = exit
	if r.Scope == "" {
		r.Scope = "changed"
	}
	return r
}

func tests(failed, slow []string) []check.KindRecord {
	return []check.KindRecord{{Kind: "test", Failed: failed, Slow: slow}}
}

// serve serves a store with the projects "one" and "two" over the given record
// files. A record file needs no project in the store.
func serve(t *testing.T, files map[string][]check.Record) func(query string) statspage.Stats {
	t.Helper()
	store, data := t.TempDir(), t.TempDir()
	for _, p := range []string{"one", "two"} {
		rigs.WriteProjectEpic(t, store, p, "epic", "---\nstatus: open\n---\n", nil)
	}
	for project, recs := range files {
		path := check.RecordPath(filepath.Join(data, "gx"), project)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		lines := []byte("not json\n")
		for _, r := range recs {
			line, err := json.Marshal(r)
			if err != nil {
				t.Fatal(err)
			}
			lines = append(append(lines, line...), '\n')
		}
		if err := os.WriteFile(path, lines, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h := servertest.StartWithStore(t, store, func(c *server.Config) {
		c.WebAddr = "127.0.0.1:0"
		c.Env = append(c.Env, "XDG_DATA_HOME="+data)
	})
	hs, err := h.Client.Handshake(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return func(query string) statspage.Stats {
		t.Helper()
		code, body := servertest.WebDo(t, h, http.MethodGet, hs.WebURL+"/v1/stats"+query)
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

// point renders a point so that a whole one compares in one line.
func point(p statschecks.StatsCheckPoint) string {
	b, _ := json.Marshal(p)
	return string(b)
}

func onDay(t *testing.T, s statspage.Stats, g statschecks.StatsCheckGroup, n int) string {
	t.Helper()
	i := slices.Index(s.Days, at(n, 12).Format(limits.StatsDayLayout))
	if i < 0 || len(g.Days) != len(s.Days) {
		t.Fatalf("day %d: index %d, %d points over %d days", n, i, len(g.Days), len(s.Days))
	}
	return point(g.Days[i])
}

func wantPoint(t *testing.T, name, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %s, want %s", name, got, want)
	}
}

func TestChecks_RunsSplitIntoThreeGroups(t *testing.T) {
	t.Parallel()
	noChecks := check.Record{Scope: "full", RunMS: 9000, Kinds: tests([]string{"p.TestX"}, nil)}
	noChecksAuto := noChecks
	noChecksAuto.Auto = true
	noChecksChanged := noChecks
	noChecksChanged.Scope = "changed"
	get := serve(t, map[string][]check.Record{"one": {
		run(1, 12, 0, check.Record{Auto: true, Scope: "full", RunMS: 100}),
		run(1, 12, 1, check.Record{Auto: true, Scope: "since", RunMS: 300}),
		run(1, 12, 0, check.Record{Scope: "full", RunMS: 500}),
		run(1, 12, 0, check.Record{RunMS: 10}),
		run(1, 12, 0, check.Record{KindFilter: "test", RunMS: 20}),
		run(1, 12, 1, check.Record{Affected: &check.AffectedRecord{}, RunMS: 60}),
		run(1, 12, 3, noChecks),
		run(1, 12, 3, noChecksAuto),
		run(1, 12, 3, noChecksChanged),
	}})
	s := get("?project=one")
	for _, c := range []struct {
		name  string
		group statschecks.StatsCheckGroup
		want  string
	}{
		{"auto", s.Checks.Auto, `{"run_ms":200,"passed":1,"failed":1,"failed_tests":0}`},
		{"full", s.Checks.Full, `{"run_ms":500,"passed":1,"failed":0,"failed_tests":0}`},
		{"changed", s.Checks.Changed, `{"run_ms":20,"passed":2,"failed":1,"failed_tests":0}`},
	} {
		wantPoint(t, c.name+" day", onDay(t, s, c.group, 1), c.want)
		wantPoint(t, c.name+" range", point(c.group.Range), c.want)
		wantPoint(t, c.name+" empty day", onDay(t, s, c.group, 2), `{"passed":0,"failed":0,"failed_tests":0}`)
	}
}

func TestChecks_FailedTestsAreNamesOfFailedTestsOncePerRun(t *testing.T) {
	t.Parallel()
	kinds := []check.KindRecord{
		{Kind: "test", Failed: []string{"p.TestA", "p.TestA", "p.TestSlow", "p.TestRedAndSlow", "p.TestRedAndSlow", "p package failed"}, Slow: []string{"p.TestSlow", "p.TestRedAndSlow"}},
		{Kind: "guards", Failed: []string{"p.TestGuard"}},
	}
	get := serve(t, map[string][]check.Record{"one": {
		run(1, 12, 1, check.Record{Kinds: kinds}),
		run(1, 12, 1, check.Record{Kinds: tests([]string{"p.TestA"}, nil)}),
	}})
	s := get("?project=one")
	const want = `{"passed":0,"failed":2,"failed_tests":3}`
	wantPoint(t, "day", onDay(t, s, s.Checks.Changed, 1), want)
	wantPoint(t, "range", point(s.Checks.Changed.Range), want)
}

// A record time late in a UTC day is on the next local day.
func TestChecks_RangeRunTimeIsTheMedianOverTheRuns(t *testing.T) {
	t.Parallel()
	get := serve(t, map[string][]check.Record{"one": {
		run(2, 1, 0, check.Record{RunMS: 100}),
		run(2, 12, 0, check.Record{RunMS: 200}),
		run(2, 12, 0, check.Record{RunMS: 900}),
		run(1, 12, 0, check.Record{RunMS: 1000}),
		run(1, 12, 0, check.Record{}),
	}})
	s := get("?project=one")
	wantPoint(t, "day 2", onDay(t, s, s.Checks.Changed, 2), `{"run_ms":200,"passed":3,"failed":0,"failed_tests":0}`)
	wantPoint(t, "day 1", onDay(t, s, s.Checks.Changed, 1), `{"run_ms":1000,"passed":2,"failed":0,"failed_tests":0}`)
	wantPoint(t, "range", point(s.Checks.Changed.Range), `{"run_ms":550,"passed":5,"failed":0,"failed_tests":0}`)
}

func TestChecks_CarriesTheOldestShownRunTimes(t *testing.T) {
	t.Parallel()
	stamp := func(n, hour int) string { return at(n, hour).Format(time.RFC3339) }
	timed := check.Record{RunMS: 5}
	for _, c := range []struct {
		name            string
		recs            []check.Record
		oldest, oldTime string
	}{
		{"older run without a run time", []check.Record{run(2, 12, 0, timed), run(5, 12, 0, check.Record{})}, stamp(5, 12), stamp(2, 12)},
		{"every run has one", []check.Record{run(2, 12, 0, timed), run(1, 12, 0, timed)}, stamp(2, 12), stamp(2, 12)},
		{"same day", []check.Record{run(2, 15, 0, timed), run(2, 9, 1, check.Record{})}, stamp(2, 9), stamp(2, 15)},
		{"no run time", []check.Record{run(2, 12, 0, check.Record{})}, stamp(2, 12), ""},
		{"not shown", []check.Record{run(5, 12, 3, timed), run(60, 12, 0, timed)}, "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := serve(t, map[string][]check.Record{"one": c.recs})("?project=one")
			if s.Checks.OldestRun != c.oldest || s.Checks.OldestTimedRun != c.oldTime {
				t.Errorf("oldest = %q, timed %q; want %q, %q", s.Checks.OldestRun, s.Checks.OldestTimedRun, c.oldest, c.oldTime)
			}
		})
	}
}

func TestChecks_ReadsTheFilesOfTheShownProjects(t *testing.T) {
	t.Parallel()
	one := []check.Record{run(1, 12, 0, check.Record{})}
	get := serve(t, map[string][]check.Record{
		"one":   one,
		"two":   {one[0], one[0]},
		"stray": {one[0], one[0], one[0], one[0]},
	})
	for query, want := range map[string]int{
		"":                          3,
		"?project=one":              1,
		"?project=stray":            4,
		"?project=missing":          0,
		"?project=..%2Fcheck%2Fone": 0,
	} {
		if got := get(query).Checks.Changed.Range.Passed; got != want {
			t.Errorf("%q: passed = %d, want %d", query, got, want)
		}
	}
}

func TestChecks_Range90CountsARunOf60DaysAgo(t *testing.T) {
	t.Parallel()
	get := serve(t, map[string][]check.Record{"one": {run(60, 12, 0, check.Record{})}})
	for query, want := range map[string]int{"?range=30": 0, "?range=90": 1} {
		if got := get(query).Checks.Changed.Range.Passed; got != want {
			t.Errorf("%q: passed = %d, want %d", query, got, want)
		}
	}
}
