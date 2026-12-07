package ticketspec

import (
	"os"
	"strings"
	"testing"
)

const splitManifest = `slices:
    - title: One
      delivers: First.
      stories: ["1"]
    - title: Two
      delivers: Second.
      refactor: true
tickets:
    - slug: alpha
      type: implement
      slice: 1
      body: draft-body-alpha.md
    - slug: beta
      type: implement
      blocked_by: [alpha]
      slice: 2
      body: draft-body-beta.md
`

func TestManifest_MappingForm(t *testing.T) {
	bodies := map[string]string{"draft-body-alpha.md": "a", "draft-body-beta.md": "b", "verify-body-verify.md": "v"}
	load := func(t *testing.T, text string) *Manifest {
		t.Helper()
		m, err := ParseManifest(writeManifest(t, text, bodies), nil)
		if err != nil {
			t.Fatalf("parse: %v\n%s", err, text)
		}
		return m
	}
	check := func(t *testing.T, text, slugs string) {
		t.Helper()
		m := load(t, text)
		if got := slugsOf(m); got != strings.ReplaceAll(slugs, " ", ",") || len(m.Slices) != 2 || m.Slices[1].Title != "Two" {
			t.Errorf("slugs %q want %q, slices %+v\n%s", got, slugs, m.Slices, text)
		}
	}

	t.Run("read", func(t *testing.T) {
		check(t, splitManifest, "alpha beta")
		entries, err := LoadEntries(writeManifest(t, splitManifest, nil))
		if err != nil || len(entries) != 2 || entries[1].Slice != 2 {
			t.Errorf("entries %+v, err %v", entries, err)
		}
	})
	t.Run("slice out of range", func(t *testing.T) {
		_, err := LoadEntries(writeManifest(t, strings.Replace(splitManifest, "slice: 2", "slice: 3", 1), nil))
		if err == nil || !strings.Contains(err.Error(), "beta: slice 3") {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("append verify rows", func(t *testing.T) {
		out, err := AppendManifest([]byte(splitManifest), []VerifyTicket{{VerifyEntry: VerifyEntry{Slug: "verify", Type: "verify"}}})
		if err != nil {
			t.Fatal(err)
		}
		check(t, string(out), "alpha beta verify")
	})
	t.Run("append draft rows", func(t *testing.T) {
		old, err := AppendManifest([]byte(splitManifest), []VerifyTicket{{VerifyEntry: VerifyEntry{Slug: "verify", Type: "verify", Slice: 1}}})
		if err != nil {
			t.Fatal(err)
		}
		split := load(t, splitManifest).ManifestSplit
		out, removed, _, err := AppendDraftManifest(old, split, []ManifestRow{{Slug: "alpha", Type: "implement", Slice: 1, Body: "draft-body-alpha.md"}})
		if err != nil || len(removed) != 1 {
			t.Fatalf("removed %v, err %v", removed, err)
		}
		check(t, string(out), "verify alpha")
	})
	t.Run("drop entries", func(t *testing.T) {
		for _, tc := range []struct{ drop, want string }{{"alpha", "beta"}, {"", ""}} {
			path := writeManifest(t, splitManifest, nil)
			if _, err := DropEntries(path, func(e ManifestEntry) bool { return tc.drop == "" || e.Slug == tc.drop }); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			check(t, string(data), tc.want)
		}
	})
}
