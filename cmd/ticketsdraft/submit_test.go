package ticketsdraft_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/cmd/ticketsflow"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/ticketspec"
)

const writersPlan = `tickets:
  - {slug: alpha, title: Alpha, window: 40000, writer: 1, entry_symbols: [runAlpha], test_files: [cmd/alpha_test.go]}
  - {slug: beta, title: Beta, window: 40000, writer: 1, blocked_by: [alpha], entry_symbols: [runBeta], test_files: [cmd/beta_test.go]}
  - {slug: gamma, title: Gamma, window: 40000, writer: 2, entry_symbols: [runGamma], test_files: [cmd/gamma_test.go]}
  - {slug: delta, title: Delta, window: 40000, writer: 2, entry_symbols: [AlphaFn], test_files: [cmd/alpha_test.go], blocked_by: [alpha]}
`

// designDraft drafts writersPlan for the Design mine:demo and returns its
// manifest, which gx places itself.
func designDraft(t *testing.T) (d ticketsflow.Deps, project, plan, manifest string) {
	t.Helper()
	d, project, publishManifest := draftSetupProject(t)
	draftFixture(t, d)
	onlyTools(t, false, "rg", "git")
	testutil.WriteFile(t, filepath.Join(project, "demo"), "ticket.md", "---\nkind: map\nstatus: open\ndesign_step: create-tickets\n---\n\n# Demo\n")
	plan = filepath.Join(filepath.Dir(publishManifest), "plan.yaml")
	if err := os.WriteFile(plan, []byte(writersPlan), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest = filepath.Join(project, "demo", "drafts", "manifest.yaml")
	if err := execute(t, []string{"tickets", "draft", "mine:demo-impl", "--plan", plan}, d); err != nil {
		t.Fatalf("draft: %v\n%s", err, publishOut(d))
	}
	return d, project, plan, manifest
}

// writeParts fills the two markers of a drafted body.
func writeParts(t *testing.T, manifest, slug, what, accept string) {
	t.Helper()
	path := filepath.Join(filepath.Dir(manifest), "draft-body-"+slug+".md")
	body := strings.Replace(readManifestFile(t, path), ticketspec.DraftMarker, what, 1)
	body = strings.Replace(body, ticketspec.DraftMarker, accept, 1)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// submit hands in slug and returns the command's own output and error.
func submit(t *testing.T, d ticketsflow.Deps, slug string, extra ...string) (string, error) {
	t.Helper()
	var buf bytes.Buffer
	d.Env.Stdout = &buf
	err := execute(t, append([]string{"tickets", "draft", "submit", "mine:demo-impl", slug}, extra...), d)
	return buf.String(), err
}

func progressOf(t *testing.T, manifest, slug string) ticketspec.TicketProgress {
	t.Helper()
	p, err := ticketspec.ReadProgress(manifest)
	if err != nil {
		t.Fatal(err)
	}
	row := p.Ticket(slug)
	if row == nil {
		t.Fatalf("progress has no %s: %+v", slug, p)
	}
	return *row
}

func TestDraft_DesignKeepsItsFilesInTheMapDraftsFolder(t *testing.T) {
	d, project, plan, manifest := designDraft(t)
	for _, name := range []string{"manifest.yaml", "manifest.progress.json", "draft-body-alpha.md"} {
		if _, err := os.Stat(filepath.Join(project, "demo", "drafts", name)); err != nil {
			t.Error(err)
		}
	}
	for slug, writer := range map[string]int{"alpha": 1, "gamma": 2} {
		if row := progressOf(t, manifest, slug); row.State != ticketspec.ProgressWaiting || row.Writer != writer {
			t.Errorf("%s = %+v", slug, row)
		}
	}
	err := execute(t, []string{"tickets", "draft", "mine:demo-impl", "--plan", plan, "--manifest", manifest}, d)
	if err == nil || !strings.Contains(err.Error(), "drop --manifest") {
		t.Errorf("a Design takes no --manifest: %v", err)
	}
	// The map's own address names the same Design.
	if err := execute(t, []string{"tickets", "draft", "mine:demo", "--plan", plan}, d); err != nil {
		t.Errorf("draft by the map address: %v", err)
	}
}

func TestDraft_NoDesignNeedsAManifest(t *testing.T) {
	d, plan, _ := draftSetup(t, draftPlan)
	err := execute(t, []string{"tickets", "draft", "mine:other-impl", "--plan", plan}, d)
	if err == nil || !strings.Contains(err.Error(), "--manifest") {
		t.Errorf("err = %v", err)
	}
}

func TestDraft_RefusesFourTicketsForOneWriter(t *testing.T) {
	d, _, plan, _ := designDraft(t)
	if err := os.WriteFile(plan, []byte(strings.ReplaceAll(writersPlan, "writer: 2", "writer: 1")), 0o644); err != nil {
		t.Fatal(err)
	}
	err := execute(t, []string{"tickets", "draft", "mine:demo-impl", "--plan", plan}, d)
	if err == nil || !strings.Contains(err.Error(), "writer 1 has 4 tickets") {
		t.Errorf("err = %v", err)
	}
}

func TestDraftSubmit_CountsAGoodBodyAsWritten(t *testing.T) {
	d, _, _, manifest := designDraft(t)
	writeParts(t, manifest, "alpha", "Build it.", "- [ ] `gx brief go-test -run '^TestAlpha$' ./cmd`")
	out, err := submit(t, d, "alpha")
	if err != nil || !strings.Contains(out, "alpha: written") {
		t.Fatalf("err=%v out:\n%s", err, out)
	}
	if row := progressOf(t, manifest, "alpha"); row.State != ticketspec.ProgressWritten || len(row.Problems) != 0 {
		t.Errorf("row = %+v", row)
	}
	// An unwritten sibling does not block a hand-in.
	if row := progressOf(t, manifest, "gamma"); row.State != ticketspec.ProgressWaiting {
		t.Errorf("gamma = %+v", row)
	}
}

func TestDraftSubmit_Refusals(t *testing.T) {
	for name, tc := range map[string]struct{ what, accept, want string }{
		"marker":      {"Build it.", ticketspec.DraftMarker, "<!-- TODO -->"},
		"empty":       {"Build it.", "", "## Acceptance criteria is empty"},
		"path":        {"Edit `cmd/nope.go`.", "- [ ] ok", "cmd/nope.go: no such file"},
		"gx command":  {"Run `gx tickets nosuch`.", "- [ ] ok", "no such command"},
		"run pattern": {"x", "- [ ] `gx brief go-test -run TestNope ./cmd`", "matches no Test function"},
		"package":     {"x", "- [ ] `gx brief go-test ./nope`", "`nope` in"},
		"flow":        {"Covers flow 999.", "- [ ] ok", "flow 999"},
		"banned":      {"x", "- [ ] `npx playwright test --list`", "banned command"},
		"unknown ref": {"After {{nosuch}}.", "- [ ] ok", "unknown slug {{nosuch}}"},
		"unordered":   {"Like {{beta}}.", "- [ ] ok", "does not block it"},
	} {
		t.Run(name, func(t *testing.T) {
			d, _, _, manifest := designDraft(t)
			cwd, _ := d.Getwd()
			testutil.WriteFile(t, cwd, "webui/e2e/CATALOG.md", "## 1. one\n")
			writeParts(t, manifest, "gamma", tc.what, tc.accept)
			out, err := submit(t, d, "gamma")
			if err == nil || !strings.Contains(out, "gamma: refused") || !strings.Contains(out, tc.want) {
				t.Fatalf("err=%v out:\n%s", err, out)
			}
			row := progressOf(t, manifest, "gamma")
			if row.State != ticketspec.ProgressRefused || !strings.Contains(strings.Join(row.Problems, "\n"), tc.want) {
				t.Errorf("row = %+v", row)
			}
		})
	}
}

func TestDraftSubmit_UnknownSlugFails(t *testing.T) {
	d, _, _, _ := designDraft(t)
	if _, err := submit(t, d, "nosuch"); err == nil || !strings.Contains(err.Error(), "not a drafted ticket") {
		t.Errorf("err = %v", err)
	}
}

func TestDraft_RerunKeepsDetailsAndChecksHandedInBodiesAgain(t *testing.T) {
	d, _, plan, manifest := designDraft(t)
	// beta names a test that its blocker alpha is still to say it creates.
	writeParts(t, manifest, "beta", "Build it.", "- [ ] `gx brief go-test -run '^TestLater$' ./cmd`")
	body := filepath.Join(filepath.Dir(manifest), "draft-body-beta.md")
	detailed := strings.Replace(readManifestFile(t, body), "\n## Where to look", "\n### Details\n\n- the seam of runBeta\n\n## Where to look", 1)
	if err := os.WriteFile(body, []byte(detailed), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := submit(t, d, "beta")
	if err != nil || !strings.Contains(out, "pending: ") {
		t.Fatalf("err=%v out:\n%s", err, out)
	}
	writeParts(t, manifest, "alpha", "Build alpha.", "- [ ] ok")

	err = execute(t, []string{"tickets", "draft", "mine:demo-impl", "--plan", plan}, d)
	if err == nil || !strings.Contains(publishOut(d), "beta: refused") {
		t.Fatalf("err=%v out:\n%s", err, publishOut(d))
	}
	if got := readManifestFile(t, body); !strings.Contains(got, "- the seam of runBeta") {
		t.Errorf("re-draft dropped the writer's details:\n%s", got)
	}
	if row := progressOf(t, manifest, "beta"); row.State != ticketspec.ProgressRefused {
		t.Errorf("beta = %+v", row)
	}
	if row := progressOf(t, manifest, "alpha"); row.State != ticketspec.ProgressWaiting {
		t.Errorf("alpha was never handed in: %+v", row)
	}
}

func TestDraft_SubmittedBodiesPublishFromTheDraftsFolder(t *testing.T) {
	d, project, _, manifest := designDraft(t)
	for _, slug := range []string{"alpha", "beta", "gamma", "delta"} {
		writeParts(t, manifest, slug, "Build "+slug+".", "- [ ] ok")
		if out, err := submit(t, d, slug); err != nil {
			t.Fatalf("%s: %v\n%s", slug, err, out)
		}
	}
	err := execute(t, []string{"tickets", "publish", "mine:demo-impl", "--manifest", manifest, "--allow-file-overlap"}, d)
	if err != nil {
		t.Fatalf("publish: %v\n%s", err, publishOut(d))
	}
	if _, err := os.Stat(filepath.Join(project, "demo-impl", "issues", "01-alpha.md")); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(manifest), "draft-body-alpha.md")); err != nil {
		t.Errorf("draft files stay after publishing: %v", err)
	}
}

func TestDraftSubmit_WithAManifest(t *testing.T) {
	d, plan, manifest := draftSetup(t, writersPlan)
	runDraftCmd(t, d, plan, manifest)
	writeParts(t, manifest, "gamma", "Build it.", "- [ ] ok")
	var buf bytes.Buffer
	d.Env.Stdout = &buf
	err := execute(t, []string{"tickets", "draft", "submit", "mine:demo-impl", "gamma", "--manifest", manifest}, d)
	if err != nil {
		t.Fatalf("%v\n%s", err, buf.String())
	}
	if row := progressOf(t, manifest, "gamma"); row.State != ticketspec.ProgressWritten || row.Writer != 2 {
		t.Errorf("row = %+v", row)
	}
}

func TestDraftSubmit_WaitsForTheProgressLock(t *testing.T) {
	d, _, _, manifest := designDraft(t)
	writeParts(t, manifest, "alpha", "Build it.", "- [ ] ok")
	unlock, err := ticketspec.LockProgress(manifest)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := submit(t, d, "alpha")
		done <- err
	}()
	select {
	case err := <-done:
		t.Errorf("submit finished under a held lock: %v", err)
		done <- err
	case <-time.After(300 * time.Millisecond):
	}
	unlock()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestDraftSubmit_ParallelHandInsKeepEveryRow(t *testing.T) {
	d, _, _, manifest := designDraft(t)
	slugs := []string{"alpha", "beta", "gamma", "delta"}
	for _, slug := range slugs {
		writeParts(t, manifest, slug, "Build it.", "- [ ] ok")
	}
	var wg sync.WaitGroup
	for _, slug := range slugs {
		wg.Go(func() {
			if out, err := submit(t, d, slug); err != nil {
				t.Errorf("%s: %v\n%s", slug, err, out)
			}
		})
	}
	wg.Wait()
	for _, slug := range slugs {
		if row := progressOf(t, manifest, slug); row.State != ticketspec.ProgressWritten {
			t.Errorf("%s = %+v", slug, row)
		}
	}
}
