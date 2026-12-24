package mockcapture

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil/mockcheck"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

const shipGateDir = "testdata/shipgate"

const touchRulesPage = `<!doctype html><head><style>
button { opacity: 0 }
@media (hover: none) { #plain { opacity: .5 } }
.card { @media (any-hover: none) { #nested { opacity: .5 } } }
@media (hover: none) and (max-width: 500px) { #combined { opacity: .5 } }
@media not (hover: hover) { #negated { opacity: .5 } }
@media (any-pointer: fine), (pointer: coarse) { #list { opacity: .5 } }
</style>
<style media="(pointer: coarse)">#sheet { opacity: .5 }</style>
<link rel="stylesheet" href="/linked.css" media="(hover: none)">
<style>@import url("/imported.css") (pointer: coarse);</style></head><body>
<button id="plain"></button><div class="card"><button id="nested"></button></div>
<button id="combined"></button><button id="negated"></button><button id="list"></button>
<button id="sheet"></button><button id="linked"></button><button id="imported"></button>`

// TestShipGate_TouchRules is the capture side of the hover-rule defect pair.
func TestShipGate_TouchRules(t *testing.T) {
	b := openShipGateBrowser(t)
	mux := http.NewServeMux()
	for path, file := range map[string][2]string{
		"/":             {"text/html", touchRulesPage},
		"/linked.css":   {"text/css", "#linked { opacity: .5 }"},
		"/imported.css": {"text/css", "#imported { opacity: .5 }"},
	} {
		mux.HandleFunc(path, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", file[0])
			_, _ = io.WriteString(w, file[1])
		})
	}
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	step, err := captureStep(true)
	if err != nil {
		t.Fatal(err)
	}
	var got capturedState
	if err := OpenState(context.Background(), b, StateOpen{URL: server.URL, Width: 390, Height: 844, Step: step}, &got); err != nil {
		t.Fatal(err)
	}
	if found := regexp.MustCompile(`\((any-)?(hover|pointer)\s*[:)]`).FindAllString(got.Doc, -1); found != nil {
		t.Errorf("saved document holds media features %q", found)
	}

	doc, err := json.Marshal(got.Doc)
	if err != nil {
		t.Fatal(err)
	}
	// The session's own page is a mouse browser.
	for width, combined := range map[int]string{390: "0.5", 1280: "0"} {
		var opacity map[string]string
		code := fmt.Sprintf(`async page => {
			await page.setViewportSize({ width: %d, height: 800 });
			await page.setContent(%s);
			return page.evaluate(() => Object.fromEntries(
				[...document.querySelectorAll('button')].map(el => [el.id, getComputedStyle(el).opacity])));
		}`, width, doc)
		if err := b.RunCode(code, &opacity); err != nil {
			t.Fatal(err)
		}
		want := map[string]string{"plain": "0.5", "nested": "0.5", "combined": combined, "negated": "0.5",
			"list": "0.5", "sheet": "0.5", "linked": "0.5", "imported": "0.5"}
		if !maps.Equal(opacity, want) {
			t.Errorf("width %d: opacity = %v, want %v", width, opacity, want)
		}
	}
}

type shipGateFinding struct {
	Part, Property, Verdict string
	Expected, Actual        string
}

type shipGateHook struct {
	Part, Selector string
}

type shipGateGap struct {
	Part, Property, Reason string
	Required               bool
}

type shipGateCase struct {
	ID, Mock, State, Snapshot, Commit, Flow string
	Ticket, Shape                           string
	Width, Height                           int
	HookInjected                            *shipGateHook  `json:"hook_injected"`
	AdditionalHooks                         []shipGateHook `json:"additional_hooks"`
	Parts                                   []string
	Expect                                  []shipGateFinding
	NotCaught                               string        `json:"not_caught"`
	KnownGap                                []shipGateGap `json:"known_gap"`
}

func readShipGateCases(t *testing.T) []shipGateCase {
	t.Helper()
	cases := slices.DeleteFunc(readShipGateManifest(t), func(c shipGateCase) bool { return c.Ticket != "" })
	if len(cases) != 11 {
		t.Fatalf("got %d cases, want 11", len(cases))
	}
	return cases
}

func readShipGateManifest(t *testing.T) []shipGateCase {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(shipGateDir, "cases.json"))
	if err != nil {
		t.Fatalf("read case manifest: %v", err)
	}
	var cases []shipGateCase
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatalf("decode case manifest: %v", err)
	}
	return cases
}

func TestCaseFiles(t *testing.T) {
	cases := readShipGateCases(t)

	mocks := make(map[string][]State)
	seen := make(map[string]bool)
	for _, c := range cases {
		t.Run(c.ID, func(t *testing.T) {
			if c.ID == "" || seen[c.ID] || c.Flow == "" || c.Commit == "" || c.Width <= 0 || c.Height <= 0 {
				t.Fatalf("invalid case metadata: %+v", c)
			}
			seen[c.ID] = true
			states, ok := mocks[c.Mock]
			if !ok {
				data, err := os.ReadFile(filepath.Join(shipGateDir, "mocks", c.Mock))
				if err != nil {
					t.Fatal(err)
				}
				states, err = Parse(data)
				if err != nil {
					t.Fatalf("parse %s: %v", c.Mock, err)
				}
				mocks[c.Mock] = states
			}
			i := slices.IndexFunc(states, func(s State) bool { return s.Name == c.State })
			if i < 0 {
				t.Fatalf("state %q is missing from %s", c.State, c.Mock)
			}
			if len(c.Expect) == 0 && c.NotCaught == "" {
				t.Error("case has neither an expected finding nor a reason it was missed")
			}
			for _, want := range c.Expect {
				if !slices.Contains(states[i].Parts, want.Part) || want.Property == "" ||
					(want.Verdict != "diff" && want.Verdict != "missing") {
					t.Errorf("invalid expected finding: %+v", want)
				}
			}
			if c.HookInjected != nil {
				if c.ID == "d2" {
					t.Error("d2 must preserve the original missing hook")
				}
				if c.HookInjected.Selector == "" || !slices.Contains(states[i].Parts, c.HookInjected.Part) {
					t.Errorf("invalid hook for %s: %+v", c.State, c.HookInjected)
				}
			}
			checkCaseSnapshot(t, filepath.Join(shipGateDir, "snapshots", c.Snapshot))
		})
	}
}

func TestShipGate_ElevenCases(t *testing.T) {
	b := openShipGateBrowser(t)
	for _, c := range readShipGateCases(t) {
		t.Run(c.ID, func(t *testing.T) {
			rows, _ := shipGateLook(t, b, c.State, filepath.Join(shipGateDir, "mocks", c.Mock),
				filepath.Join(shipGateDir, "snapshots", c.Snapshot), c.Width, c.Height)
			assertShipGateFindings(t, rows, c.Expect)
			if c.NotCaught != "" {
				t.Errorf("helper missed %s: %s", c.ID, c.NotCaught)
			}
		})
	}
}

func TestShipGate_ClassPairs(t *testing.T) {
	b := openShipGateBrowser(t)
	cases := readShipGateClassCases(t)
	if len(cases) != 6 {
		t.Fatalf("got %d class pairs, want 6", len(cases))
	}
	for _, c := range cases {
		t.Run(c.ID, func(t *testing.T) {
			mock := filepath.Join(shipGateDir, "mocks", c.Mock)
			if c.ID == "35f4" {
				mock = shipGatePopoverMock(t, mock)
			}
			rows, path := shipGateLook(t, b, c.State, mock,
				filepath.Join(shipGateDir, "snapshots", c.Snapshot), c.Width, c.Height)
			if c.ID == "94a3" {
				assertShipGateMissingHooks(t, c, rows, path)
				return
			}
			if len(c.Expect) == 0 && len(c.KnownGap) == 0 {
				t.Fatal("class pair has neither expected findings nor a known gap")
			}
			assertShipGateFindings(t, rows, c.Expect)
			for _, gap := range c.KnownGap {
				t.Logf("known gap for %s/%s: %s", gap.Part, gap.Property, gap.Reason)
				if gap.Required {
					t.Errorf("required finding %s/%s is uncovered", gap.Part, gap.Property)
				}
			}
		})
	}
}

func shipGatePopoverMock(t *testing.T, mock string) string {
	t.Helper()
	data, err := os.ReadFile(mock)
	if err != nil {
		t.Fatal(err)
	}
	// Select the archived Popover tab before Look opens the mock as a static page.
	const picker = `<div id="t-a">`
	const hiddenPopover = `<div id="t-p" hidden>`
	if bytes.Count(data, []byte(picker)) != 1 || bytes.Count(data, []byte(hiddenPopover)) != 1 {
		t.Fatalf("%s no longer opens with the Picker tab selected", mock)
	}
	copyPath := filepath.Join(t.TempDir(), filepath.Base(mock))
	visible := strings.NewReplacer(picker, `<div id="t-a" hidden>`, hiddenPopover, `<div id="t-p">`).Replace(string(data))
	if err := os.WriteFile(copyPath, []byte(visible), 0o600); err != nil {
		t.Fatal(err)
	}
	return copyPath
}

func assertShipGateFindings(t *testing.T, rows []shipGateRow, findings []shipGateFinding) {
	t.Helper()
	for _, want := range findings {
		i := slices.IndexFunc(rows, func(row shipGateRow) bool {
			return row.finding.Part == want.Part && row.finding.Property == want.Property
		})
		if i < 0 {
			var near []string
			for _, row := range rows {
				if row.finding.Verdict != "ok" {
					near = append(near, row.finding.Part+"/"+row.finding.Property)
				}
			}
			t.Errorf("look.tsv has no row for %s/%s, want %s; rows outside tolerance: %q",
				want.Part, want.Property, want.Verdict, near)
			continue
		}
		row := rows[i]
		if row.finding.Verdict != want.Verdict ||
			(want.Expected != "" && row.expected != want.Expected) ||
			(want.Actual != "" && row.actual != want.Actual) {
			t.Errorf("look.tsv %s/%s = %s (mock %q, built %q), want %s (mock %q, built %q)",
				want.Part, want.Property, row.finding.Verdict, row.expected, row.actual, want.Verdict, want.Expected, want.Actual)
		}
	}
}

func assertShipGateMissingHooks(t *testing.T, c shipGateCase, rows []shipGateRow, path string) {
	t.Helper()
	if len(c.Parts) != 8 {
		t.Fatalf("got %d historically missing parts, want 8", len(c.Parts))
	}
	for _, part := range c.Parts {
		assertShipGateFindings(t, rows, []shipGateFinding{{Part: part, Property: "part", Verdict: "missing"}})
		if slices.ContainsFunc(rows, func(row shipGateRow) bool {
			return row.finding.Part == part && row.finding.Verdict == "ok"
		}) {
			t.Errorf("look.tsv has an ok row for missing part %s", part)
		}
	}
	result := fmt.Sprintf("%s: pass helper %s | [data-mock-state=%s] | main", c.State, path, c.State)
	resultsPath := filepath.Join(filepath.Dir(path), "results.txt")
	if err := os.WriteFile(resultsPath, []byte(result+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	results, err := os.ReadFile(resultsPath)
	if err != nil {
		t.Fatal(err)
	}
	problems, viewed := mockcheck.Validate(string(results))
	if len(viewed) != 0 || !slices.ContainsFunc(problems, func(problem string) bool {
		return strings.Contains(problem, c.State) && strings.Contains(problem, `"part" missing`)
	}) {
		t.Errorf("want helper pass refused for missing hooks in %s, got problems %q and viewed %q", c.State, problems, viewed)
	}
}

func TestShipGate_CleanPairs(t *testing.T) {
	b := openShipGateBrowser(t)
	clean := filepath.Join(shipGateDir, "clean")
	for _, state := range []string{"same-markup", "different-wrapper", "within-tolerance", "nested"} {
		t.Run(state, func(t *testing.T) {
			rows, _ := shipGateLook(t, b, state, filepath.Join(clean, "mock.html"),
				filepath.Join(clean, state+".html"), 320, 200)
			parts := make(map[string]bool)
			for _, row := range rows {
				if row.finding.Verdict != "ok" {
					t.Errorf("%s/%s = %s, want ok (mock %q, built %q)", row.finding.Part,
						row.finding.Property, row.finding.Verdict, row.expected, row.actual)
				}
				parts[row.finding.Part] = true
			}
			if !parts["card"] || (state == "nested" && !parts["label"]) {
				t.Errorf("look.tsv did not compare all clean parts: %v", parts)
			}
		})
	}
}

func openShipGateBrowser(t *testing.T) Browser {
	t.Helper()
	run := flag.Lookup("test.run")
	if run == nil || !strings.Contains(run.Value.String(), "ShipGate") {
		t.Skip("select with -run ShipGate to run the browser ship gate")
	}
	dir := t.TempDir()
	b := Browser{Dir: dir, Session: fmt.Sprintf("gx-shipgate-%d", os.Getpid())}
	session := "-s=" + b.Session
	t.Cleanup(func() {
		out, stderr, err := playwrightCLI(b.Env, b.Dir, session, "close")
		if err != nil {
			t.Errorf("close ship-gate browser: %v\n%s%s", err, out, stderr)
		}
	})
	out, stderr, err := playwrightCLI(b.Env, b.Dir, session, "open", "about:blank")
	if err != nil || !bytes.Contains(out, []byte("### Browser ")) {
		t.Fatalf("open ship-gate browser (requires playwright-cli and Chromium): %v\n%s%s", err, out, stderr)
	}
	return b
}

type shipGateRow struct {
	finding          shipGateFinding
	expected, actual string
}

func shipGateLook(t *testing.T, b Browser, state, mock, snapshot string, width, height int) ([]shipGateRow, string) {
	t.Helper()
	data, err := os.ReadFile(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	loadShipGatePage(t, b, string(data), width, height, "")
	mock, err = filepath.Abs(mock)
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if err := Look(b, LookRequest{ShootRequest: ShootRequest{File: mock, Out: out, States: []string{state}}, allowTouch: true}, io.Discard); err != nil {
		t.Fatalf("look at %s: %v", mock, err)
	}
	path := filepath.Join(out, "look.tsv")
	return readShipGateRows(t, path, state), path
}

// loadShipGatePage sets the built page. then is JavaScript run on it afterwards.
func loadShipGatePage(t *testing.T, b Browser, document string, width, height int, then string) {
	t.Helper()
	content, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	code := fmt.Sprintf(`async page => {
		await page.setViewportSize({width: %d, height: %d});
		await page.mouse.move(-1, -1);
		await page.setContent(%s);
		await page.evaluate(async () => { await document.fonts.ready; });
		%s
		return true;
	}`, width, height, content, then)
	var loaded bool
	if err := b.RunCodeFile(code, &loaded); err != nil {
		t.Fatalf("load page: %v", err)
	}
	if !loaded {
		t.Fatal("browser did not confirm loading the page")
	}
}

func readShipGateRows(t *testing.T, path, state string) []shipGateRow {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	header, body, _ := strings.Cut(string(data), "\n")
	if header != "# gx-mock-look 2" || body == "" {
		t.Fatalf("look.tsv has header %q and %d bytes of rows", header, len(body))
	}
	coverage, body, _ := strings.Cut(body, "\n")
	if want := "\tstate\t" + state + "\tcomplete"; coverage != want {
		t.Fatalf("look.tsv state coverage = %q, want %q", coverage, want)
	}
	var rows []shipGateRow
	for line := range strings.SplitSeq(strings.TrimSuffix(body, "\n"), "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) != 6 || fields[0] != state {
			t.Fatalf("invalid look.tsv row for %s: %q", state, line)
		}
		rows = append(rows, shipGateRow{
			finding:  shipGateFinding{Part: fields[1], Property: fields[2], Verdict: fields[5]},
			expected: fields[3],
			actual:   fields[4],
		})
	}
	return rows
}

func checkCaseSnapshot(t *testing.T, path string) *html.Node {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	remoteCSS := regexp.MustCompile(`(?i)url\(\s*['"]?(https?:)?//`)
	for n := range doc.Descendants() {
		switch n.DataAtom {
		case atom.Script:
			t.Error("snapshot contains a script")
		case atom.Link:
			rel, _ := attr(n, "rel")
			if slices.Contains(strings.Fields(strings.ToLower(rel)), "stylesheet") {
				t.Error("snapshot links to a stylesheet")
			}
		case atom.Style:
			for child := range n.ChildNodes() {
				if remoteCSS.MatchString(child.Data) {
					t.Error("stylesheet contains a remote URL")
				}
			}
		}
		for _, a := range n.Attr {
			value := strings.ToLower(strings.TrimSpace(a.Val))
			switch a.Key {
			case "src":
				if strings.HasPrefix(value, "http:") || strings.HasPrefix(value, "https:") || strings.HasPrefix(value, "//") {
					t.Errorf("%s links to a remote src", n.Data)
				}
			case "style":
				if remoteCSS.MatchString(value) {
					t.Errorf("%s has a remote URL in its style", n.Data)
				}
			}
		}
	}
	return doc
}
