package mockcapture

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil"
)

// A save and a repair hand the capture the parts of the state that they replace.
func TestCapture_WaitsForTheStoredParts(t *testing.T) {
	dir := testutil.TempRepo(t)
	write := func(name, content string) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	mock := write("mock.html", `<section data-mock-state="list" data-mock-width="390" data-mock-scenario="ready">
<p data-mock-part="kept">a</p><p data-mock-part="gone">b</p></section>`)
	list := write("states.json", `[{"name":"list","width":390,"height":844,"scenario":"ready"}]`)
	start := func(context.Context, string, []string, string) (Fixture, error) {
		return Fixture{WebURL: "http://app.invalid/", Stop: func() error { return nil }}, nil
	}
	// The capture fails, after its script was recorded.
	browser := func() (Browser, *fakeCLI) {
		f := newFakeCLI()
		f.reply = `{"failure":{"kind":"open","message":"stop here"}}`
		return Browser{Run: f.run, Dir: dir}, f
	}
	for _, c := range []struct {
		name string
		run  func(Browser) error
		want string
	}{
		{"repair", func(b Browser) error {
			return Repair(context.Background(), b, RepairRequest{Mock: mock, State: "list", StartFixture: start,
				MayDrop: func(part string) bool { return part == "gone" }}, io.Discard)
		}, `"parts":["kept"]`},
		{"save", func(b Browser) error {
			return saveFromFixture(b, SaveRequest{List: list, Out: mock, StartFixture: start}, io.Discard)
		}, `"parts":["kept","gone"]`},
		{"save without a part", func(b Browser) error {
			return saveFromFixture(b, SaveRequest{List: list, Out: mock, StartFixture: start, LeaveOut: []string{"gone"}}, io.Discard)
		}, `"parts":["kept"]`},
		{"save of a new mock", func(b Browser) error {
			return saveFromFixture(b, SaveRequest{List: list, Out: mock + ".new", StartFixture: start}, io.Discard)
		}, `"parts":[]`},
	} {
		t.Run(c.name, func(t *testing.T) {
			b, f := browser()
			if err := c.run(b); err == nil || !strings.Contains(err.Error(), "stop here") {
				t.Fatalf("err = %v, want the capture's failure", err)
			}
			if !strings.Contains(f.script, c.want) {
				t.Errorf("script does not hold %s", c.want)
			}
		})
	}
}
