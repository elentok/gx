package ticketsflow

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil"
)

func dirNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestWriteVerifyPartFiles_WriteErrorLeavesNothing(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteFile(t, dir, "keep.md", "mine")
	var drafts []verifyPartDraft
	for i := range 12 {
		drafts = append(drafts, verifyPartDraft{Slug: fmt.Sprintf("part-%d", i), Body: "body"})
	}
	// Its folder does not exist, so it passes the exists check and fails to write.
	bad := append(slices.Clone(drafts), verifyPartDraft{Slug: "missing/last", Body: "body"})
	var out bytes.Buffer

	if err := writeVerifyPartFiles(dir, bad, &out); err == nil {
		t.Fatal("err = nil, want the write error")
	}

	if got := dirNames(t, dir); !slices.Equal(got, []string{"keep.md"}) {
		t.Errorf("files = %v, want only keep.md", got)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "keep.md")); err != nil || string(got) != "mine" {
		t.Errorf("keep.md = %q, %v, want it intact", got, err)
	}
	if out.Len() != 0 {
		t.Errorf("output = %q, want none", out.String())
	}
	if err := writeVerifyPartFiles(dir, drafts, &out); err != nil {
		t.Errorf("rerun: %v", err)
	}
}

func TestWriteVerifyPartFiles_DuplicateSlug(t *testing.T) {
	dir := t.TempDir()
	drafts := []verifyPartDraft{{Slug: "twin", Body: "one"}, {Slug: "twin", Body: "two"}}

	err := writeVerifyPartFiles(dir, drafts, &bytes.Buffer{})

	if err == nil || !strings.Contains(err.Error(), "twin") {
		t.Errorf("err = %v, want a refusal naming the slug", err)
	}
	if got := dirNames(t, dir); len(got) != 0 {
		t.Errorf("files = %v, want none", got)
	}
}
