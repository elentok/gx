package mockresults

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/testutil"
)

func TestAdd_PassWritesTreeIDAndMockHash(t *testing.T) {
	f := newFixture(t, perStateCheck)
	if err := Add(f.options("pass", writeTestPNG(t, 32), writeTestPNG(t, 32))); err != nil {
		t.Fatal(err)
	}
	ids, err := CurrentIDs(f.repo)
	if err != nil {
		t.Fatal(err)
	}
	want := "- " + f.mock + " | down | 390 | pill | pass | web:" + ids.Web + " | " + MockHash(f.mock) + " | "
	body := f.body(t)
	if !strings.Contains(body, want) {
		t.Fatalf("result line missing\nwant %q\nin:\n%s", want, body)
	}
	if !strings.Contains(body, "## Other\n\nkeep") {
		t.Fatalf("other section lost:\n%s", body)
	}
}

func TestAdd_SecondCallReplacesOnlyItsUnit(t *testing.T) {
	f := newFixture(t, perStateCheck)
	pngs := []string{writeTestPNG(t, 32), writeTestPNG(t, 32)}
	other := f.options("unchecked")
	other.Part, other.Note = "strip", "no browser"
	for _, o := range []AddOptions{f.options("pass", pngs...), other} {
		if err := Add(o); err != nil {
			t.Fatal(err)
		}
	}
	again := f.options("fail")
	again.Note = "pill height"
	if err := Add(again); err != nil {
		t.Fatal(err)
	}
	body := f.body(t)
	if n := strings.Count(body, "| down | 390 | pill |"); n != 1 || !strings.Contains(body, "| fail |") || strings.Contains(body, "| pass |") {
		t.Fatalf("pill line was not replaced:\n%s", body)
	}
	if !strings.Contains(body, "| down | 390 | strip | unchecked |") {
		t.Fatalf("other unit's line lost:\n%s", body)
	}
}

func TestAdd_Refusals(t *testing.T) {
	good := func(t *testing.T) []string { return []string{writeTestPNG(t, 32), writeTestPNG(t, 32)} }
	cases := []struct {
		name  string
		check string
		edit  func(t *testing.T, f fixture, o *AddOptions)
		want  string
	}{
		{"unlisted mock", perStateCheck, func(_ *testing.T, f fixture, o *AddOptions) { o.Mock = f.project + "/other.html" }, "does not list mock"},
		{"unlisted state", perStateCheck, func(_ *testing.T, _ fixture, o *AddOptions) { o.State = "sideways" }, `does not list state "sideways"`},
		{"unlisted width", perStateCheck, func(_ *testing.T, _ fixture, o *AddOptions) { o.Width = "1280" }, "does not list width 1280"},
		{"unlisted part", perStateCheck, func(_ *testing.T, _ fixture, o *AddOptions) { o.State, o.Part = "up", "strip" }, `does not list part "strip"`},
		{"part the mock state lacks", "- {mock}, up, 390px, parts: pill, strip", func(_ *testing.T, _ fixture, o *AddOptions) { o.State, o.Part = "up", "strip" }, "parts it holds: pill"},
		{"one png", perStateCheck, func(t *testing.T, _ fixture, o *AddOptions) { o.PNGs = good(t)[:1] }, "--png twice"},
		{"three pngs", perStateCheck, func(t *testing.T, _ fixture, o *AddOptions) { o.PNGs = append(good(t), good(t)[0]) }, "--png twice"},
		{"tiny png", perStateCheck, func(t *testing.T, _ fixture, o *AddOptions) { o.PNGs[1] = writeTestPNG(t, 1) }, "blank"},
		{"stale build", perStateCheck, func(t *testing.T, f fixture, _ *AddOptions) {
			past := time.Now().Add(-time.Hour)
			if err := os.Chtimes(filepath.Join(f.repo, "webui/dist/index.html"), past, past); err != nil {
				t.Fatal(err)
			}
		}, "web build is older"},
		{"fail without a note", perStateCheck, func(_ *testing.T, _ fixture, o *AddOptions) { o.Verdict = "fail" }, "one `<part> <property>`"},
		{"fail with a one-word line", perStateCheck, func(_ *testing.T, _ fixture, o *AddOptions) { o.Verdict, o.Note = "fail", "pill height\nwidth" }, "is one word"},
		{"unchecked without a reason", perStateCheck, func(_ *testing.T, _ fixture, o *AddOptions) { o.Verdict, o.Note = "unchecked", "  " }, "needs --note"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, tc.check)
			o := f.options("pass", good(t)...)
			tc.edit(t, f, &o)
			err := Add(o)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tc.want)
			}
			if strings.Contains(f.body(t), "## Mock results") {
				t.Fatal("a refused call wrote a result")
			}
		})
	}
}

func TestAdd_NoFixtureProjectIsRefused(t *testing.T) {
	f := newFixture(t, perStateCheck)
	testutil.GitOutput(t, f.repo, "rm", "-r", "-q", "testutil/gxfixture")
	testutil.GitOutput(t, f.repo, "commit", "-m", "drop fixture")
	err := Add(f.options("pass", writeTestPNG(t, 32), writeTestPNG(t, 32)))
	if err == nil || !strings.Contains(err.Error(), "no gx fixture") {
		t.Fatalf("err = %v, want no gx fixture", err)
	}
}

func TestAdd_TerminalSkipsBuildCheckAndBindsToWholeTree(t *testing.T) {
	f := newFixture(t, perStateCheck)
	testutil.WriteFile(t, f.repo, "webui/src/b.ts", "newer than the build")
	o := f.options("pass", writeTestPNG(t, 32), writeTestPNG(t, 32))
	o.Terminal = true
	if err := Add(o); err != nil {
		t.Fatal(err)
	}
	ids, _ := CurrentIDs(f.repo)
	if !strings.Contains(f.body(t), "| tree:"+ids.Whole+" |") {
		t.Fatalf("not bound to the whole tree:\n%s", f.body(t))
	}
}

func TestAdd_OldTwoLineForm(t *testing.T) {
	f := newFixture(t, "- Mock file: `{mock}`\n- States: `down` at `390px`\n- Parts this ticket builds: pill")
	if err := Add(f.options("unchecked")); err == nil {
		t.Fatal("unchecked without a note was accepted")
	}
	o := f.options("unchecked")
	o.Note = "no browser"
	if err := Add(o); err != nil {
		t.Fatal(err)
	}
	o.Part = "strip"
	if err := Add(o); err == nil || !strings.Contains(err.Error(), `does not list part "strip"`) {
		t.Fatalf("err = %v", err)
	}
}
