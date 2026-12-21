package ticketspec

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestWriterParts_TableRoundTripsThroughRender(t *testing.T) {
	for section, p := range writerPartTable {
		t.Run(section, func(t *testing.T) {
			var parts WriterParts
			*p.field(&parts) = "written text"
			body := RenderDraftBody(DraftTicket{Title: "T", MockStates: []string{"state"}}, "", parts)
			if got := ParseWriterParts(body); got != parts {
				t.Errorf("ParseWriterParts = %+v, want %+v", got, parts)
			}
		})
	}
}

func TestWriterParts_MarkerIsUnwritten(t *testing.T) {
	body := RenderDraftBody(DraftTicket{Title: "T", MockStates: []string{"state"}}, "", WriterParts{})
	if got := ParseWriterParts(body); got != (WriterParts{}) {
		t.Errorf("ParseWriterParts = %+v, want empty", got)
	}
}

func TestParseWriterFileParts_NoHeadingIsWholeSection(t *testing.T) {
	file := "## What to build\n\nx\n\n## Test seams\n\n- Seam 1: a\n\n## Where to look\n\n- Start at b.\n\n## Acceptance criteria\n\n- [ ] ok\n"
	parts := ParseWriterFileParts(file)
	if parts.SeamDetails != "- Seam 1: a" || parts.LookDetails != "- Start at b." {
		t.Fatalf("ParseWriterFileParts = %+v", parts)
	}
	body := RenderDraftBody(DraftTicket{Title: "T"}, "", parts)
	for _, want := range []string{"### Details\n\n- Seam 1: a", "### Details\n\n- Start at b."} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %q:\n%s", want, body)
		}
	}
}

func TestLoadWriterFile(t *testing.T) {
	manifest := filepath.Join(t.TempDir(), "draft.yaml")

	missing, err := LoadWriterFile(manifest, "a")
	if err != nil || missing.Exists {
		t.Fatalf("missing file: Exists=%v err=%v", missing.Exists, err)
	}
	if d := missing.Dropped(true); len(d) != 0 {
		t.Errorf("missing file dropped %q", d)
	}

	path := filepath.Join(filepath.Dir(manifest), PartsFileName("a"))
	if err := os.WriteFile(path, []byte("## What to build\n\nx\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := LoadWriterFile(manifest, "a")
	want := WriterFile{Path: path, Content: "## What to build\n\nx\n", Exists: true}
	if err != nil || got != want {
		t.Errorf("got %+v err=%v, want %+v", got, err, want)
	}
}

func TestWriterFile_Dropped(t *testing.T) {
	cases := map[string]struct {
		content    string
		mockStates bool
		want       []string
	}{
		"before first part": {"stray\n\n## What to build\n\nx\n", false,
			[]string{"writer file: `stray` stands before the first writer part"}},
		"unknown section": {"## Notes\n\nx\n", false,
			[]string{"writer file: `## Notes` is not a writer part"}},
		"repeated section": {"## What to build\n\nx\n\n## What to build\n\ny\n", false,
			[]string{"writer file: the second `## What to build` is not read"}},
		"outside details": {"## Test seams\n\nloose\n\n### Details\n\nok\n", false,
			[]string{"writer file: `loose` in `## Test seams` is not under `### Details`; move it under the heading, or delete the heading to use the whole section"}},
		"outside styling facts": {"## Mock check\n\nloose\n\n### Styling facts\n\nok\n", true,
			[]string{"writer file: `loose` in `## Mock check` is not under `### Styling facts`; move it under the heading, or delete the heading to use the whole section"}},
		"mock check without states": {"## Mock check\n\nx\n", false,
			[]string{"writer file: `## Mock check`: the ticket has no mock states"}},
		"seams without heading":   {"## Test seams\n\n- Seam 1: x\n", false, nil},
		"look without heading":    {"## Where to look\n\nnone — docs only\n", false, nil},
		"styling without heading": {"## Mock check\n\n- grey\n", true, nil},
		"clean":                   {"## What to build\n\nx\n\n## Test seams\n\n### Details\n\ny\n", false, nil},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := WriterFile{Content: c.content, Exists: true}.Dropped(c.mockStates)
			if !slices.Equal(got, c.want) {
				t.Errorf("Dropped = %q, want %q", got, c.want)
			}
		})
	}
}
