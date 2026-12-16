package ticketspublish

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/elentok/gx/tickets/ticketspec"
)

func promoteFixture(t *testing.T, fromA, fromB string) (d Deps, project, manifest string) {
	t.Helper()
	return groupFixture(t, groupEntry{slug: "a", from: fromA}, groupEntry{slug: "b", from: fromB})
}

// archivedByTitle finds the archived follow-up titled "# Follow-up <id>". The
// archive shares the follow-ups number space, so its file names differ from
// the open ones.
func archivedByTitle(t *testing.T, project, id string) string {
	t.Helper()
	for _, name := range issueNames(t, project, "follow-ups-archived") {
		if raw := archivedFollowUp(t, project, name); strings.Contains(raw, "# Follow-up "+id+"\n") {
			return raw
		}
	}
	t.Fatalf("no archived follow-up %s", id)
	return ""
}

func archivedFollowUp(t *testing.T, project, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(project, "follow-ups-archived", "issues", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestPublishFromStringAndListArchivesAsPromoted(t *testing.T) {
	d, project, manifest := promoteFixture(t, "follow-ups/01", "[follow-ups/02, mine:follow-ups/03]")
	mustPublish(t, d, manifest)
	for id, want := range map[string]string{"01": "mine:e/01", "02": "mine:e/02", "03": "mine:e/02"} {
		name := "follow-up " + id
		raw := archivedByTitle(t, project, id)
		for _, w := range []string{"reason: promoted", "note: promoted to " + want} {
			if !strings.Contains(raw, w) {
				t.Errorf("%s missing %q:\n%s", name, w, raw)
			}
		}
	}
	if raw, _ := os.ReadFile(filepath.Join(project, "e", "issues", "01-a.md")); !strings.Contains(string(raw), "original_address: mine:follow-ups/01") {
		t.Errorf("a's original_address:\n%s", raw)
	}
	raw, _ := os.ReadFile(filepath.Join(project, "e", "issues", "02-b.md"))
	if !strings.Contains(string(raw), "mine:follow-ups/02") || !strings.Contains(string(raw), "mine:follow-ups/03") {
		t.Errorf("b's original_address list:\n%s", raw)
	}
}

func TestPublishInvalidFromWritesNothing(t *testing.T) {
	for name, from := range map[string]string{
		"archived":      "follow-ups-archived/01",
		"other project": "theirs:follow-ups/01",
		"missing":       "follow-ups/09",
	} {
		t.Run(name, func(t *testing.T) {
			d, project, manifest := promoteFixture(t, "follow-ups/01", from)
			if err := execute(t, []string{"tickets", "publish", "mine:e", "--manifest", manifest}, d); err == nil {
				t.Fatal("want an error")
			}
			if names := issueNames(t, project, "e"); len(names) != 0 {
				t.Errorf("wrote %v", names)
			}
			if got := issueNames(t, project, "follow-ups"); len(got) != 3 {
				t.Errorf("follow-ups = %v, want all 3 still there", got)
			}
		})
	}
}

func TestPublishArchiveFailureNamesFollowUpAndKeepsTickets(t *testing.T) {
	d, project, manifest := promoteFixture(t, "follow-ups/01", "")
	d.CloseFollowUp = func(addr, reason, note string, w io.Writer) error { return errors.New("boom") }
	err := execute(t, []string{"tickets", "publish", "mine:e", "--manifest", manifest}, d)
	if err == nil || !strings.Contains(err.Error(), "mine:follow-ups/01") {
		t.Fatalf("err = %v, want one naming mine:follow-ups/01", err)
	}
	if got := strings.Join(issueNames(t, project, "e"), " "); got != "01-a.md 02-b.md" {
		t.Errorf("issues = %s, want the tickets kept", got)
	}
}

func TestPublishWithoutPromotionsClosesNoFollowUps(t *testing.T) {
	d, _, manifest := setupPublish(t)
	d.CloseFollowUp = func(addr, reason, note string, w io.Writer) error {
		t.Errorf("CloseFollowUp called for %s", addr)
		return nil
	}
	mustPublish(t, d, manifest)
}

func TestPublishTicketsReturnsArchiveStepOnlyForRealRun(t *testing.T) {
	var closed []string
	run := func(dryRun bool) func() error {
		d, _, manifest := promoteFixture(t, "follow-ups/01", "")
		d.CloseFollowUp = func(addr, reason, note string, w io.Writer) error {
			closed = append(closed, addr)
			return nil
		}
		archive, err := d.publishTickets("mine:e", manifest, publishOptions{DryRun: dryRun}, io.Discard)
		if err != nil {
			t.Fatalf("publishTickets(dryRun=%v): %v", dryRun, err)
		}
		return archive
	}
	if run(true) != nil {
		t.Error("dry run returned an archive function")
	}
	archive := run(false)
	if archive == nil {
		t.Fatal("real run returned no archive function")
	}
	if len(closed) != 0 {
		t.Fatalf("closed %v before archive ran", closed)
	}
	if err := archive(); err != nil {
		t.Fatal(err)
	}
	if len(closed) != 1 || closed[0] != "mine:follow-ups/01" {
		t.Errorf("closed = %v, want [mine:follow-ups/01]", closed)
	}
}

func TestPublishSecondRunSameDayJoinsExistingEpic(t *testing.T) {
	d, project, manifest := promoteFixture(t, "follow-ups/01", "follow-ups/02")
	epic := "mine:follow-ups-2026-11-12"
	if err := execute(t, []string{"tickets", "publish", epic, "--manifest", manifest}, d); err != nil {
		t.Fatal(err)
	}
	second := entriesManifest(t, []groupEntry{{slug: "c", from: "follow-ups/03"}})
	if err := execute(t, []string{"tickets", "publish", epic, "--manifest", second}, d); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(issueNames(t, project, "follow-ups-2026-11-12"), " "); got != "01-a.md 02-b.md 03-c.md" {
		t.Errorf("issues = %s", got)
	}
}

// blockedByRE matches the blocked_by frontmatter key and its list items.
var blockedByRE = regexp.MustCompile(`(?m)^blocked_by:.*(\n\s*- .*)*`)

// groupEntry is one manifest ticket of groupFixture.
type groupEntry struct{ slug, window, blockedBy, from string }

// groupCriteria is an Acceptance criteria section with one group per address
// of a manifest `from:` value ("a" or "[a, b]").
func groupCriteria(from string) string {
	var b strings.Builder
	b.WriteString("\n## Acceptance criteria\n")
	for addr := range strings.SplitSeq(strings.Trim(from, "[]"), ",") {
		if addr = strings.TrimSpace(addr); addr != "" {
			fmt.Fprintf(&b, "\n### From %s\n\n- [ ] done\n", addr)
		}
	}
	return b.String()
}

// groupFixture is open follow-ups 01..03 and a manifest of implement tickets.
func groupFixture(t *testing.T, entries ...groupEntry) (d Deps, project, manifest string) {
	t.Helper()
	d, project, _ = setupPublish(t)
	seedFollowUps(t, project)
	return d, project, entriesManifest(t, entries)
}

// seedFollowUps adds open follow-ups 01..03 to the project.
func seedFollowUps(t *testing.T, project string) {
	t.Helper()
	for _, id := range []string{"01", "02", "03"} {
		writeEpicTicket(t, project, "follow-ups", id+"-f.md",
			"---\nid: \""+id+"\"\nstatus: open\ntype: research\ncategory: bug\n---\n\n# Follow-up "+id+"\n")
	}
}

// entriesManifest writes a manifest of implement tickets, one per entry.
func entriesManifest(t *testing.T, entries []groupEntry) string {
	t.Helper()
	dir := t.TempDir()
	var m strings.Builder
	for _, e := range entries {
		writeTicketFile(t, filepath.Join(dir, e.slug+".md"), "# "+e.slug+"\n"+shapeSections+groupCriteria(e.from))
		fmt.Fprintf(&m, "- slug: %s\n  type: implement\n  body: %s.md\n", e.slug, e.slug)
		if e.from != "" {
			fmt.Fprintf(&m, "  from: %s\n", e.from)
		}
		if e.window != "" {
			fmt.Fprintf(&m, "  expected_context_window: %s\n", e.window)
		}
		if e.blockedBy != "" {
			fmt.Fprintf(&m, "  blocked_by: %s\n", e.blockedBy)
		}
	}
	return writeManifest(t, dir, m.String())
}

func TestPublishGroupOpensOneTicketWithUnionBlockedBy(t *testing.T) {
	// Members 01 and 02 chain behind two different tickets; the group ticket
	// carries both edges.
	d, project, manifest := groupFixture(t,
		groupEntry{"dep1", "", "", "follow-ups/03"},
		groupEntry{"dep2", "", "", ""},
		groupEntry{"g", "20000", "[dep1, dep2]", "[follow-ups/01, follow-ups/02]"},
	)
	mustPublish(t, d, manifest)
	if got := strings.Join(issueNames(t, project, "e"), " "); got != "01-dep1.md 02-dep2.md 03-g.md" {
		t.Fatalf("issues = %s, want one ticket for the group", got)
	}
	raw, _ := os.ReadFile(filepath.Join(project, "e", "issues", "03-g.md"))
	if !strings.Contains(string(raw), "mine:follow-ups/02") {
		t.Errorf("group ticket lacks its members:\n%s", raw)
	}
	if edges := string(blockedByRE.Find(raw)); !strings.Contains(edges, "01") || !strings.Contains(edges, "02") {
		t.Errorf("group ticket blocked_by is not the union of 01 and 02:\n%s", raw)
	}
	// Archiving renumbers, so find each follow-up by its title.
	want := map[string]string{"# Follow-up 01": "mine:e/03", "# Follow-up 02": "mine:e/03", "# Follow-up 03": "mine:e/01"}
	for _, name := range issueNames(t, project, "follow-ups-archived") {
		raw := archivedFollowUp(t, project, name)
		for title, addr := range want {
			if strings.Contains(raw, title) {
				if !strings.Contains(raw, "note: promoted to "+addr) {
					t.Errorf("%s want note promoted to %s:\n%s", title, addr, raw)
				}
				delete(want, title)
			}
		}
	}
	if len(want) != 0 {
		t.Errorf("follow-ups not archived: %v", want)
	}
}

func TestPublishGroupMissingCriteriaGroupIsRefused(t *testing.T) {
	d, project, manifest := groupFixture(t,
		groupEntry{"g", "", "", "[follow-ups/01, follow-ups/02]"},
		groupEntry{"single", "", "", "follow-ups/03"},
	)
	// The group body drops follow-ups/02's group; the single entry keeps a plain body.
	dir := filepath.Dir(manifest)
	writeTicketFile(t, filepath.Join(dir, "g.md"), "# g\n"+shapeSections+groupCriteria("follow-ups/01"))
	writeTicketFile(t, filepath.Join(dir, "single.md"), "# single\n"+shapeSections)
	err := execute(t, []string{"tickets", "publish", "mine:e", "--manifest", manifest}, d)
	if err == nil || !strings.Contains(err.Error(), "g:") || !strings.Contains(err.Error(), "follow-ups/02") {
		t.Fatalf("err = %v, want a refusal naming g and follow-ups/02", err)
	}
	if strings.Contains(err.Error(), "single") {
		t.Errorf("single-from entry was refused: %v", err)
	}
	if names := issueNames(t, project, "e"); len(names) != 0 {
		t.Errorf("wrote %v", names)
	}
}

func TestPublishGroupSplitChainsAndOverCapIsRefused(t *testing.T) {
	t.Run("split halves chain by blocked_by", func(t *testing.T) {
		d, project, manifest := groupFixture(t,
			groupEntry{"g1", "30000", "", "[follow-ups/01, follow-ups/02]"},
			groupEntry{"g2", "30000", "[g1]", "follow-ups/03"},
		)
		mustPublish(t, d, manifest)
		raw, _ := os.ReadFile(filepath.Join(project, "e", "issues", "02-g2.md"))
		if !strings.Contains(string(blockedByRE.Find(raw)), "01") {
			t.Errorf("g2 does not wait on g1:\n%s", raw)
		}
	})
	t.Run("group past the cap writes nothing", func(t *testing.T) {
		d, project, manifest := groupFixture(t,
			groupEntry{"g", fmt.Sprint(ticketspec.SplitLimitTokens + 1), "", "[follow-ups/01, follow-ups/02]"},
		)
		err := execute(t, []string{"tickets", "publish", "mine:e", "--manifest", manifest}, d)
		if err == nil || !strings.Contains(err.Error(), "split limit") {
			t.Fatalf("err = %v, want a split-limit refusal", err)
		}
		if names := issueNames(t, project, "e"); len(names) != 0 {
			t.Errorf("wrote %v", names)
		}
		if got := issueNames(t, project, "follow-ups"); len(got) != 3 {
			t.Errorf("follow-ups = %v, want all 3 still there", got)
		}
	})
}
