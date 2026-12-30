package mockcapture

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/mockreview"
)

func TestLook_RefusesTouchStates(t *testing.T) {
	for _, tc := range []struct {
		width   int
		states  []string
		fixture bool
		refused bool
	}{{390, []string{"a"}, true, true}, {744, nil, true, true}, {745, nil, true, false}, {390, nil, false, false}} {
		t.Run(fmt.Sprintf("%d fixture=%v", tc.width, tc.fixture), func(t *testing.T) {
			dir := testutil.TempRepo(t)
			source := "main.go"
			if tc.fixture {
				source = "testutil/gxfixture/f.go"
			}
			testutil.WriteFile(t, dir, source, "package p")
			testutil.GitOutput(t, dir, "add", ".")
			testutil.GitOutput(t, dir, "commit", "-m", "code")
			file := filepath.Join(dir, "mock.html")
			src := fmt.Sprintf("<section data-mock-state='a' data-mock-width='%d'><div data-mock-part='card'></div></section>", tc.width)
			if err := os.WriteFile(file, []byte(src), 0o600); err != nil {
				t.Fatal(err)
			}
			calls := 0
			b := Browser{Dir: dir, Run: func(_ string, _ ...string) ([]byte, []byte, error) {
				calls++
				return []byte(`{"isError":false,"result":"{\"parts\":{\"card\":{\"mock\":{\"status\":\"present\"},\"built\":{\"status\":\"present\"}}}}"}`), nil, nil
			}}
			err := Look(b, LookRequest{ShootRequest: ShootRequest{File: file, Out: dir, States: tc.states}}, io.Discard)
			if !tc.refused {
				if calls == 0 {
					t.Fatalf("the state was not compared: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), `state "a"`) || !strings.Contains(err.Error(), "gx tickets mock check") {
				t.Fatalf("err = %v, want it to name the state and gx tickets mock check", err)
			}
			if _, statErr := os.Stat(filepath.Join(dir, "look.tsv")); calls != 0 || statErr == nil {
				t.Fatalf("browser calls = %d, look.tsv stat = %v, want neither", calls, statErr)
			}
		})
	}
}

func TestLook_TolerancesAndRows(t *testing.T) {
	for _, tc := range []struct {
		name, property, expected, actual, verdict string
	}{
		{"one pixel", "font-size", "12px", "13px", "ok"},
		{"two pixels", "font-size", "12px", "14px", "diff"},
		{"left moved", "box-x", "8px", "215px", "diff"},
		{"left one pixel", "box-x", "8px", "9px", "ok"},
		{"top moved", "box-y", "215px", "8px", "diff"},
		{"top one pixel", "box-y", "8px", "7px", "ok"},
		{"second box dimension", "box", "40px 20px", "40px 22px", "diff"},
		{"color channel", "color", "rgb(0, 0, 0)", "rgb(1, 0, 0)", "diff"},
		{"equivalent color", "color", "rgb(0, 0, 0)", "rgba(0,0,0,1)", "ok"},
		{"text spacing", "text", "Open   menu", "  Open menu  ", "ok"},
		{"changed word", "text", "Open menu", "Close menu", "diff"},
		{"matrix tolerance", "transform", "matrix(1, 0, 0, 1, 0, 0)", "matrix(1.01, 0, 0, 1, 0, 0)", "ok"},
		{"matrix difference", "transform", "matrix(1, 0, 0, 1, 0, 0)", "matrix(1.02, 0, 0, 1, 0, 0)", "diff"},
		{"font fallback", "font-family", "'Open Sans', serif", "\"open sans\", sans-serif", "ok"},
		{"escaped value", "text", "This\\path\tand\nnewline", "Other text", "diff"},
		{"ages differ", "text", "gx · filed 36s ago", "gx · filed 45s ago", "ok"},
		{"age unit differs", "text", "59s ago", "1m ago", "ok"},
		{"printed age forms", "text", "2h 5m ago, 3 DAYS AGO, <1m ago, 2w ago", "3d 4h ago, 2 min ago, 1 h ago, 6m ago", "ok"},
		{"word beside an age", "text", "filed 36s ago", "asked 36s ago", "diff"},
		{"age against no age", "text", "filed 36s ago", "filed", "diff"},
		{"aged width", "box", "40px 20px", "46px 20px", "ok"},
		{"aged height", "box", "40px 20px", "40px 30px", "diff"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			file := filepath.Join(dir, "mock.html")
			if err := os.WriteFile(file, []byte(
				"<section data-mock-state='a' data-mock-width='1280'><div data-mock-part='card'></div></section>",
			), 0o600); err != nil {
				t.Fatal(err)
			}
			mock, built := lookTestValues(), lookTestValues()
			mock[tc.property], built[tc.property] = tc.expected, tc.actual
			if strings.HasPrefix(tc.name, "aged ") {
				mock["text"], built["text"] = "9s ago", "12s ago"
			}
			b := Browser{Run: func(_ string, _ ...string) ([]byte, []byte, error) {
				part := func(values map[string]string) map[string]any {
					return map[string]any{"status": "present", "values": values}
				}
				result, err := json.Marshal(map[string]any{"parts": map[string]any{
					"card": map[string]any{"mock": part(mock), "built": part(built)},
				}})
				if err != nil {
					return nil, nil, err
				}
				reply, err := json.Marshal(map[string]any{"isError": false, "result": string(result)})
				return reply, nil, err
			}}
			if err := Look(b, LookRequest{ShootRequest: ShootRequest{File: file, Out: dir}}, io.Discard); err != nil {
				t.Fatalf("Look returned an error: %v", err)
			}
			data, err := os.ReadFile(filepath.Join(dir, "look.tsv"))
			if err != nil {
				t.Fatalf("Look did not write look.tsv: %v", err)
			}
			header, rows, _ := strings.Cut(string(data), "\n")
			if header != "# gx-mock-look 2" {
				t.Fatalf("header = %q", header)
			}
			coverage, rows, _ := strings.Cut(rows, "\n")
			if coverage != "\tstate\ta\tcomplete" {
				t.Fatalf("state coverage = %q", coverage)
			}
			seen := make(map[string]bool)
			for _, line := range strings.Split(strings.TrimSuffix(rows, "\n"), "\n") {
				fields := strings.Split(line, "\t")
				if len(fields) != 6 || fields[0] != "a" || fields[1] != "card" {
					t.Fatalf("invalid row: %q", line)
				}
				seen[fields[2]] = true
				if fields[2] != tc.property {
					if fields[5] != "ok" {
						t.Errorf("unchanged property: %q", line)
					}
					continue
				}
				if fields[5] != tc.verdict {
					t.Errorf("row %q, want verdict %s", line, tc.verdict)
				}
				if tc.name == "escaped value" && fields[3] != "This\\\\path\\tand\\nnewline" {
					t.Errorf("escaped expected value = %q", fields[3])
				}
			}
			for property := range mock {
				if !seen[property] {
					t.Errorf("missing %s row", property)
				}
			}
		})
	}
}

func lookTestValues() map[string]string {
	return map[string]string{
		"opacity": "1", "box": "40px 20px", "box-x": "8px", "box-y": "8px",
		"color": "rgb(0, 0, 0)", "background": "none",
		"border": "0px none rgb(0, 0, 0)", "outline": "rgb(0, 0, 0) none 0px",
		"box-shadow": "none", "fill": "rgb(0, 0, 0)", "stroke": "none",
		"transform": "none", "font-family": "serif", "font-size": "12px", "font-weight": "400",
		"padding": "0px", "gap": "8px", "radius": "0px",
		"text": "Open menu",
	}
}

func TestPairNodes(t *testing.T) {
	node := func(tag, text string, kids ...lookNode) lookNode {
		return lookNode{Tag: tag, Values: map[string]string{"text": text}, Kids: kids}
	}
	describe := func(pairs []nodePair) string {
		var out []string
		for _, p := range pairs {
			switch {
			case p.built == nil:
				out = append(out, "missing "+p.path)
			case p.mock == nil:
				out = append(out, "extra "+p.path)
			default:
				out = append(out, "pair "+p.path)
			}
		}
		return strings.Join(out, ", ")
	}
	tests := []struct {
		name        string
		mock, built []lookNode
		want        string
	}{
		{"same", []lookNode{node("p", "a"), node("p", "b")}, []lookNode{node("p", "a"), node("p", "b")}, "pair p[1], pair p[2]"},
		{"changed text pairs by tag", []lookNode{node("p", "01")}, []lookNode{node("p", "1")}, "pair p[1]"},
		{"extra heading", []lookNode{node("p", "a")}, []lookNode{node("h2", "x"), node("p", "a")}, "extra h2[1], pair p[1]"},
		{"missing paragraph", []lookNode{node("p", "a"), node("p", "b")}, []lookNode{node("p", "a")}, "pair p[1], missing p[2]"},
		{"different tag", []lookNode{node("span", "a")}, []lookNode{node("div", "a")}, "pair span[1]"},
		{"different tag, same look", []lookNode{node("span", "")}, []lookNode{node("div", "")}, "pair span[1]"},
		{"different tag and look", []lookNode{node("span", "a")}, []lookNode{node("div", "")}, "missing span[1], extra div[1]"},
		{"changed ages pair with their own line",
			[]lookNode{node("p", "filed 5s ago"), node("p", "asked 9s ago")},
			[]lookNode{node("p", "new"), node("p", "filed 12s ago"), node("p", "asked 1m ago")},
			"extra p[1], pair p[1], pair p[2]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := describe(pairNodes(tt.mock, tt.built)); got != tt.want {
				t.Errorf("pairs = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestElementRowValues(t *testing.T) {
	button := func(words string) lookNode {
		return lookNode{Tag: "button", Words: words, Values: map[string]string{"box": "40px 20px"}}
	}
	sample := button("")
	sample.Sample = true
	for _, tc := range []struct {
		name string
		node lookNode
		want string
	}{
		{"words", button("Archive all"), "Archive all"},
		{"no words", button(""), "40px 20px"},
		{"sample with no words", sample, "20px"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			missing, added := elementRow(t, []lookNode{tc.node}, nil), elementRow(t, nil, []lookNode{tc.node})
			if missing.MockValue != tc.want || missing.BuiltValue != "absent" {
				t.Errorf("missing row = %q, %q, want %q, absent", missing.MockValue, missing.BuiltValue, tc.want)
			}
			if added.MockValue != "absent" || added.BuiltValue != tc.want {
				t.Errorf("added row = %q, %q, want absent, %q", added.MockValue, added.BuiltValue, tc.want)
			}
		})
	}

	added := func(words string) mockreview.Difference {
		return elementRow(t, nil, []lookNode{button(words)})
	}
	if SameDifference(added("Archive all"), added("Delete all")) {
		t.Error("added buttons with different words match")
	}
	if !SameDifference(added("Archive all"), added("Archive all")) {
		t.Error("added buttons with the same words do not match")
	}
	stored := added("Archive all")
	stored.MockValue, stored.BuiltValue = "absent", "present"
	if SameDifference(stored, added("Archive all")) {
		t.Error("a stored present/absent approval matches a new element row")
	}

	if !SameDifference(added("filed 36s ago"), added("filed 2 MIN ago")) {
		t.Error("element rows that differ only by age do not match")
	}
	if SameDifference(added("filed 36s ago"), added("asked 36s ago")) {
		t.Error("element rows with different words beside an age match")
	}
	text := mockreview.Difference{Part: "card", Property: "div[1] text", MockValue: "filed 36s ago", BuiltValue: "asked 36s ago"}
	later := text
	later.MockValue, later.BuiltValue = "filed 1h 2m ago", "asked 3d ago"
	if !SameDifference(text, later) {
		t.Error("a stored text difference does not match the same one at another age")
	}

	aged := func(words, box string) []lookNode {
		node := button(words)
		node.Values["box"] = box
		return []lookNode{node}
	}
	report := lookReport{counts: map[string]int{}}
	report.compareNodes("s", "card", "", aged("9s ago", "40px 20px"), aged("12s ago", "46px 20px"))
	if len(report.differences) != 0 {
		t.Errorf("an aged element's width gave rows: %+v", report.differences)
	}
}

func TestLook_LivePartSkipsItsContent(t *testing.T) {
	reading := func(text, box string, live bool) lookReading {
		return lookReading{
			Status: "present", Live: live,
			Values: map[string]string{"opacity": "1", "box": box, "box-x": "0px", "box-y": "0px", "text": text},
			Tree:   []lookNode{{Tag: "p", Words: text, Values: map[string]string{"text": text}}},
		}
	}
	// The ages alone would let the width differ on a part that is not live.
	mock := reading("seen 9s ago", "100px 40px", false)
	other := reading("12 dollars", "100px 40px", true)
	other.Tree = append(other.Tree, lookNode{Tag: "svg", Values: map[string]string{"box": "1px 1px"}})
	for _, tc := range []struct {
		name  string
		built lookReading
		want  []string
	}{
		{"differing content", other, nil},
		{"differing box", reading("seen 12s ago", "110px 40px", true), []string{"box"}},
		{"missing part", lookReading{Status: "missing"}, []string{"part"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report := lookReport{counts: map[string]int{}}
			if err := report.compare("s", "card", lookPair{Mock: mock, Built: tc.built}); err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, row := range report.differences {
				got = append(got, row.property)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("differences = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestLook_BackgroundIgnoresRunAddress(t *testing.T) {
	image := func(host, session, id string) string {
		return `url("` + host + `/v1/sessions/images?session=` + session + `&id=` + id + `")`
	}
	kept := image("https://127.0.0.1:64076", "f02fcb", "0000a001")
	for _, tc := range []struct {
		name, built string
		want        bool
	}{
		{"another run", image("http://localhost:5173", "9ab1", "0000a001"), true},
		{"another image", image("https://127.0.0.1:64076", "f02fcb", "0000a002"), false},
		{"another path", strings.Replace(kept, "images", "files", 1), false},
		{"no image", "none", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, property := range []string{"background", "button[1] background"} {
				a := mockreview.Difference{Part: "thumb", Property: property, MockValue: "none", BuiltValue: kept}
				b := a
				b.BuiltValue = tc.built
				if got := SameDifference(a, b); got != tc.want {
					t.Errorf("SameDifference of %s = %t, want %t", property, got, tc.want)
				}
			}
			report := lookReport{counts: map[string]int{}}
			node := func(background string) []lookNode {
				return []lookNode{{Tag: "button", Values: map[string]string{"background": background}}}
			}
			report.compareNodes("s", "thumb", "", node(kept), node(tc.built))
			if got := len(report.differences) == 0; got != tc.want {
				t.Errorf("compared as equal = %t, want %t", got, tc.want)
			}
		})
	}
}

// elementRow is the one difference that comparing the two lists writes.
func elementRow(t *testing.T, mock, built []lookNode) mockreview.Difference {
	t.Helper()
	report := lookReport{counts: map[string]int{}}
	report.compareNodes("s", "card", "", mock, built)
	if len(report.differences) != 1 {
		t.Fatalf("got %d rows, want 1", len(report.differences))
	}
	row := report.differences[0]
	return mockreview.Difference{Part: row.part, Property: row.property, MockValue: row.expected, BuiltValue: row.actual}
}

// Only the browser tests run the script, so a fragment left out of it would
// pass gx check.
func TestLookScript_FillsEveryPlaceholder(t *testing.T) {
	script, err := lookJob{}.script()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(script, "withFixedTimes") {
		t.Error("script has no withFixedTimes")
	}
	for _, left := range []string{"__FIXED_TIMES__", "__SETTLE__", "__JOB__"} {
		if strings.Contains(script, left) {
			t.Errorf("script still holds %s", left)
		}
	}
}

func TestLookOutputCapsRowsPerPart(t *testing.T) {
	var report lookReport
	report.counts = map[string]int{}
	for i := 0; i < 12; i++ {
		report.add("s", "page", fmt.Sprintf("a[%d] box-y", i), "1px", "2px", "diff", lookAt{})
	}
	report.add("s", "page", "p[1] color", "red", "blue", "diff", lookAt{})
	report.add("s", "page", "p[2] element", "present", "absent", "missing", lookAt{})
	report.add("s", "other", "color", "red", "blue", "diff", lookAt{})

	capped := report.output("/x/look.tsv", false)
	lines := strings.Split(strings.TrimSpace(capped), "\n")
	// path, 8 page rows, 1 more-line, 1 other row, 1 total line
	if len(lines) != 12 {
		t.Fatalf("capped output has %d lines:\n%s", len(lines), capped)
	}
	if !strings.Contains(lines[1], "p[2] element") || !strings.Contains(lines[2], "p[1] color") {
		t.Errorf("worst rows are not first:\n%s", capped)
	}
	if !strings.Contains(capped, "s page: 6 more rows in look.tsv (6 position)") {
		t.Errorf("missing the count of hidden rows:\n%s", capped)
	}
	if all := report.output("/x/look.tsv", true); strings.Count(all, "\tdiff\n")+strings.Count(all, "\tmissing\n") != 15 {
		t.Errorf("--rows output dropped rows:\n%s", all)
	}
	if got := strings.Count(report.rows.String(), "\n"); got != 15 {
		t.Errorf("look.tsv rows = %d, want all 15", got)
	}
}
