package ticketsdraft

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// sizedPlan is a plan of n tickets, three per writer from 4 tickets up. The
// last ticket gets lastType when it is set.
func sizedPlan(n int, lastType string) string {
	var b strings.Builder
	b.WriteString("tickets:\n")
	for i := range n {
		fmt.Fprintf(&b, "  - slug: t%d\n    title: Thing %d\n    window: 40000\n", i, i)
		if n >= 4 {
			fmt.Fprintf(&b, "    writer: %d\n", i/3+1)
		}
		if i == n-1 && lastType != "" {
			fmt.Fprintf(&b, "    type: %s\n", lastType)
		}
	}
	return b.String()
}

const twoSlices = `slices:
  - title: One
    delivers: First.
    stories: ["1", "2"]
    tickets: [t0, t1]
  - title: Two
    delivers: Second.
    stories: ["3", "4"]
    tickets: [t2, t3]
`

const splitSpec = "# demo\n\n## User Stories\n\n1. a\n2. b\n3. c\n4. d\n"

// splitSetup is a Design with spec as its spec file, unless spec is empty.
func splitSetup(t *testing.T, plan, spec string) (d Deps, planPath, drafts string) {
	t.Helper()
	d, planPath, drafts = areaSetup(t, plan, "")
	if spec != "" {
		writeRepoFiles(t, d, map[string]string{"docs/specs/demo.md": spec})
	}
	return d, planPath, drafts
}

// slicesOf is a two-Slice list over the first n tickets of a sized plan, cut
// after the first cut tickets.
func slicesOf(cut, n int) string {
	slugs := make([]string, n)
	for i := range slugs {
		slugs[i] = fmt.Sprintf("t%d", i)
	}
	return strings.NewReplacer("[t0, t1]", "["+strings.Join(slugs[:cut], ", ")+"]",
		"[t2, t3]", "["+strings.Join(slugs[cut:], ", ")+"]").Replace(twoSlices)
}

func TestTicketsDraft_SplitRefusals(t *testing.T) {
	base := sizedPlan(4, "") + twoSlices
	with := func(old, new string) string { return strings.Replace(base, old, new, 1) }
	for _, tc := range []struct {
		name, plan, spec string
		want             []string
	}{
		{name: "big Slice", plan: sizedPlan(23, "") + slicesOf(22, 23), want: []string{`Slice 1 "One": 22 implement tickets, 51 code files`, "give its reason"}},
		{name: "blocked by a later Slice", plan: with("title: Thing 0\n", "title: Thing 0\n    blocked_by: [t2]\n"), want: []string{"t0 is blocked by t2, a ticket of a later Slice"}},
		{name: "every problem", plan: with(`["3", "4"]`, `["3", "1", "9"]`), want: []string{"story 4 is in no Slice", "story 1 is listed 2 times", "story 9 is not in the spec"}},
		{name: "no story", plan: with("    stories: [\"3\", \"4\"]\n", ""), want: []string{`Slice 2 "Two": list its stories, or set refactor: true`}},
		{name: "refactor with a story", plan: with("    stories: [\"3\"", "    refactor: true\n    stories: [\"3\""), want: []string{`Slice 2 "Two": a refactor Slice lists no story`}},
		{name: "ticket in no Slice", plan: with("[t2, t3]", "[t2]"), want: []string{"t3 is in no Slice"}},
		{name: "ticket in two", plan: with("[t2, t3]", "[t2, t3, t0]"), want: []string{"t0 is in 2 Slices"}},
		{name: "unknown slug", plan: with("[t2, t3]", "[t2, t3, zz]"), want: []string{`Slice 2 "Two": the plan has no ticket "zz"`}},
		{name: "no slug", plan: with("[t2, t3]", "[]"), want: []string{`Slice 2 "Two": names no ticket`}},
		{name: "blank title", plan: with("title: Two", `title: " "`), want: []string{"Slice 2: title is required"}},
		{name: "blank delivers", plan: with("delivers: Second.", `delivers: ""`), want: []string{`Slice 2 "Two": delivers is required`}},
		{name: "one Slice", plan: sizedPlan(2, "") + "slices:\n  - {title: One, delivers: D, stories: [1, 2, 3, 4], tickets: [t0, t1]}\n", want: []string{"at least 2 Slices"}},
		{name: "with no_split_reason", plan: "no_split_reason: one rename\n" + base, want: []string{"drop no_split_reason"}},
		{name: "letter story left out", plan: base, spec: strings.Replace(splitSpec, "3. c", "2a. e\n3. c", 1), want: []string{"story 2a is in no Slice"}},
		{name: "no spec", plan: base, spec: "-", want: []string{"docs/specs/demo.md"}},
		{name: "no User Stories", plan: base, spec: "# demo\n", want: []string{"docs/specs/demo.md has no ## User Stories section"}},
		{name: "same title twice", plan: with("title: Two", "title: One"), want: []string{`Slice 2 "One": Slice 1 has the same title`}},
		{name: "needs itself", plan: with("delivers: Second.", "delivers: Second.\n    needs: [Two]"), want: []string{`Slice 2 "Two": needs "Two", which is no earlier Slice`}},
		{name: "needs a later Slice", plan: with("delivers: First.", "delivers: First.\n    needs: [Two]"), want: []string{`Slice 1 "One": needs "Two", which is no earlier Slice`}},
		{name: "needs no Slice", plan: with("delivers: Second.", "delivers: Second.\n    needs: [Nope]"), want: []string{`Slice 2 "Two": needs "Nope", which is no earlier Slice`}},
		{name: "missing need", plan: with("title: Thing 2\n", "title: Thing 2\n    blocked_by: [t1]\n"), want: []string{`Slice 2 "Two" does not need Slice 1 "One", but its ticket t2 is blocked by t1`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spec := cmp.Or(tc.spec, splitSpec)
			if spec == "-" {
				spec = ""
			}
			d, plan, drafts := splitSetup(t, tc.plan, spec)
			out, err := designDraft(t, d, plan)
			for _, want := range tc.want {
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Errorf("want a refusal with %q, got %v\n%s", want, err, out)
				}
			}
			if _, err := os.Stat(drafts); !os.IsNotExist(err) {
				t.Errorf("drafts folder: want not-exist, got %v", err)
			}
		})
	}

	t.Run("no Design", func(t *testing.T) {
		d, plan, manifest := draftSetup(t, base)
		d.CommandTree = func() *cobra.Command { return &cobra.Command{Use: "gx"} }
		out, err := draftOut(t, d, plan, manifest)
		if err == nil || !strings.Contains(err.Error(), "only a Design's spec splits") {
			t.Errorf("err = %v\n%s", err, out)
		}
		if _, err := os.Stat(manifest); !os.IsNotExist(err) {
			t.Errorf("manifest: want not-exist, got %v", err)
		}
	})
}

func TestTicketsDraft_SplitManifest(t *testing.T) {
	d, plan, drafts := splitSetup(t, sizedPlan(30, "")+slicesOf(15, 30), splitSpec)
	manifest := filepath.Join(drafts, "manifest.yaml")
	draft := func(text string) (out, written string) {
		t.Helper()
		if err := os.WriteFile(plan, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := designDraft(t, d, plan)
		if err != nil {
			t.Fatalf("draft: %v\n%s", err, out)
		}
		return out, readFile(t, manifest)
	}

	out, m := draft(sizedPlan(30, "") + slicesOf(15, 30))
	for _, want := range []string{"slice 1: demo-impl-1: One: 15 tickets, 35 code files, 3900 changed lines\n", "slice 2: demo-impl-2: Two: 15 tickets, 35 code files, 3900 changed lines\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	for _, want := range []string{"slices:\n", "title: One", "delivers: Second.", "tickets:\n"} {
		if !strings.Contains(m, want) {
			t.Errorf("manifest lacks %q:\n%s", want, m)
		}
	}
	if one, two := strings.Count(m, "slice: 1\n"), strings.Count(m, "slice: 2\n"); one != 15 || two != 15 {
		t.Errorf("slice keys = %d and %d, want 15 each:\n%s", one, two, m)
	}
	if got := strings.Count(m, "needs: []\n"); got != 2 {
		t.Errorf("manifest holds %d empty needs lists, want 2:\n%s", got, m)
	}

	// A need named twice is recorded once.
	needy := strings.Replace(slicesOf(15, 30), "delivers: Second.", "delivers: Second.\n    needs: [One, One]", 1)
	out, m = draft(sizedPlan(30, "") + needy)
	for _, want := range []string{"3900 changed lines\n", "slice 2: demo-impl-2: Two: 15 tickets, 35 code files, 3900 changed lines, needs demo-impl-1\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	first, second, _ := strings.Cut(m, "title: Two")
	if !strings.Contains(first, "needs: []\n") {
		t.Errorf("first record lacks `needs: []`:\n%s", m)
	}
	record, _, _ := strings.Cut(second, "tickets:\n")
	if !strings.Contains(record, "needs:\n        - demo-impl-1\n") || strings.Count(record, "demo-impl-1") != 1 {
		t.Errorf("second record does not need demo-impl-1 once:\n%s", m)
	}

	const oneSlice = "slices:\n    - epic: demo-impl\ntickets:\n"
	if _, m = draft("no_split_reason: one rename\n" + sizedPlan(3, "")); !strings.HasPrefix(m, "no_split_reason: one rename\n"+oneSlice) {
		t.Errorf("manifest with a reason:\n%s", m)
	}
	if _, m = draft(sizedPlan(3, "")); !strings.HasPrefix(m, oneSlice) {
		t.Errorf("manifest of a plain plan:\n%s", m)
	}
	// A big Slice passes with a reason, and a bare ID is no Slice blocker.
	big := strings.Replace(sizedPlan(23, ""), "title: Thing 0\n", "title: Thing 0\n    blocked_by: [\"07\"]\n", 1)
	draft(big + strings.Replace(slicesOf(22, 23), "delivers: First.", "delivers: First.\n    reason: one rename", 1))
}

func TestTicketsDraft_RedraftKeepsOrDropsVerifyEntries(t *testing.T) {
	split := sizedPlan(4, "") + twoSlices
	d, plan, drafts := splitSetup(t, split, splitSpec+"\n## Verification\n\n1. a\n2. b\n3. c\n4. d\n")
	manifest := filepath.Join(drafts, "manifest.yaml")
	draftText(t, d, plan, split)
	verify := func() {
		t.Helper()
		for n, story := range []string{"1", "3"} {
			vplan := filepath.Join(t.TempDir(), "verify.yaml")
			if err := os.WriteFile(vplan, []byte("stories:\n  - story: "+story+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			args := []string{"tickets", "verify-plan", fmt.Sprintf("mine:demo-impl-%d", n+1), "--plan", vplan, "--manifest", manifest}
			if err := execute(t, args, d); err != nil {
				t.Fatalf("verify-plan: %v", err)
			}
		}
	}
	verify()

	draftText(t, d, plan, split)
	m := readFile(t, manifest)
	for _, want := range []string{"slug: verify-s1\n", "slug: verify-s2\n"} {
		if !strings.Contains(m, want) {
			t.Errorf("unchanged Slices: manifest lacks %q:\n%s", want, m)
		}
	}
	if one, two := strings.Count(m, "slice: 1\n"), strings.Count(m, "slice: 2\n"); one != 3 || two != 3 {
		t.Errorf("slice keys = %d and %d, want 3 each:\n%s", one, two, m)
	}

	moved := strings.NewReplacer(`["1", "2"]`, `["1"]`, `["3", "4"]`, `["3", "4", "2"]`).Replace(split)
	// Each change starts from a split that has verify entries for both Slices.
	for _, next := range []string{moved, sizedPlan(4, "")} {
		draftText(t, d, plan, split)
		verify()
		out := draftText(t, d, plan, next)
		for _, epic := range []string{"demo-impl-1", "demo-impl-2"} {
			if want := "Slice mine:" + epic + ", which the plan changed: run verify-plan again"; !strings.Contains(out, want) {
				t.Errorf("output lacks %q:\n%s", want, out)
			}
		}
		if m = readFile(t, manifest); strings.Contains(m, "verify") {
			t.Errorf("manifest keeps verify entries:\n%s", m)
		}
		if left, _ := filepath.Glob(filepath.Join(drafts, "verify-body-*")); len(left) > 0 {
			t.Errorf("body files left: %v", left)
		}
	}
}

func TestTicketsDraft_SplitSubmitsAndPublishes(t *testing.T) {
	spec := strings.Replace(splitSpec, "3. c", "2a. e\n3. c", 1)
	plan := sizedPlan(3, "") + strings.Replace(slicesOf(2, 3), `["1", "2"]`, `["1", "2", "2a"]`, 1)
	d, planPath, drafts := splitSetup(t, plan, spec)
	if out, err := designDraft(t, d, planPath); err != nil {
		t.Fatalf("draft: %v\n%s", err, out)
	}
	manifest := filepath.Join(drafts, "manifest.yaml")
	for _, slug := range []string{"t0", "t1", "t2"} {
		fillBody(t, manifest, slug)
		if err := execute(t, []string{"tickets", "draft", "submit", "mine:demo-impl", slug}, d); err != nil {
			t.Fatalf("submit %s: %v", slug, err)
		}
	}
	if err := execute(t, []string{"tickets", "publish", "mine:demo-impl", "--dry-run"}, d); err != nil {
		t.Fatalf("publish --dry-run: %v", err)
	}
}

func TestTicketsDraft_SizeEstimateAndLimit(t *testing.T) {
	for _, tc := range []struct {
		name     string
		plan     string
		noDesign bool
		refused  bool
		want     string
	}{
		{name: "3 tickets", plan: sizedPlan(3, ""), want: "estimate: 3 implement tickets, 7 code files, 780 changed lines\n"},
		{name: "21 tickets", plan: sizedPlan(21, ""), want: "estimate: 21 implement tickets, 49 code files, 5460 changed lines\n"},
		{name: "22 tickets", plan: sizedPlan(22, ""), refused: true},
		{name: "blank reason", plan: "no_split_reason: \"  \"\n" + sizedPlan(22, ""), refused: true},
		{name: "reason", plan: "no_split_reason: one rename\n" + sizedPlan(22, ""), want: "estimate: 22 implement tickets, 51 code files, 5720 changed lines\n"},
		{name: "other type does not count", plan: sizedPlan(22, "research"), want: "estimate: 21 implement tickets, 49 code files"},
		{name: "no Design", plan: sizedPlan(22, ""), noDesign: true, want: "estimate: 22 implement tickets, 51 code files"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, planPath, manifest := draftSetup(t, tc.plan)
			d.CommandTree = func() *cobra.Command { return &cobra.Command{Use: "gx"} }
			var out, drafts string
			var err error
			if tc.noDesign {
				out, err = draftOut(t, d, planPath, manifest)
			} else {
				drafts = designMap(t, d)
				out, err = designDraft(t, d, planPath)
			}
			if !tc.refused {
				if err != nil || !strings.Contains(out, tc.want) {
					t.Fatalf("want %q, got err %v\n%s", tc.want, err, out)
				}
				return
			}
			const want = "51 code files, 5720 changed lines, over the limit of 50 code files: split the plan into Slices, or give no_split_reason"
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("want a refusal with %q, got %v\n%s", want, err, out)
			}
			if _, err := os.Stat(drafts); !os.IsNotExist(err) {
				t.Errorf("drafts folder: want not-exist, got %v", err)
			}
		})
	}
}
