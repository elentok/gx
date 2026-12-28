package scenariogoldens_test

import (
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/gxfixture/catalog"
	"github.com/elentok/gx/testutil/gxfixture/coreseed"
	"github.com/elentok/gx/testutil/gxfixture/epicwaiting"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/testutil/gxfixture/spec/judgeseed"
	"github.com/elentok/gx/testutil/gxfixture/spec/oneoffspage"
	"github.com/elentok/gx/testutil/gxfixture/spec/slicepages"
	"github.com/elentok/gx/testutil/gxfixture/spec/statspage"
)

var update = flag.Bool("update", false, "rewrite the goldens")

const root = "/ROOT"

// fixedNow is the one clock of the test.
var fixedNow = time.Date(2026, 3, 4, 12, 0, 0, 0, time.UTC)

var stampRE = regexp.MustCompile(`\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?Z`)

type named struct {
	name string
	sc   spec.Scenario
	// stampless replaces every RFC 3339 stamp with <TIME>: the scenario reads
	// the clock inside code this test cannot reach (the catalog's project-names).
	stampless bool
}

// scenarios are the existing scenarios whose tickets go through
// servertest.WriteTicketFile, built with fixedNow where they take one.
func scenarios(t *testing.T) []named {
	t.Helper()
	var out []named
	add := func(name string, sc spec.Scenario) { out = append(out, named{name: name, sc: sc}) }
	shaped := func(prefix string, shapes []string, build func(shape string) (spec.Scenario, bool)) {
		for _, shape := range shapes {
			sc, ok := build(shape)
			if !ok {
				t.Fatalf("%s has no shape %q", prefix, shape)
			}
			add(prefix+"-"+shape, sc)
		}
	}
	shaped("one-offs-page", oneoffspage.OneOffsPageShapes, func(s string) (spec.Scenario, bool) { return oneoffspage.OneOffsPageScenario(s, fixedNow) })
	shaped("schedules", spec.SchedulesShapes, func(s string) (spec.Scenario, bool) { return spec.SchedulesScenario(s, fixedNow) })
	shaped("epic-waiting", epicwaiting.Shapes, epicwaiting.Scenario)
	shaped("slice-pages", slicepages.Shapes, slicepages.Scenario)
	add("map-page", spec.MapPageScenario(fixedNow))
	add("stats-page", statspage.Scenario(fixedNow))

	var rows spec.Scenario
	judgeseed.AddProjectRows(&rows, "blog", fixedNow)
	add("project-rows-blog", rows)
	out = append(out, named{name: "project-names", sc: catalog.Scenarios["project-names"], stampless: true})

	for _, name := range catalog.Names() {
		// design-stats stamps its epics from the wall clock at init, out of reach of fixedNow.
		if name == "design-stats" {
			continue
		}
		if strings.HasPrefix(name, "design") || strings.HasPrefix(name, "initiative") ||
			slices.Contains([]string{"grilling-stats", "charting-handoff"}, name) {
			add(name, catalog.Scenarios[name])
		}
	}
	return out
}

// seedMD writes the ticket and epic markdown of sc into a new store with the
// real seeder's entries (no server, no gx binary, so the design step of map
// epics is not set). Run logs, ticket logs and project.json are not written or
// not compared: they carry the wall clock or a random repo path.
func seedMD(t *testing.T, sc spec.Scenario) map[string]string {
	t.Helper()
	store := t.TempDir()
	for _, e := range sc.Epics {
		if err := servertest.WriteEpic(store, e.Project, e.Name); err != nil {
			t.Fatal(err)
		}
		addr := e.Project + ":" + e.Name
		meta, hasMeta := sc.EpicMeta[addr]
		if body, hasBody := sc.EpicBody[addr]; hasMeta || hasBody {
			if err := coreseed.WriteEpicMD(root, filepath.Join(store, e.Project, e.Name, "ticket.md"), meta, body); err != nil {
				t.Fatal(err)
			}
		}
		if err := coreseed.EpicTickets(store, sc, addr, e); err != nil {
			t.Fatal(err)
		}
	}
	if err := coreseed.Archived(store, root, sc.Archived); err != nil {
		t.Fatal(err)
	}
	return readMD(t, store)
}

func readMD(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".md") {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		files[filepath.ToSlash(rel)] = string(data)
		return err
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return files
}

// firstDiff is a short description of where got and want first differ.
func firstDiff(got, want string) string {
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := 0; i < max(len(g), len(w)); i++ {
		var gl, wl string
		if i < len(g) {
			gl = g[i]
		}
		if i < len(w) {
			wl = w[i]
		}
		if gl != wl {
			return "line " + strconv.Itoa(i+1) + "\n- want: " + wl + "\n+ got:  " + gl
		}
	}
	return "no line"
}

func TestScenarioGoldens(t *testing.T) {
	for _, n := range scenarios(t) {
		t.Run(n.name, func(t *testing.T) {
			got := seedMD(t, n.sc)
			if n.stampless {
				for p, c := range got {
					got[p] = stampRE.ReplaceAllString(c, "<TIME>")
				}
			}
			dir := filepath.Join("testdata", n.name)
			if *update {
				if err := os.RemoveAll(dir); err != nil {
					t.Fatal(err)
				}
				for p, c := range got {
					path := filepath.Join(dir, filepath.FromSlash(p))
					if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(path, []byte(c), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				return
			}
			want := readMD(t, dir)
			for p, w := range want {
				g, ok := got[p]
				switch {
				case !ok:
					t.Errorf("%s: in the golden, not written by the scenario", p)
				case g != w:
					t.Errorf("%s differs from its golden at %s", p, firstDiff(g, w))
				}
			}
			for p := range got {
				if _, ok := want[p]; !ok {
					t.Errorf("%s: written by the scenario, no golden", p)
				}
			}
		})
	}
}
