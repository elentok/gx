package presentations

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

func diagrams(sources ...string) *Presentation {
	p := &Presentation{Slides: []Slide{{Layout: "opening"}, {Layout: "content"}}}
	for _, source := range sources {
		p.Slides[1].Columns = append(p.Slides[1].Columns, []Component{{Type: "diagram", Source: source}})
	}
	return p
}

var pele = diagramChecker{script: peleScript, limit: drawLimit}

func TestDiagramCheck_PassesAValidDiagram(t *testing.T) {
	warnings, err := pele.check(diagrams("flowchart TD\n  A --> B"))
	if err != nil || len(warnings) != 0 {
		t.Errorf("check = %q, %v; want neither", warnings, err)
	}
}

func TestDiagramCheck_RefusesWhatPeleCannotDraw(t *testing.T) {
	_, err := pele.check(diagrams("flowchart TD\n  A --> B", "A --> B"))

	const want = "slide 2, column 2, component 1: the diagram cannot be drawn: No diagram type detected"
	if err == nil || !strings.HasPrefix(err.Error(), want) {
		t.Errorf("err = %v; want %q", err, want)
	}
}

func TestDiagramCheck_WarnsWhenTheCheckerFails(t *testing.T) {
	const at = "slide 2, column 1, component 1: the diagram was not checked: "
	tests := []struct {
		name, script, want string
	}{
		{"another error", `var pele = {render: function () { null.x }}`, "TypeError"},
		{"thrown null", `var pele = {render: function () { throw null }}`, "null"},
		{"bundle does not parse", `var pele = (`, "SyntaxError"},
		{"bundle throws", `throw new Error("no load")`, "no load"},
		{"no render", `var pele = {}`, "pele.render"},
		{"too slow", `var pele = {render: function () { for (;;) {} }}`, "took more than 50ms"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := diagramChecker{script: tt.script, limit: drawLimit}
			if tt.name == "too slow" {
				d.limit = 50 * time.Millisecond
			}

			warnings, err := d.check(diagrams("x"))

			if err != nil || len(warnings) != 1 ||
				!strings.HasPrefix(warnings[0], at) || !strings.Contains(warnings[0], tt.want) {
				t.Errorf("check = %q, %v; want one warning with %q", warnings, err, tt.want)
			}
		})
	}
}

func TestDiagramCheck_AFaultyCheckerDoesNotBlockAWrite(t *testing.T) {
	const deck = `{"version": 1, "title": "Demo", "slides": [{"layout": "opening", "title": "Hi"},
		{"layout": "content", "title": "T", "columns": [[{"type": "diagram", "source": "x"}]]}]}`
	const want = "slide 2, column 1, component 1: the diagram was not checked: "

	tests := []struct {
		name  string
		write func(t *testing.T, path string) (warnings []string, err error)
	}{
		{"create", func(t *testing.T, path string) ([]string, error) {
			return Create(path, []byte(deck))
		}},
		{"save", func(t *testing.T, path string) ([]string, error) {
			old := []byte(`{"version": 1, "title": "Old", "slides": [{"layout": "opening", "title": "Hi"}]}`)
			if _, err := Create(path, old); err != nil {
				t.Fatal(err)
			}
			current, err := Read(path)
			if err != nil {
				t.Fatal(err)
			}
			return Save(path, []byte(deck), Revision(current))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("XDG_STATE_HOME", t.TempDir())
			path := File(t.TempDir(), "proj", "demo")
			sound := writeChecker
			t.Cleanup(func() { writeChecker = sound })
			writeChecker = diagramChecker{script: `var pele = {}`, limit: drawLimit}

			warnings, err := tt.write(t, path)

			if err != nil || len(warnings) != 1 || !strings.HasPrefix(warnings[0], want) {
				t.Errorf("%s = %q, %v; want one warning %q", tt.name, warnings, err, want)
			}
			if data, err := Read(path); err != nil || !strings.Contains(string(data), `"title": "Demo"`) {
				t.Errorf("file = %s, %v; want the new deck", data, err)
			}
		})
	}
}

func TestDiagramCheck_ChecksTheNextDiagramAfterAnInterrupt(t *testing.T) {
	d := diagramChecker{limit: 200 * time.Millisecond, script: `var pele = {render: function (source) {
		if (source === "slow") for (;;) {}
		var e = new Error("bad line"); e.name = "PeleError"; throw e
	}}`}

	_, err := d.check(diagrams("slow", "bad"))

	if err == nil || !strings.Contains(err.Error(), "column 2, component 1: the diagram cannot be drawn: bad line") {
		t.Errorf("err = %v; want the second diagram refused", err)
	}
}

// samples holds one diagram of each type Pele detects, by its Mermaid type.
var samples = map[string]string{
	"agentflow":     "agentflow-beta\n  A --> B",
	"architecture":  "architecture-beta\n  service db(database)[Database]",
	"block":         "block-beta\n  a b c",
	"c4":            "C4Context\n  Person(a, \"A\")",
	"classDiagram":  "classDiagram\n  Animal <|-- Duck",
	"cynefin":       "cynefin-beta\n  complex\n    \"Probe\"",
	"er":            "erDiagram\n  A ||--o{ B : has",
	"eventmodeling": "eventmodeling\n  tf 01 ui Cart",
	"flowchart-elk": "flowchart-elk TD\n  A --> B",
	"flowchart-v2":  "flowchart TD\n  A --> B",
	"gantt":         "gantt\n  dateFormat YYYY-MM-DD\n  section S\n  Task :a, 2026-01-01, 3d",
	"gitGraph":      "gitGraph\n  commit\n  branch dev\n  commit",
	"info":          "info",
	"ishikawa":      "ishikawa-beta\n  Problem\n    Cause\n      Detail",
	"journey":       "journey\n  section S\n    Task: 5: Me",
	"kanban":        "kanban\n  todo[Todo]\n    t1[Task]",
	"mindmap":       "mindmap\n  root\n    child",
	"packet":        "packet-beta\n  0-15: \"Port\"",
	"pie":           "pie\n  \"A\" : 1",
	"quadrantChart": "quadrantChart\n  A: [0.3, 0.6]",
	"radar":         "radar-beta\n  axis a, b, c\n  curve x{1, 2, 3}",
	"railroad":      "railroad-beta\n  rule = terminal(\"a\") ;",
	"railroadAbnf":  "railroad-abnf-beta\n  rule = \"a\" ;",
	"railroadEbnf":  "railroad-ebnf-beta\n  rule = \"a\" ;",
	"railroadPeg":   "railroad-peg-beta\n  rule <- \"a\" ;",
	"requirement":   "requirementDiagram\n  requirement r {\n    id: 1\n    text: t\n  }",
	"sankey":        "sankey-beta\n\nA,B,10",
	"sequence":      "sequenceDiagram\n  A->>B: hi",
	"stateDiagram":  "stateDiagram-v2\n  [*] --> A",
	"swimlane":      "swimlane-beta LR\n  subgraph one\n    A --> B\n  end",
	"timeline":      "timeline\n  2026 : start",
	"treeView":      "treeView-beta\n  \"root\"\n    \"leaf\"",
	"treemap":       "treemap-beta\n\"Root\"\n    \"Leaf\": 10",
	"usecase":       "usecase-beta\n  actor A\n  A --> Login",
	"venn":          "venn-beta\n  set A\n  set B\n  union A,B",
	"wardley":       "wardley-beta\n  component Tea [0.6, 0.8]",
	"xychart":       "xychart-beta\n  x-axis [a, b]\n  bar [1, 2]",
}

// pele.registered only tests one type, so the list is read from the bundle's
// detection table: ["type","mermaidType",/pattern/].
func TestDiagramCheck_DrawsEveryTypePeleSupports(t *testing.T) {
	var types []string
	for _, m := range regexp.MustCompile(`\["\w+","([\w-]+)",/`).FindAllStringSubmatch(peleScript, -1) {
		types = append(types, m[1])
	}
	slices.Sort(types)
	if len(types) == 0 {
		t.Fatal("the bundle lists no diagram types")
	}
	for _, typ := range types {
		source, ok := samples[typ]
		if !ok {
			t.Errorf("%s: no sample", typ)
			continue
		}
		t.Run(typ, func(t *testing.T) {
			warnings, err := pele.check(diagrams(source))
			if err != nil || len(warnings) != 0 {
				t.Errorf("check = %q, %v; want neither", warnings, err)
			}
		})
	}
}

func TestPeleBundle_IsTheVersionTheWebUses(t *testing.T) {
	lock, err := os.ReadFile("../webui/pnpm-lock.yaml")
	if err != nil {
		t.Fatal(err)
	}
	web := regexp.MustCompile(`\n      pele:\n        specifier: .*\n        version: (\S+)`).FindSubmatch(lock)
	if web == nil {
		t.Fatal("no pele version in pnpm-lock.yaml")
	}

	first, _, _ := strings.Cut(peleScript, "\n")

	if want := "/*! Pele " + string(web[1]) + " |"; !strings.HasPrefix(first, want) {
		t.Errorf("bundle starts %q; want %q", first, want)
	}
}
