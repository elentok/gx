package schema

import (
	"slices"
	"testing"
)

const storyTable = `Intro | not a row.

| story | verdict |
| ----- | :-----: |
|   34  | pass |
| Mock   board  375 | fail |
|  | no id |

` + "```text\n| 99 | in a fence |\n### not a heading\n```" + `

| 35 | unchecked |

### Summary

| 40 | summary only |
`

func TestTableRowIDs(t *testing.T) {
	t.Parallel()
	want := []string{"34", "Mock board 375", "35"}
	if got := TableRowIDs(storyTable); !slices.Equal(got, want) {
		t.Errorf("TableRowIDs = %q, want %q", got, want)
	}
}

func TestTableWithoutSummary(t *testing.T) {
	t.Parallel()
	got := TableWithoutSummary("| story |\n| --- |\n| 1 |\n\n### Summary\n\nran it\n\n### More\n")
	if want := "| story |\n| --- |\n| 1 |"; got != want {
		t.Errorf("TableWithoutSummary = %q, want %q", got, want)
	}
	fenced := "```\n### kept\n```"
	if got := TableWithoutSummary(fenced); got != fenced {
		t.Errorf("fenced heading cut the table: %q", got)
	}
}

func TestMissingTableRows(t *testing.T) {
	t.Parallel()
	old := "| story | verdict |\n| --- | --- |\n| 1 | fail |\n| 2 | pass |\n| 3 | pass |"
	updated := "| id | result |\n| --- | --- |\n| 1 | pass |\n| 4 | new |\n\n### Summary\n\n| 2 | moved |"
	want := []string{"2", "3"}
	if got := MissingTableRows(old, updated); !slices.Equal(got, want) {
		t.Errorf("MissingTableRows = %q, want %q", got, want)
	}
}
