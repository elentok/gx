package ticketsdraft

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// draftCmd runs `gx tickets draft <args>` and returns its output.
func draftCmd(t *testing.T, d Deps, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	d.Env.Stdout, d.Env.Stderr = &out, &out
	err := execute(t, append([]string{"tickets", "draft"}, args...), d)
	return out.String(), err
}

// draftText writes text as the plan file and drafts the Design from it.
func draftText(t *testing.T, d Deps, planPath, text string) string {
	t.Helper()
	if err := os.WriteFile(planPath, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := designDraft(t, d, planPath)
	if err != nil {
		t.Fatalf("draft: %v\n%s", err, out)
	}
	return out
}

func confirmSplit(t *testing.T, d Deps) string {
	t.Helper()
	out, err := draftCmd(t, d, "confirm-split", "mine:demo-impl")
	if err != nil {
		t.Fatalf("confirm-split: %v\n%s", err, out)
	}
	return out
}

func cardLine(out string) string {
	for line := range strings.Lines(out) {
		if rest, ok := strings.CutPrefix(line, "split card: "); ok {
			return strings.TrimSpace(rest)
		}
	}
	return ""
}

// slicesPlan is a plan of n tickets cut into the given Slices, each written as
// the YAML of a flow mapping without its braces.
func slicesPlan(n int, slices ...string) string {
	plan := sizedPlan(n, "") + "slices:\n"
	for _, s := range slices {
		plan += "  - {" + s + "}\n"
	}
	return plan
}

func TestTicketsDraft_SplitCard(t *testing.T) {
	const (
		one = "title: One, delivers: D, stories: [1, 2], tickets: [t0, t1]"
		two = "title: Two, delivers: D, stories: [3, 4], tickets: [t2, t3]"
		ren = "title: Ren, delivers: D, refactor: true, tickets: [t0]"
		mov = "title: Mov, delivers: D, refactor: true, tickets: [t1]"
		all = "title: All, delivers: D, stories: [1, 2, 3, 4], tickets: [t2, t3]"
	)
	base := slicesPlan(4, one, two)
	with := func(old, new string) string { return strings.Replace(base, old, new, 1) }
	refactors := slicesPlan(4, ren, mov, all)
	big := sizedPlan(23, "") + strings.Replace(slicesOf(22, 23), "delivers: First.", "delivers: First.\n    reason: one rename", 1)
	small := sizedPlan(23, "") + slicesOf(2, 23)
	small = strings.Replace(small, "delivers: Second.", "delivers: Second.\n    reason: one rename", 1)

	for _, tc := range []struct {
		name, confirmed, changed, want string
	}{
		{name: "same plan", confirmed: base, changed: base, want: "not needed"},
		{name: "added a need", confirmed: base, changed: with("title: Two,", "title: Two, needs: [One],"), want: "needed"},
		{name: "removed a need", confirmed: with("title: Two,", "title: Two, needs: [One],"), changed: base, want: "needed"},
		{name: "same needs", confirmed: with("title: Two,", "title: Two, needs: [One],"), changed: with("title: Two,", "title: Two, needs: [One],"), want: "not needed"},
		{name: "ticket title", confirmed: base, changed: with("Thing 0", "Other"), want: "not needed"},
		{name: "added ticket", confirmed: base, changed: slicesPlan(5, one, strings.Replace(two, "t3]", "t3, t4]", 1)), want: "not needed"},
		{name: "removed ticket", confirmed: base, changed: slicesPlan(3, one, strings.Replace(two, ", t3]", "]", 1)), want: "not needed"},
		{name: "regrouped ticket", confirmed: base, changed: slicesPlan(4, strings.Replace(one, ", t1]", "]", 1), strings.Replace(two, "[t2", "[t1, t2", 1)), want: "not needed"},
		{name: "Slice title and delivers", confirmed: base, changed: with("title: One, delivers: D", "title: First, delivers: Other"), want: "not needed"},
		{name: "Slice reason", confirmed: base, changed: with("title: One,", "title: One, reason: why,"), want: "not needed"},
		{name: "moved story", confirmed: base, changed: slicesPlan(4, strings.Replace(one, "[1, 2]", "[1]", 1), strings.Replace(two, "[3, 4]", "[2, 3, 4]", 1)), want: "needed"},
		{name: "more Slices", confirmed: base, changed: slicesPlan(4, ren, strings.Replace(one, "[t0, t1]", "[t1]", 1), two), want: "needed"},
		{name: "swapped Slices", confirmed: base, changed: slicesPlan(4, strings.Replace(two, "[t2, t3]", "[t0, t1]", 1), strings.Replace(one, "[t0, t1]", "[t2, t3]", 1)), want: "needed"},
		{name: "moved refactor mark", confirmed: slicesPlan(4, strings.Replace(ren, "[t0]", "[t0, t1]", 1), all), changed: slicesPlan(4, strings.Replace(all, "[t2, t3]", "[t0, t1]", 1), strings.Replace(ren, "[t0]", "[t2, t3]", 1)), want: "needed"},
		{name: "swapped refactor titles", confirmed: refactors, changed: slicesPlan(4, strings.Replace(mov, "[t1]", "[t0]", 1), strings.Replace(ren, "[t0]", "[t1]", 1), all), want: "needed"},
		{name: "renamed refactor Slice", confirmed: refactors, changed: slicesPlan(4, strings.Replace(ren, "Ren", "New", 1), mov, all), want: "not needed"},
		{name: "newly over the limit", confirmed: small, changed: big, want: "needed"},
		{name: "already over the limit", confirmed: big, changed: strings.Replace(big, "Thing 0", "Other", 1), want: "not needed"},
		{name: "one Slice newly over", confirmed: sizedPlan(3, ""), changed: "no_split_reason: one rename\n" + sizedPlan(22, ""), want: "needed"},
		{name: "split to one Slice", confirmed: base, changed: sizedPlan(3, ""), want: "needed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, planPath, _ := splitSetup(t, tc.confirmed, splitSpec)
			draftText(t, d, planPath, tc.confirmed)
			confirmSplit(t, d)
			if got := cardLine(draftText(t, d, planPath, tc.changed)); got != tc.want {
				t.Errorf("split card = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestTicketsDraft_SplitCardUnconfirmed(t *testing.T) {
	for _, tc := range []struct{ name, plan, want string }{
		{name: "split", plan: sizedPlan(4, "") + twoSlices, want: "needed"},
		{name: "one Slice over the limit", plan: "no_split_reason: one rename\n" + sizedPlan(22, ""), want: "needed"},
		{name: "one Slice", plan: sizedPlan(3, ""), want: "not needed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, planPath, _ := splitSetup(t, tc.plan, splitSpec)
			if got := cardLine(draftText(t, d, planPath, tc.plan)); got != tc.want {
				t.Errorf("split card = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestTicketsDraft_ConfirmSplitKeepsTheRecordOverRedrafts(t *testing.T) {
	plan := sizedPlan(4, "") + twoSlices
	d, planPath, _ := splitSetup(t, plan, splitSpec)
	draftText(t, d, planPath, plan)
	const want = "slice 1: One: stories 1, 2\nslice 2: Two: stories 3, 4\n"
	if out := confirmSplit(t, d); !strings.Contains(out, want) {
		t.Errorf("confirm-split output lacks %q:\n%s", want, out)
	}
	draftText(t, d, planPath, plan)
	if got := cardLine(draftText(t, d, planPath, plan)); got != "not needed" {
		t.Errorf("split card after two drafts = %q", got)
	}
}

func TestTicketsDraft_ConfirmSplitRefusals(t *testing.T) {
	t.Run("no draft manifest", func(t *testing.T) {
		d, _, drafts := splitSetup(t, sizedPlan(3, ""), "")
		out, err := draftCmd(t, d, "confirm-split", "mine:demo-impl")
		if err == nil || !strings.Contains(err.Error(), "no draft manifest") {
			t.Errorf("err = %v\n%s", err, out)
		}
		if _, err := os.Stat(drafts); !os.IsNotExist(err) {
			t.Errorf("drafts folder: want not-exist, got %v", err)
		}
	})
	t.Run("no Design", func(t *testing.T) {
		d, _, _ := draftSetup(t, sizedPlan(3, ""))
		out, err := draftCmd(t, d, "confirm-split", "mine:demo-impl")
		if err == nil || !strings.Contains(err.Error(), "belongs to no Design: there is no split") {
			t.Errorf("err = %v\n%s", err, out)
		}
	})
}

// The Agent confirms a split alone, so the help claims nothing about a Person.
func TestTicketsDraft_ConfirmSplitHelp(t *testing.T) {
	d, _, _ := draftSetup(t, sizedPlan(3, ""))
	out, err := draftCmd(t, d, "confirm-split", "--help")
	if err != nil {
		t.Fatalf("help: %v\n%s", err, out)
	}
	if strings.Contains(out, "Person") {
		t.Errorf("help claims a Person confirmed:\n%s", out)
	}
}

func TestTicketsDraft_KeepsThePlanCopy(t *testing.T) {
	plan := "# kept as written\n" + sizedPlan(3, "")
	d, planPath, drafts := splitSetup(t, plan, "")
	copyPath := filepath.Join(drafts, "draft-plan.yaml")
	line := "plan: " + copyPath + "\n"
	if out := draftText(t, d, planPath, plan); !strings.Contains(out, line) {
		t.Errorf("draft output lacks %q:\n%s", line, out)
	}
	if got := readFile(t, copyPath); got != plan {
		t.Errorf("copy = %q, want %q", got, plan)
	}
	if out, err := draftCmd(t, d, "resume", "mine:demo-impl"); err != nil || !strings.Contains(out, line) {
		t.Errorf("resume lacks %q: %v\n%s", line, err, out)
	}

	if err := os.Remove(planPath); err != nil {
		t.Fatal(err)
	}
	if out, err := designDraft(t, d, copyPath); err != nil {
		t.Fatalf("draft from the copy: %v\n%s", err, out)
	}

	if err := os.WriteFile(planPath, []byte(sizedPlan(22, "")), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := designDraft(t, d, planPath); err == nil {
		t.Fatalf("an over-limit plan was drafted:\n%s", out)
	}
	if got := readFile(t, copyPath); got != plan {
		t.Errorf("a refused draft changed the copy: %q", got)
	}

	if err := os.Remove(copyPath); err != nil {
		t.Fatal(err)
	}
	if out, err := draftCmd(t, d, "resume", "mine:demo-impl"); err != nil || strings.Contains(out, "\nplan: ") {
		t.Errorf("resume with no copy: %v\n%s", err, out)
	}
}
