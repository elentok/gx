package ticketsflow

import (
	"fmt"
	"strings"
	"testing"

	"github.com/elentok/gx/tickets/mockresults"
)

// newClicksFixture is a ticket that lists the states down and open of a stored
// mock, each with a fresh result, and hand, which stores no state list.
func newClicksFixture(t *testing.T) (handOverFixture, string) {
	t.Helper()
	f := newHandOverFixture(t)
	section := func(name string) string {
		return fmt.Sprintf(`<section data-mock-state="%s" data-mock-width="390" data-mock-scenario="s" data-mock-build-clicks="[&#34;#old&#34;]">`+
			`<b data-mock-part="pill"></b></section>`+"\n", name)
	}
	mock := section("down") + section("open") + section("extra") + `<div data-mock-state="hand" data-mock-width="390"><b data-mock-part="pill"></b></div>` + "\n"
	writeTicketFile(t, f.mock, mock)

	body := "---\nid: \"02\"\nstatus: claimed\ntype: implement\n---\n# T\n\n## Mock check\n\n"
	for _, state := range []string{"down", "open", "hand"} {
		body += "- `" + f.mock + "`, " + state + ", 390px, parts: pill\n"
	}
	body += "\n## Mock results\n\n"
	for _, state := range []string{"down", "open"} {
		body += mockresults.Result{File: f.mock, State: state, Width: "390", Part: "pill", Verdict: "pass",
			Binding: "web:", MockHash: mockresults.Hashes{}.Of(f.mock, state, false, nil)}.Line() + "\n"
	}
	writeTicketFile(t, f.orig, body)
	return f, mock
}

func clicks(t *testing.T, f handOverFixture, mock, state, list string) error {
	t.Helper()
	_, err := runIn(t, f.cwd, "tickets", "mock", "clicks", "mine:epic/02", "--mock", mock, "--state", state, "--clicks", list)
	return err
}

func TestMockClicks_ChangesOneStateAndMakesOnlyItsResultStale(t *testing.T) {
	f, mock := newClicksFixture(t)

	if err := clicks(t, f, f.mock, "down", `["#new"]`); err != nil {
		t.Fatal(err)
	}

	fresh := map[string]bool{}
	for line := range strings.Lines(readFile(t, f.orig)) {
		if r, ok := mockresults.ParseLine(strings.TrimSpace(line)); ok {
			fresh[r.State] = r.Fresh(mockresults.IDs{}, mockresults.Hashes{}, nil)
		}
	}
	if len(fresh) != 2 || fresh["down"] || !fresh["open"] {
		t.Errorf("fresh results = %v, want only open", fresh)
	}
	got := readFile(t, f.mock)
	start := strings.Index(got, ` data-mock-build-clicks-time="`)
	if start < 0 {
		t.Fatalf("no time record:\n%s", got)
	}
	end := start + strings.Index(got[start:], ">")
	want := strings.Replace(mock, `"[&#34;#old&#34;]"`,
		`"[&#34;#new&#34;]" data-mock-build-clicks-by="mine:epic/02"`+got[start:end], 1)
	if got != want {
		t.Errorf("mock =\n%s\nwant\n%s", got, want)
	}
}

func TestMockClicks_RefusalsLeaveTheMockUnchanged(t *testing.T) {
	for name, tc := range map[string]struct {
		mock, state, list, want string
	}{
		"unlisted mock":  {mock: "/tmp/none.html", state: "down", list: `[]`, want: "does not list mock /tmp/none.html"},
		"unlisted state": {state: "extra", list: `[]`, want: `does not list state "extra"`},
		"no state list":  {state: "hand", list: `[]`, want: `stores no state list for state "hand"`},
		"not a list":     {state: "down", list: `"#a"`, want: "--clicks"},
		"not selectors":  {state: "down", list: `[1]`, want: "--clicks"},
		"null":           {state: "down", list: `null`, want: "--clicks"},
		"trailing text":  {state: "down", list: `[] x`, want: "--clicks"},
	} {
		t.Run(name, func(t *testing.T) {
			f, mock := newClicksFixture(t)
			path := tc.mock
			if path == "" {
				path = f.mock
			}

			err := clicks(t, f, path, tc.state, tc.list)

			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("clicks = %v, want an error with %q", err, tc.want)
			}
			if got := readFile(t, f.mock); got != mock {
				t.Errorf("mock changed:\n%s", got)
			}
		})
	}
}
