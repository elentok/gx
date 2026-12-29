package migrations

import (
	"flag"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicwrite"
	"github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/schema"
	sliceslist "github.com/elentok/gx/tickets/slices"
)

const snapshotPath = "testdata/schema.snapshot"

var updateSnapshot = flag.Bool("update-schema-snapshot", false, "rewrite "+snapshotPath)

// schemaSnapshot renders the parts of the ticket schema a migration step may
// need to react to: struct fields, closed enums and the section names the
// loaders look for.
func schemaSnapshot() string {
	var b strings.Builder
	for _, v := range []any{
		schema.Ticket{}, tickets.Epic{}, epicwrite.EpicFields{}, sliceslist.Entry{},
		mockreview.Data{}, mockreview.Round{}, mockreview.Group{}, mockreview.GroupScreen{},
		mockreview.Screen{}, mockreview.Difference{}, mockreview.Box{}, mockreview.Answer{},
		mockreview.Mark{}, mockreview.Repair{}, mockreview.Approval{},
		mockreview.Measurement{}, mockreview.Size{},
	} {
		t := reflect.TypeOf(v)
		fmt.Fprintf(&b, "struct %s.%s\n", t.PkgPath()[strings.LastIndex(t.PkgPath(), "/")+1:], t.Name())
		for i := range t.NumField() {
			f := t.Field(i)
			fmt.Fprintf(&b, "  %s %s %s\n", f.Name, f.Type, f.Tag)
		}
	}
	enums := schema.Enums()
	names := make([]string, 0, len(enums))
	for name := range enums {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		fmt.Fprintf(&b, "enum %s: %s\n", name, strings.Join(enums[name], " "))
	}
	fmt.Fprintf(&b, "epic server-stamped: %s\n", strings.Join(epicwrite.EpicServerStamped, " "))
	fmt.Fprintf(&b, "sections: %s | %s | %s\n", schema.PausedHeading, tickets.LegacyAnswerHeading, tickets.LegacyRepairHeading)
	return b.String()
}

// checkSnapshot returns an error naming the next action when got differs from
// the stored snapshot.
func checkSnapshot(stored, got string) error {
	if stored == got {
		return nil
	}
	return fmt.Errorf("the ticket schema changed but the snapshot did not.\n"+
		"Add a new named step to the registry (migrations/steps.go), then update the snapshot "+
		"with `go test ./migrations -run TestSchemaSnapshot -update-schema-snapshot`.\n"+
		"Never rename or reuse a released step name.\n"+
		"Changed lines (- stored, + current):\n%s", lineDiff(stored, got))
}

// lineDiff lists the lines only stored (-) or only got (+) holds, by longest
// common subsequence. A group of changed struct fields follows its struct line.
func lineDiff(stored, got string) string {
	a, b := strings.SplitAfter(stored, "\n"), strings.SplitAfter(got, "\n")
	common := make([][]int, len(a)+1) // common[i][j] is that of a[i:] and b[j:]
	for i := range common {
		common[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				common[i][j] = common[i+1][j+1] + 1
			} else {
				common[i][j] = max(common[i+1][j], common[i][j+1])
			}
		}
	}
	var out strings.Builder
	var aStruct, bStruct, shown string // shown is the struct line of this group
	change := func(mark, line string, header *string) {
		switch {
		case strings.HasPrefix(line, "struct "):
			*header, shown = line, line
		case strings.HasPrefix(line, "  ") && shown != *header:
			shown = *header
			out.WriteString(" ")
			out.WriteString(shown)
		}
		out.WriteString(mark)
		out.WriteString(line)
	}
	for i, j := 0, 0; i < len(a) || j < len(b); {
		switch {
		case i < len(a) && j < len(b) && a[i] == b[j]:
			if strings.HasPrefix(a[i], "struct ") {
				aStruct, bStruct = a[i], a[i]
			}
			shown = ""
			i, j = i+1, j+1
		case j == len(b) || i < len(a) && common[i+1][j] >= common[i][j+1]:
			change("-", a[i], &aStruct)
			i++
		default:
			change("+", b[j], &bStruct)
			j++
		}
	}
	return out.String()
}

func TestSchemaSnapshot(t *testing.T) {
	got := schemaSnapshot()
	if *updateSnapshot {
		if err := os.WriteFile(snapshotPath, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	stored, err := os.ReadFile(snapshotPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := checkSnapshot(string(stored), got); err != nil {
		t.Error(err)
	}
}

func TestSchemaSnapshot_FailureNamesNextAction(t *testing.T) {
	const stored = "struct a.One\n  A int \n  B int \nstruct a.Two\n  C int \n  D int \nenum kind: x y\n"
	for _, tc := range []struct {
		name, got     string
		want, without []string
	}{
		{"enum", strings.Replace(stored, "x y", "x z", 1),
			[]string{"\n-enum kind: x y\n", "\n+enum kind: x z\n"}, []string{"A int", "struct a.Two"}},
		{"struct field", strings.Replace(stored, "D int", "D string", 1),
			[]string{"\n struct a.Two\n-  D int \n+  D string \n"}, []string{"C int", "struct a.One", "enum kind"}},
		{"added struct", stored + "struct a.Three\n  E int \n",
			[]string{"\n+struct a.Three\n+  E int \n"}, []string{"D int", " struct a.Three\n+"}},
	} {
		err := checkSnapshot(stored, tc.got)
		if err == nil {
			t.Fatalf("%s: a changed schema passed", tc.name)
		}
		for _, want := range append(tc.want, "new named step", "update the snapshot", "-update-schema-snapshot", "Never rename or reuse") {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: message lacks %q: %v", tc.name, want, err)
			}
		}
		for _, without := range tc.without {
			if strings.Contains(err.Error(), without) {
				t.Errorf("%s: message holds %q: %v", tc.name, without, err)
			}
		}
	}
}
