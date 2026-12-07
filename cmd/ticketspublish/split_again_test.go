package ticketspublish

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/tickets"
	designslices "github.com/elentok/gx/tickets/slices"
	"github.com/elentok/gx/tickets/ticketspec"
)

var splitAgain = []string{"tickets", "publish", "mine:e-impl"}

// wantSplitWritten checks that twoSlices is published once, listed and blocked.
func wantSplitWritten(t *testing.T, project string) {
	t.Helper()
	for epic, want := range map[string]string{"e-impl-1": "01-a.md", "e-impl-2": "01-b.md 02-c.md"} {
		if got := strings.Join(issueNames(t, project, epic), " "); got != want {
			t.Errorf("%s holds %q, want %q", epic, got, want)
		}
		for _, name := range strings.Fields(want) {
			if text := readIssue(t, project, epic, name); !strings.Contains(text, "status: open\n") {
				t.Errorf("%s/%s is not open:\n%s", epic, name, text)
			}
		}
	}
	var listed []string
	for _, e := range tickets.LoadEpicTicketMD(filepath.Join(project, "e")).Slices {
		listed = append(listed, e.Epic+" "+e.Title)
	}
	if got := strings.Join(listed, ", "); got != "e-impl-1 First, e-impl-2 Second" {
		t.Errorf("slices = %q", got)
	}
	if got := strings.Join(tickets.LoadEpicTicketMD(filepath.Join(project, "e-impl-2")).BlockedBy, " "); got != "e-impl-1" {
		t.Errorf("e-impl-2 blocked_by = %q", got)
	}
}

func TestPublishSplitAgainAfterStop(t *testing.T) {
	// Ticket writes: a draft, a open; b draft, c draft, b open, c open.
	for name, nth := range map[string]int{"between Slices": 3, "inside the second Slice": 4} {
		t.Run(name, func(t *testing.T) {
			body := "Change `cmd/x.go`."
			d, project := splitBodies(t, twoSlices, map[string]string{"a": body, "b": body, "c": body})
			cwd, _ := d.Getwd()
			if err := os.MkdirAll(filepath.Join(cwd, "cmd"), 0o755); err != nil {
				t.Fatal(err)
			}
			writeTicketFile(t, filepath.Join(cwd, "cmd", "x.go"), "package cmd\n")
			calls := 0
			stopped := d
			stopped.WriteFile = func(path string, data []byte, mode os.FileMode) error {
				if calls++; calls == nth {
					panic("killed")
				}
				return os.WriteFile(path, data, mode)
			}
			func() {
				defer func() {
					if r := recover(); r != "killed" {
						t.Fatalf("publish was not killed: %v\n%s", r, publishOut(d))
					}
				}()
				_ = execute(t, splitAgain, stopped)
			}()

			if err := execute(t, splitAgain, d); err != nil {
				t.Fatalf("publish again: %v\n%s", err, publishOut(d))
			}
			wantSplitWritten(t, project)

			d.WriteFile = func(path string, _ []byte, _ os.FileMode) error {
				t.Errorf("a run with nothing missing wrote %s", path)
				return nil
			}
			for _, extra := range [][]string{nil, {"--dry-run"}} {
				before := len(publishOut(d))
				if err := execute(t, append(splitAgain, extra...), d); err != nil {
					t.Fatalf("publish %v: %v\n%s", extra, err, publishOut(d))
				}
				out := publishOut(d)[before:]
				for _, want := range []string{"mine:e-impl-1/01", "mine:e-impl-2/01", "mine:e-impl-2/02"} {
					if !strings.Contains(out, want) {
						t.Errorf("publish %v lacks %s:\n%s", extra, want, out)
					}
				}
			}
		})
	}
}

func TestPublishSplitAgainBeforeTheListEntry(t *testing.T) {
	d, project := splitPublish(t, twoSlices)
	killIntoSlice(t, d, splitAgain)
	if err := designslices.Remove(filepath.Join(project, "e"), "e-impl-1"); err != nil {
		t.Fatal(err)
	}
	_, manifest := ticketspec.DesignDrafts(project, "e-impl")
	record, err := ticketspec.ReadPublished(manifest)
	if err != nil {
		t.Fatal(err)
	}
	record.SetEpic("mine:e-impl-1", &ticketspec.PublishedEpic{Epic: "mine:e-impl-1"})
	if err := ticketspec.WritePublished(manifest, record); err != nil {
		t.Fatal(err)
	}

	if err := execute(t, splitAgain, d); err != nil {
		t.Fatalf("publish again: %v\n%s", err, publishOut(d))
	}
	wantSplitWritten(t, project)
}

func TestPublishSplitAgainRefusesADeletedReference(t *testing.T) {
	for name, tc := range map[string]struct {
		deleted, slice string
		extra          []string
	}{
		"earlier Slice": {deleted: "e-impl-1/issues/01-a.md", slice: "2"},
		"later Slice":   {deleted: "e-impl-2/issues/01-b.md", slice: "1", extra: []string{"--allow-unordered-refs"}},
	} {
		t.Run(name, func(t *testing.T) {
			d, project := splitPublish(t, twoSlices)
			if err := execute(t, splitAgain, d); err != nil {
				t.Fatalf("publish: %v\n%s", err, publishOut(d))
			}
			if err := os.Remove(filepath.Join(project, tc.deleted)); err != nil {
				t.Fatal(err)
			}
			slug := strings.TrimSuffix(filepath.Base(tc.deleted)[3:], ".md")
			drafts := filepath.Join(project, "e", "drafts")
			writeTicketFile(t, filepath.Join(drafts, "d.md"), "# d\n\nAfter {{"+slug+"}}.\n"+shapeSections)
			writeManifest(t, drafts, twoSlices+"  - {slug: d, type: implement, body: d.md, slice: "+tc.slice+"}\n")

			err := execute(t, append(splitAgain, tc.extra...), d)
			if err == nil || !strings.Contains(err.Error(), "d: names "+slug+", whose ticket") {
				t.Fatalf("err = %v, want d and %s named\n%s", err, slug, publishOut(d))
			}
		})
	}
}
