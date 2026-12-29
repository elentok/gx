package mockcheck

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCheckPNG(t *testing.T) {
	if size, err := CheckPNG(writePNG(t, "ok.png")); err != nil || size < minPNGBytes {
		t.Fatalf("valid png: size %d, err %v", size, err)
	}
	if _, err := CheckPNG(writePNGSize(t, "tiny.png", 1)); err == nil || !strings.Contains(err.Error(), "blank") {
		t.Fatalf("tiny png: err = %v, want a blank-capture refusal", err)
	}
	bad := filepath.Join(t.TempDir(), "bad.png")
	if err := os.WriteFile(bad, []byte(strings.Repeat("x", 300)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := CheckPNG(bad); err == nil {
		t.Fatal("undecodable png was accepted")
	}
}

func TestStaleBuild(t *testing.T) {
	now := time.Now()
	setup := func(t *testing.T, srcAge time.Duration, withDist bool) string {
		dir := t.TempDir()
		put := func(rel string, at time.Time) {
			p := filepath.Join(dir, rel)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, nil, 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Chtimes(p, at, at); err != nil {
				t.Fatal(err)
			}
		}
		put("src/components/SliceList.tsx", now.Add(srcAge))
		if withDist {
			put("dist/index.html", now)
		}
		return dir
	}
	newerFile := func(t *testing.T, rel string) string {
		dir := setup(t, -time.Hour, true)
		p := filepath.Join(dir, "src", rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		later := now.Add(time.Hour)
		if err := os.Chtimes(p, later, later); err != nil {
			t.Fatal(err)
		}
		return StaleBuildReason(dir)
	}
	for _, rel := range []string{"a.test.tsx", "deep/b.testutil.ts", "cTestKit.tsx", "test-setup.ts"} {
		if got := newerFile(t, rel); got != "" {
			t.Errorf("newer test file %s: got %q, want empty", rel, got)
		}
	}
	if got := newerFile(t, "testutil.ts"); !strings.Contains(got, "testutil.ts") {
		t.Errorf("newer testutil.ts: got %q, want a stale build", got)
	}
	if got := StaleBuild(setup(t, -time.Hour, true)); got != "" {
		t.Errorf("fresh build: got %q, want empty", got)
	}
	if got := StaleBuild(setup(t, 0, true)); got != "" {
		t.Errorf("equal mtimes: got %q, want empty", got)
	}
	got := StaleBuild(setup(t, time.Hour, true))
	if !strings.Contains(got, "SliceList.tsx") || !strings.Contains(got, "gx brief web-build") {
		t.Errorf("newer source: got %q, want the file name and gx brief web-build", got)
	}
	got = StaleBuild(setup(t, -time.Hour, false))
	if !strings.Contains(got, "index.html") || !strings.Contains(got, "gx brief web-build") {
		t.Errorf("missing build: got %q, want index.html and gx brief web-build", got)
	}
}

func writePNGSize(t *testing.T, name string, side int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img := image.NewRGBA(image.Rect(0, 0, side, side))
	for i := range img.Pix {
		img.Pix[i] = byte(i * 7 % 251)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	return path
}

func writePNG(t *testing.T, name string) string { return writePNGSize(t, name, 32) }

func writeLook(t *testing.T, lines ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "look.tsv")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

const partSel = "[data-mock-part=p]"

func TestValidateReportsEachImage(t *testing.T) {
	a, b := writePNG(t, "a.png"), writePNG(t, "b.png")
	problems, viewed := Validate("down: pass " + a + " " + b + " | " + partSel + " | " + partSel)
	if len(problems) != 0 {
		t.Fatalf("problems: %v", problems)
	}
	if len(viewed) != 2 || !strings.Contains(viewed[0], a) || !strings.Contains(viewed[1], b) {
		t.Fatalf("want one line per image, got %v", viewed)
	}
}

func TestSummary(t *testing.T) {
	cases := []struct {
		name                  string
		text                  string
		pass, fail, unchecked int
	}{
		{"all fail", "a: fail gap\nb: fail colour\nc: fail size\n", 0, 3, 0},
		{"mix", "a: pass x.png y.png\nb: fail gap\nc: unchecked empty read\nd: pass helper look.tsv\n", 2, 1, 1},
		{"blank and malformed lines", "\n  \nno colon here\na: matches\nb: fail gap\n", 0, 1, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pass, fail, unchecked := Summary(tc.text)
			if pass != tc.pass || fail != tc.fail || unchecked != tc.unchecked {
				t.Errorf("Summary = %d/%d/%d, want %d/%d/%d", pass, fail, unchecked, tc.pass, tc.fail, tc.unchecked)
			}
		})
	}
}

func TestValidateEmptyFile(t *testing.T) {
	for _, text := range []string{"", " \n\t\n"} {
		problems, _ := Validate(text)
		if len(problems) != 1 || problems[0] != "no result lines" {
			t.Errorf("Validate(%q) problems = %v, want [no result lines]", text, problems)
		}
	}
}

func TestValidate(t *testing.T) {
	good := writePNG(t, "a.png")
	tiny := writePNGSize(t, "tiny.png", 1)
	sel := " | " + partSel + " | " + partSel
	pass := func(mock, built string) string {
		return "down: pass " + good + " " + good + " | " + mock + " | " + built
	}
	empty := filepath.Join(t.TempDir(), "empty.png")
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		text string
		want string // substring of the single problem, "" for none
	}{
		{"pass with viewable pngs", "down: pass " + good + " " + good + sel, ""},
		{"fail and unchecked need no pngs", "a: fail gap differs\nb: unchecked empty read\n", ""},
		{"pass without paths", "down: pass", "needs the mock and built PNG paths"},
		{"pass with one path", "down: pass " + good + sel, "needs the mock and built PNG paths"},
		{"pass with empty png", "down: pass " + good + " " + empty + sel, "unviewable"},
		{"pass with missing png", "down: pass " + good + " /nope.png" + sel, "unviewable"},
		{"pass with tiny png", "down: pass " + good + " " + tiny + sel, "blank capture"},
		{"pass without selectors", "down: pass " + good + " " + good, "needs `| <mock selector>"},
		{"same part, state prefix on the mock only", pass("[data-mock-state=down] [data-mock-part=p]", "[data-mock-part=p]"), ""},
		{"same part, quoted and unquoted", pass(`[data-mock-part="p"]`, "[data-mock-part='p']"), ""},
		{"other part name", pass("[data-mock-part=p]", "[data-mock-part=q]"), `different parts: "[data-mock-part=p]" vs "[data-mock-part=q]"`},
		{"built selector without the hook", pass("[data-mock-part=p]", "main"), `different parts: "[data-mock-part=p]" vs "main"`},
		{"shared selector without the part", pass("[data-mock-part=p]", "[data-mock-state=down]"), "different parts"},
		{"part hook without a name", pass("[data-mock-part]", "[data-mock-part]"), "different parts"},
		{"whole state, different built selector", pass("[data-mock-state=down]", "main .card"), ""},
		{"whole state, empty built selector", pass("[data-mock-state=down]", ""), "needs a built selector"},
		{"mock selector names neither", pass("main", "main"), "names neither"},
		{"unknown verdict", "down: matches", "unknown verdict"},
		{"no state", "pass", "want `<state>"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := Validate(tc.text)
			if tc.want == "" {
				if len(got) != 0 {
					t.Fatalf("want no problems, got %v", got)
				}
				return
			}
			if len(got) != 1 || !strings.Contains(got[0], tc.want) {
				t.Fatalf("want one problem containing %q, got %v", tc.want, got)
			}
		})
	}
}

func TestValidateHelper(t *testing.T) {
	const (
		header = "# gx-mock-look 2"
		color  = "down\tp\tcolor\tred\tred\tok"
		label  = "down\tp\ttext\tLabel\tLabel\tok"
		other  = "down\tq\tpart\tpresent\tabsent\tmissing"
		state  = "[data-mock-state=down]"
	)
	rows := writeLook(t, header, "\tstate\tdown\tcomplete", color, label, "", "\tstate\tup\tfiltered", "up\tp\tpart\tpresent\tabsent\tmissing")
	partRows := writeLook(t, "# gx-mock-look 1", color, label, other)
	labelOnly := writeLook(t, header, label)
	citation := "helper " + rows
	pass := func(evidence, mock, built string) string {
		return "down: pass " + evidence + " | " + mock + " | " + built
	}
	withRows := func(lines ...string) string {
		return pass("helper "+writeLook(t, append([]string{header}, lines...)...), partSel, partSel)
	}
	cases := []struct {
		name         string
		text         string
		wantProblems []string
		wantViewed   string
	}{
		{name: "part ignores other parts", text: pass("helper "+partRows, state+" "+partSel, partSel), wantViewed: "down: " + partRows + " ok (2 rows, 1 parts)"},
		{name: "whole state ignores other states", text: pass(citation, state, "main"), wantViewed: "down: " + rows + " ok (2 rows, 1 parts)"},
		{name: "whole state requires coverage", text: pass("helper "+writeLook(t, header, "\tstate\tup\tcomplete", color, label), state, "main"), wantProblems: []string{"no state coverage"}},
		{name: "old reports lack whole state coverage", text: pass("helper "+writeLook(t, "# gx-mock-look 1", color, label), state, "main"), wantProblems: []string{"no state coverage"}},
		{name: "different parts", text: pass(citation, partSel, "[data-mock-part=q]"), wantProblems: []string{"different parts"}},
		{name: "empty built selector", text: pass(citation, state, ""), wantProblems: []string{"needs a built selector"}},
		{name: "mock selector names neither", text: pass(citation, "main", "main"), wantProblems: []string{"names neither"}},
		{name: "png before helper citation", text: pass("mock.png "+citation, partSel, partSel), wantProblems: []string{"cannot mix PNG paths and a helper citation"}},
		{name: "png after helper citation", text: pass(citation+" built.png", partSel, partSel), wantProblems: []string{"cannot mix PNG paths and a helper citation"}},
		{name: "missing file", text: pass("helper "+filepath.Join(t.TempDir(), "absent.tsv"), partSel, partSel), wantProblems: []string{`state "down" part "p"`, "absent.tsv"}},
		{name: "wrong header", text: pass("helper "+writeLook(t, header+" ", color, label), partSel, partSel), wantProblems: []string{`state "down" part "p"`, "row 1"}},
		{name: "bad field count", text: withRows(color, "down\tp\ttext\tLabel\tok"), wantProblems: []string{`state "down" part "p"`, "row 3", "fields"}},
		{name: "unknown verdict", text: withRows(color, label+"ay"), wantProblems: []string{`state "down" part "p"`, "row 3", "unknown verdict"}},
		{name: "no state rows", text: withRows("up\tp\tcolor\tred\tred\tok"), wantProblems: []string{`state "down" part "p"`, "no rows for state"}},
		{name: "no part rows", text: withRows(other), wantProblems: []string{`state "down" part "p"`, "no rows for part"}},
		{name: "no child count row passes", text: pass("helper "+labelOnly, partSel, partSel), wantViewed: "down: " + labelOnly + " ok (1 rows, 1 parts)"},
		{name: "no text", text: withRows(color), wantProblems: []string{`state "down" part "p"`, "missing text row"}},
		{name: "property differs", text: withRows(color, label, "down\tp\twidth\t20px\t40px\tdiff"), wantProblems: []string{`state "down" part "p"`, `"width" diff: expected "20px", actual "40px"`}},
		{name: "text differs", text: withRows(color, "down\tp\ttext\tLabel\tOther\tdiff"), wantProblems: []string{`state "down" part "p"`, `"text" diff: expected "Label", actual "Other"`}},
		{name: "part missing", text: withRows("down\tp\tpart\tpresent\tabsent\tmissing"), wantProblems: []string{`state "down" part "p"`, `"part" missing: expected "present", actual "absent"`}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			problems, viewed := Validate(tc.text)
			if len(tc.wantProblems) != 0 {
				if len(problems) != 1 || len(viewed) != 0 {
					t.Fatalf("want one problem and no viewed lines, got %v and %v", problems, viewed)
				}
				for _, want := range tc.wantProblems {
					if !strings.Contains(problems[0], want) {
						t.Errorf("want problem containing %q, got %q", want, problems[0])
					}
				}
				return
			}
			if len(problems) != 0 || len(viewed) != 1 || viewed[0] != tc.wantViewed {
				t.Fatalf("want viewed line %q without problems, got %v and %v", tc.wantViewed, viewed, problems)
			}
		})
	}
}

func TestValidateHelperReportsEveryPartProblem(t *testing.T) {
	path := writeLook(t, "# gx-mock-look 2",
		"\tstate\tdown\tcomplete",
		`down	p	text	Line\nLabel	Line\tOther	diff`,
		"down\tq\tpart\tpresent\tabsent\tmissing",
	)
	problems, viewed := Validate("down: pass helper " + path + " | [data-mock-state=down] | main")
	if len(problems) != 2 || len(viewed) != 0 {
		t.Fatalf("want a problem for each part and no viewed lines, got %v and %v", problems, viewed)
	}
	if !strings.Contains(problems[0], `state "down" part "p"`) ||
		!strings.Contains(problems[0], `"text" diff: expected "Line\nLabel", actual "Line\tOther"`) ||
		!strings.Contains(problems[1], `state "down" part "q"`) ||
		!strings.Contains(problems[1], `"part" missing: expected "present", actual "absent"`) {
		t.Fatalf("want both part names, properties and values, got %v", problems)
	}
}

func TestValidateHelperReportsOtherPartsWithMalformedRow(t *testing.T) {
	path := writeLook(t, "# gx-mock-look 2",
		"\tstate\tdown\tcomplete",
		"down\tp\tcolor\tred\tred\tok",
		"down\tp\ttext\tLabel\tLabel\tinvalid",
		"down\tq\tcolor\tred\tred\tok",
	)
	problems, viewed := Validate("down: pass helper " + path + " | [data-mock-state=down] | main")
	if len(problems) != 2 || len(viewed) != 0 {
		t.Fatalf("want a problem for each part and no viewed lines, got %v and %v", problems, viewed)
	}
	if !strings.Contains(problems[0], `state "down" part "p"`) ||
		!strings.Contains(problems[0], "unknown verdict") ||
		!strings.Contains(problems[1], `state "down" part "q"`) ||
		!strings.Contains(problems[1], "missing text row") {
		t.Fatalf("want the malformed row and the other part's missing row, got %v", problems)
	}
}

func TestValidatePNGPassChecksLookBeside(t *testing.T) {
	const header = "# gx-mock-look 2"
	okRow := "down\tp\ttext\ta\ta\tok"
	diffRow := "down\tp\ttext\ta\tb\tdiff"
	otherDiff := "up\tp\ttext\ta\tb\tdiff"
	cases := []struct {
		name  string
		look  []string // nil: no look.tsv
		wants []string
	}{
		{"clean look", []string{header, okRow}, nil},
		{"diff row same state", []string{header, okRow, diffRow}, []string{`state "down"`, "look.tsv", "row 3", diffRow}},
		{"diff row other state", []string{header, okRow, otherDiff}, nil},
		{"no look.tsv", nil, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			mock, built := filepath.Join(dir, "mock.png"), filepath.Join(dir, "built.png")
			for _, p := range []string{mock, built} {
				if err := os.Rename(writePNG(t, "x.png"), p); err != nil {
					t.Fatal(err)
				}
			}
			if tc.look != nil {
				if err := os.WriteFile(filepath.Join(dir, "look.tsv"), []byte(strings.Join(tc.look, "\n")+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			problems, _ := Validate("down: pass " + mock + " " + built + " | " + partSel + " | " + partSel)
			if len(tc.wants) == 0 {
				if len(problems) != 0 {
					t.Fatalf("Validate = %v, want no problems", problems)
				}
				return
			}
			if len(problems) != 1 {
				t.Fatalf("Validate = %v, want one problem", problems)
			}
			for _, w := range tc.wants {
				if !strings.Contains(problems[0], w) {
					t.Errorf("problem %q lacks %q", problems[0], w)
				}
			}
		})
	}
}

func TestValidateHelperPassIgnoresLookBeside(t *testing.T) {
	// A helper pass reads its own rows file only, never a look.tsv by the PNGs.
	rows := writeLook(t, "# gx-mock-look 2", "down\tp\ttext\ta\ta\tok", "\tstate\tdown\tfiltered")
	problems, _ := Validate("down: pass helper " + rows + " | " + partSel + " | " + partSel)
	if len(problems) != 0 {
		t.Fatalf("Validate = %v, want no problems", problems)
	}
}
