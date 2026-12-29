package mapresolve

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketmove"
)

const mapMD = "---\nkind: map\nstatus: open\n---\n# Map\n\n## Destination\n\nShip it.\n\n" +
	"## Decisions so far\n\n- [Earlier](m/01): kept.\n\n## Not yet specified\n\nNothing.\n"

const label = "p:m/03"

// newMap writes a map epic with an open ticket 04 and a ticket 03 in status,
// and returns the map's ticket.md and ticket 03's path.
func newMap(t *testing.T, kind, status string) (mapPath, path string) {
	t.Helper()
	issues := filepath.Join(t.TempDir(), "m", "issues")
	if err := os.MkdirAll(issues, 0o755); err != nil {
		t.Fatal(err)
	}
	mapPath = filepath.Join(filepath.Dir(issues), "ticket.md")
	write(t, mapPath, strings.Replace(mapMD, "kind: map", "kind: "+kind, 1))
	write(t, filepath.Join(issues, "04-other.md"), "---\nid: \"04\"\nstatus: open\ntype: grilling\n---\n# Other\n")
	path = filepath.Join(issues, "03-pick-a-color.md")
	write(t, path, "---\nid: \"03\"\nstatus: "+status+"\ntype: grilling\n---\n# Pick a color\n\n## Question\n\nWhich?\n")
	return mapPath, path
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func resolve(t *testing.T, path, input string) (Result, error) {
	t.Helper()
	in, err := Parse(input)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return Resolve(Ticket{Path: path, Label: label}, in)
}

const simple = "## Resolution\n\nBlue.\n\n## Decisions\n\n- Blue.\n"

func TestResolve_WritesResolutionDecisionsInOrderAndDone(t *testing.T) {
	t.Parallel()
	mapPath, path := newMap(t, "map", "claimed")
	in, err := Parse("## Resolution\n\nBlue, because the logo is blue.\n\n### Claim list\n\nnone\n\n" +
		"## Decisions\n\n- Blue: matches the logo;\n  no dark variant.\n- Dark mode waits.\n")
	if err != nil {
		t.Fatal(err)
	}
	res, err := Resolve(Ticket{Path: path, Label: label, Totals: &conversations.Totals{TotalTokens: 120, Cost: 0.75}}, in)
	if err != nil {
		t.Fatal(err)
	}
	if res.Lines != 2 || res.Left != 1 || res.MapPath != mapPath {
		t.Errorf("result = %+v, want 2 lines, 1 left, map %s", res, mapPath)
	}

	tk, err := schema.ParseTicket(path)
	if err != nil {
		t.Fatal(err)
	}
	if tk.Status != schema.StatusDone || !tk.Commitless || tk.DoneAt.IsZero() {
		t.Errorf("status = %s, commitless = %v, done_at = %v; want done, true, set", tk.Status, tk.Commitless, tk.DoneAt)
	}
	if tk.TotalTokens == nil || *tk.TotalTokens != 120 || tk.ActualCost != 0.75 {
		t.Errorf("tokens = %v, cost = %v; want 120 and 0.75", tk.TotalTokens, tk.ActualCost)
	}
	body := schema.ParseBody(read(t, path))
	if got := schema.Section(body, "Resolution"); got != "Blue, because the logo is blue.\n\n### Claim list\n\nnone" {
		t.Errorf("Resolution = %q", got)
	}
	want := "## Decisions so far\n\n- [Earlier](m/01): kept.\n\n" +
		"- [Pick a color](p:m/03): Blue: matches the logo; no dark variant.\n\n" +
		"- [Pick a color](p:m/03): Dark mode waits.\n\n## Not yet specified\n"
	if m := read(t, mapPath); !strings.Contains(m, want) {
		t.Errorf("map lacks the appended lines in order:\n%s", m)
	}
}

func TestResolve_LinkedGistKeptAsWritten(t *testing.T) {
	t.Parallel()
	mapPath, path := newMap(t, "map", "claimed")
	if _, err := resolve(t, path, "## Resolution\n\nYes.\n\n## Decisions\n\n- [Short name](m/03): yes.\n"); err != nil {
		t.Fatal(err)
	}
	if m := read(t, mapPath); !strings.Contains(m, "\n- [Short name](m/03): yes.\n") {
		t.Errorf("linked gist rewritten:\n%s", m)
	}
}

func TestParse_BadInputRefused(t *testing.T) {
	t.Parallel()
	cases := map[string]struct{ input, want string }{
		"no resolution":    {"## Decisions\n\n- Blue.\n", "no ## Resolution"},
		"blank resolution": {"## Resolution\n\n \n## Decisions\n\n- Blue.\n", "no ## Resolution"},
		"neither":          {"## Resolution\n\nBlue.\n", "needs ## Decisions"},
		"both":             {simple + "\n## Out of scope\n\n- Later.\n", "both ## Decisions and ## Out of scope"},
		"empty decisions":  {"## Resolution\n\nBlue.\n\n## Decisions\n\n", "## Decisions section is empty"},
		"two out of scope": {"## Resolution\n\nNo.\n\n## Out of scope\n\n- A.\n- B.\n", "has 2 lines"},
		"unknown section":  {"## Resolution\n\nBlue.\n\n## Decision\n\n- Blue.\n", `"Decision"`},
		"text before":      {"Blue.\n\n" + simple, "before its first section"},
		"twice":            {"## Resolution\n\nA.\n\n## Resolution\n\nB.\n\n## Decisions\n\n- B.\n", "twice"},
		"unindented":       {simple + "Stray.\n", `"Stray."`},
		"after blank":      {simple + "\n  Stray.\n", `"Stray."`},
	}
	for name, tc := range cases {
		if _, err := Parse(tc.input); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want it to mention %q", name, err, tc.want)
		}
	}
}

func TestParse_AmendsLineLeftOutOfGists(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"after blank":  simple + "\nAmends: p:m/01\n",
		"under item":   simple + "Amends: none\n",
		"out of scope": "## Resolution\n\nNo.\n\n## Out of scope\n\n- Blue.\n\nAmends: none\n",
	}
	for name, input := range cases {
		in, err := Parse(input)
		if err != nil || len(in.Gists) != 1 || in.Gists[0] != "Blue." {
			t.Errorf("%s: gists = %q, err = %v; want only %q", name, in.Gists, err, "Blue.")
		}
	}
	_, err := Parse("## Resolution\n\nBlue.\n\n## Decisions\n\nAmends: none\n")
	if err == nil || !strings.Contains(err.Error(), "section is empty") {
		t.Errorf("Amends only: err = %v, want the empty-section refusal", err)
	}
}

func TestResolve_RemovesWaitingForThePersonSection(t *testing.T) {
	t.Parallel()
	_, path := newMap(t, "map", "claimed")
	write(t, path, read(t, path)+"\n## Waiting for the Person\n\nRun the probe.\n\n## Comments\n\nKept.\n")
	if _, err := resolve(t, path, simple); err != nil {
		t.Fatal(err)
	}
	body := schema.ParseBody(read(t, path))
	if schema.HasSection(body, "Waiting for the Person") || strings.Contains(body, "Run the probe.") {
		t.Errorf("waiting section is still there:\n%s", body)
	}
	for heading, want := range map[string]string{"Question": "Which?", "Comments": "Kept.", "Resolution": "Blue."} {
		if got := schema.Section(body, heading); got != want {
			t.Errorf("%s = %q, want %q", heading, got, want)
		}
	}
}

func TestParse_FenceKeepsHeadingInResolution(t *testing.T) {
	t.Parallel()
	in, err := Parse("## Resolution\n\nRun:\n\n```\n## not a section\n```\n\n## Decisions\n\n- Blue.\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(in.Resolution, "```\n## not a section\n```") || len(in.Gists) != 1 || in.Section != DecisionsSoFar {
		t.Errorf("parsed = %+v", in)
	}
}

func TestResolve_OpenTicketGetsClaimedAt(t *testing.T) {
	t.Parallel()
	_, path := newMap(t, "map", "open")
	if _, err := resolve(t, path, simple); err != nil {
		t.Fatal(err)
	}
	tk, err := schema.ParseTicket(path)
	if err != nil {
		t.Fatal(err)
	}
	if tk.Status != schema.StatusDone || tk.ClaimedAt.IsZero() || tk.DoneAt.IsZero() {
		t.Errorf("status = %s, claimed_at = %v, done_at = %v; want done with both stamped", tk.Status, tk.ClaimedAt, tk.DoneAt)
	}
}

func TestResolve_RefusalsWriteNothing(t *testing.T) {
	t.Parallel()
	cases := map[string]struct{ kind, status, want string }{
		"draft":     {"map", "draft", "status draft"},
		"not a map": {"loop", "open", "kind: map"},
	}
	for name, tc := range cases {
		mapPath, path := newMap(t, tc.kind, tc.status)
		ticketBefore, mapBefore := read(t, path), read(t, mapPath)
		if _, err := resolve(t, path, simple); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want it to mention %q", name, err, tc.want)
		}
		if read(t, path) != ticketBefore || read(t, mapPath) != mapBefore {
			t.Errorf("%s: a refused resolve changed a file", name)
		}
	}
}

func TestResolve_TwiceRefusedAndMapUnchanged(t *testing.T) {
	t.Parallel()
	mapPath, path := newMap(t, "map", "claimed")
	if _, err := resolve(t, path, simple); err != nil {
		t.Fatal(err)
	}
	ticketBefore, mapBefore := read(t, path), read(t, mapPath)
	_, err := resolve(t, path, simple)
	if err == nil || !strings.Contains(err.Error(), "already done") || !strings.Contains(err.Error(), "Amend") {
		t.Errorf("err = %v, want an already-done refusal naming Amend", err)
	}
	if read(t, path) != ticketBefore || read(t, mapPath) != mapBefore {
		t.Error("the second resolve changed a file")
	}
	if n := strings.Count(mapBefore, "): Blue."); n != 1 {
		t.Errorf("decision appears %d times, want 1", n)
	}
}

func TestResolve_MapWriteFailurePutsTicketBack(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root writes into a read-only dir")
	}
	_, path := newMap(t, "map", "claimed")
	epicDir := filepath.Dir(filepath.Dir(path))
	// Take the epic lock once so its lock file exists, then make the epic dir
	// read-only: the ticket under issues/ still writes, the map does not.
	unlock, err := ticketmove.LockEpic(epicDir)
	if err != nil {
		t.Fatal(err)
	}
	unlock()
	if err := os.Chmod(epicDir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(epicDir, 0o755) })
	before := read(t, path)
	_, err = resolve(t, path, simple)
	if err == nil || !strings.Contains(err.Error(), "put back") {
		t.Fatalf("err = %v, want a map write failure that puts the ticket back", err)
	}
	if read(t, path) != before {
		t.Error("the ticket changed though the resolve failed")
	}
}

const outOfScope = "## Resolution\n\nPast the Destination.\n\n## Out of scope\n\n- forked to design dark-mode\n"

func TestResolve_OutOfScopeAppendsThereAndKeepsDecisions(t *testing.T) {
	t.Parallel()
	mapPath, path := newMap(t, "map", "claimed")
	write(t, mapPath, mapMD+"\n## Out of scope\n\n- Old thing: later.\n\n## Forked out\n\n- dark mode\n")
	res, err := resolve(t, path, outOfScope)
	if err != nil {
		t.Fatal(err)
	}
	if res.Section != OutOfScope || res.Lines != 1 {
		t.Errorf("result = %+v, want 1 line to Out of scope", res)
	}
	m := read(t, mapPath)
	if !strings.Contains(m, "## Out of scope\n\n- Old thing: later.\n\n- [Pick a color](p:m/03): forked to design dark-mode\n\n## Forked out\n") {
		t.Errorf("Out of scope lacks the line:\n%s", m)
	}
	if got := schema.Section(schema.ParseBody(m), DecisionsSoFar); got != "- [Earlier](m/01): kept." {
		t.Errorf("Decisions so far changed: %q", got)
	}
	if tk, err := schema.ParseTicket(path); err != nil || tk.Status != schema.StatusDone || !tk.Commitless {
		t.Errorf("ticket = %+v (err %v), want done and commitless", tk, err)
	}
}

func TestResolve_OutOfScopeCreatesSectionInItsPlace(t *testing.T) {
	t.Parallel()
	cases := map[string]struct{ tail, want string }{
		"after Not yet specified": {"\n## Review findings\n\nnone\n",
			"## Not yet specified\n\nNothing.\n\n## Out of scope\n\n- [Pick a color](p:m/03): forked to design dark-mode\n\n## Review findings\n"},
		"at the end": {"", "## Not yet specified\n\nNothing.\n\n## Out of scope\n\n- [Pick a color](p:m/03): forked to design dark-mode\n"},
	}
	for name, tc := range cases {
		mapPath, path := newMap(t, "map", "claimed")
		write(t, mapPath, mapMD+tc.tail)
		if _, err := resolve(t, path, outOfScope); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if m := read(t, mapPath); !strings.Contains(m, tc.want) || strings.Count(m, "## Out of scope") != 1 {
			t.Errorf("%s: Out of scope not where it belongs:\n%s", name, m)
		}
	}
}

func TestResolve_OutOfScopeGoesBeforeForkedOutWithoutNotYetSpecified(t *testing.T) {
	t.Parallel()
	mapPath, path := newMap(t, "map", "claimed")
	noNYS := strings.Replace(mapMD, "\n## Not yet specified\n\nNothing.\n", "", 1)
	write(t, mapPath, noNYS+"\n## Forked out\n\n- dark mode\n")
	if _, err := resolve(t, path, outOfScope); err != nil {
		t.Fatal(err)
	}
	want := "- [Earlier](m/01): kept.\n\n## Out of scope\n\n- [Pick a color](p:m/03): forked to design dark-mode\n\n## Forked out\n\n- dark mode\n"
	if m := read(t, mapPath); !strings.HasSuffix(m, want) {
		t.Errorf("Out of scope not before Forked out:\n%s", m)
	}
}
