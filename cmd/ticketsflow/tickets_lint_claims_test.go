package ticketsflow

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/ticketspec/flowcatalog"
)

type lintFixture struct {
	t       *testing.T
	repo    string
	issues  string
	epicDir string
}

func newLintFixture(t *testing.T) *lintFixture {
	t.Helper()
	repo, project := setupShowProject(t)
	epicDir := filepath.Join(project, "epic")
	issues := filepath.Join(epicDir, "issues")
	if err := os.Remove(filepath.Join(issues, "06-hello.md")); err != nil {
		t.Fatal(err)
	}
	return &lintFixture{t: t, repo: repo, issues: issues, epicDir: epicDir}
}

// ticket writes a ticket; blockedBy is "" or a YAML list such as `["01"]`.
func (f *lintFixture) ticket(id, typ, blockedBy, body string) {
	f.t.Helper()
	fm := fmt.Sprintf("---\nid: %q\nstatus: open\ntype: %s\n", id, typ)
	if blockedBy != "" {
		fm += "blocked_by: " + blockedBy + "\n"
	}
	testutil.WriteFile(f.t, f.issues, id+"-t.md", fm+"---\n\n# T\n\n"+body)
}

func (f *lintFixture) file(rel, content string) {
	f.t.Helper()
	testutil.WriteFile(f.t, f.repo, rel, content)
}

// lint runs lint-claims and returns its output and exit code.
func (f *lintFixture) lint(extra ...string) (string, int) {
	f.t.Helper()
	out, err := runIn(f.t, f.repo, append([]string{"tickets", "lint-claims", "mine:epic"}, extra...)...)
	var ee *cmdbase.ExitError
	switch {
	case err == nil:
		return out, 0
	case errors.As(err, &ee):
		return out, ee.Code
	}
	f.t.Fatalf("lint-claims: %v", err)
	return "", -1
}

func wantLines(t *testing.T, out string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(out, w) {
			t.Errorf("output lacks %q:\n%s", w, out)
		}
	}
}

func wantNoLines(t *testing.T, out string, bad ...string) {
	t.Helper()
	for _, b := range bad {
		if strings.Contains(out, b) {
			t.Errorf("output has %q:\n%s", b, out)
		}
	}
}

func TestLintClaims_CommandsPathsPatternsFlows(t *testing.T) {
	f := newLintFixture(t)
	f.file("webui/e2e/CATALOG.md", "# Catalog\n\n- **5. Five.**\n- **`a.e2e.ts` 7. Seven.**\n")
	f.file("server/a_test.go", "package server\n\nfunc TestPublish(t *testing.T) {}\n")
	f.file("skills/SKILL.md", "# skill\n")
	f.ticket("01", "implement", "", "## Test seams\n\n"+
		"`gx tickets nosuch` and `gx tickets add --nosuch`.\n"+
		"`docs/nowhere.md`, `-run 'TestNoSuch'`, `-run 'TestPublish'`.\n"+
		"flow 999, new flow 5, new flow 998, flow 7.\n"+
		"`tickets.Work`, `git rev-parse --short HEAD`, `SKILL.md`.\n"+
		"`server/x.go:42` and `server/a_test.go:TestPublish`.\n")
	out, code := f.lint()
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	wantLines(t, out,
		"miss: 01: gx tickets nosuch", "miss: 01: gx tickets add --nosuch",
		"miss: 01: docs/nowhere.md", "miss: 01: -run 'TestNoSuch'",
		"flow 999", "new flow 5: flow 5 is already",
		"warning: 01: server/x.go:42: name a symbol, not a line")
	wantNoLines(t, out, "TestPublish'`", "flow 998", "tickets.Work", "SKILL.md", "flow 7:", "rev-parse")
	if n := strings.Count(out, "miss: "); n != 6 {
		t.Errorf("%d misses, want 6:\n%s", n, out)
	}
}

func TestLintClaims_SpecHeading(t *testing.T) {
	f := newLintFixture(t)
	f.file("docs/spec.md", "# Spec\n\n### Entry list format\n\n```\n### Fenced only\n```\n")
	f.file("skills/one/SKILL.md", "## Present\n")
	f.file("a/twice.md", "## Present\n")
	f.file("b/twice.md", "## Present\n")
	f.file("README.md", "## At the root\n")
	f.file("docs/README.md", "# Docs\n")
	f.ticket("01", "implement", "", "## Where to look\n\n"+
		"`docs/spec.md` `### Entry list format`.\n"+
		"`docs/spec.md` `### Fenced only` and `### Settings tab`.\n"+
		"`SKILL.md` `## Present` and `## Nope`.\n"+
		"`twice.md` `## Present`.\n"+
		"`README.md` `## At the root`.\n"+
		"`gone.md` `## Anything`.\n"+
		"Ticket section `## Spec deviations` stays free.\n")
	out, code := f.lint()
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	wantLines(t, out,
		"miss: 01: ### Settings tab: no such heading in docs/spec.md",
		"miss: 01: ### Fenced only: no such heading in docs/spec.md",
		"miss: 01: ## Nope: no such heading in skills/one/SKILL.md",
		"miss: 01: ## Present: 2 files are named twice.md: write the repo path",
		"miss: 01: gone.md: no such file anywhere in the repo")
	wantNoLines(t, out, "Entry list format", "Spec deviations", "At the root", "## Anything")
	if n := strings.Count(out, "miss: "); n != 5 {
		t.Errorf("%d misses, want 5:\n%s", n, out)
	}
}

func TestLintClaims_TypeMethodAndCommaRanges(t *testing.T) {
	f := newLintFixture(t)
	f.file("server/server.go", "package server\n\n"+
		"func (s *Server) Serve() {}\n\n"+
		"func (Server) Close() {}\n\n"+
		"func (s *Set[K, V]) Add() {}\n\n"+
		"func Free() {}\n")
	f.ticket("01", "implement", "", "## What to build\n\n"+
		"`server/server.go:Server.Serve`, `server/server.go:Server.Close`, `server/server.go:Set.Add`.\n"+
		"`server/server.go:Other.Serve`, `server/server.go:Server.Nope`, `server/server.go:Server.Free`.\n"+
		"Add new `server/server.go:Server.Later`.\n"+
		"`server/server.go:62-107,160-172`.\n")
	out, code := f.lint()
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	wantLines(t, out,
		"miss: 01: server/server.go:Other.Serve: no such function",
		"miss: 01: server/server.go:Server.Nope: no such function",
		"miss: 01: server/server.go:Server.Free: no such function",
		"planned: 01: server/server.go:Server.Later",
		"warning: 01: server/server.go:62-107,160-172: name a symbol, not a line")
	if n := strings.Count(out, "miss: "); n != 3 {
		t.Errorf("%d misses, want 3:\n%s", n, out)
	}
}

func TestLintClaimsGroupedDecls(t *testing.T) {
	f := newLintFixture(t)
	f.file("server/server.go", "package server\n\n"+
		"const (\n\tFirst = iota\n\tImplicit\n)\n\n"+
		"var (\n\tleft, Right = 1, 2\n)\n\n"+
		"type (\n\tServer struct{ field int }\n\tDoer interface{ Do() }\n)\n\n"+
		"// func Commented() {}\n"+
		"func Free() {\n\tvar local = `\nconst Quoted = 1`\n\t_ = local\n}\n")
	f.ticket("01", "implement", "", "## What to build\n\n"+
		"`server/server.go:First`, `server/server.go:Implicit`, `server/server.go:Right`,\n"+
		"`server/server.go:Server`, `server/server.go:Doer`.\n"+
		"`server/server.go:local`, `server/server.go:field`, `server/server.go:Do`,\n"+
		"`server/server.go:Commented`, `server/server.go:Quoted`.\n")
	out, code := f.lint()
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	wantLines(t, out,
		"miss: 01: server/server.go:local: no such function",
		"miss: 01: server/server.go:field: no such function",
		"miss: 01: server/server.go:Do: no such function",
		"miss: 01: server/server.go:Commented: no such function",
		"miss: 01: server/server.go:Quoted: no such function")
	if n := strings.Count(out, "miss: "); n != 5 {
		t.Errorf("%d misses, want 5:\n%s", n, out)
	}
}

func TestLintClaims_BoldEntryFlowCatalog(t *testing.T) {
	f := newLintFixture(t)
	f.file("webui/e2e/CATALOG.md", "# Catalog\n\n"+
		"- **16. Needs you (+63, 28).**\n"+
		"  - the popover shows `(+1 more)` at 375px (and 62. Card columns);\n"+
		"- **`a.e2e.ts` 67. Checks (and 68. save, 69. refused).**\n"+
		"- **`b.e2e.ts`:** **99. Setup**; **102. Login (+103 rate limit,\n  +104 help).**\n"+
		"- **155. Output, with 159. exit.**\n"+
		"- **1440px: the ring.** The TTL is 30. Then 31 more.\n")
	f.ticket("01", "implement", "", "flow 16, flow 63, flow 28, flow 62, flow 67, flow 68, flow 69,\n"+
		"flow 99, flow 102, flow 103, flow 104, flow 155, flow 159.\n"+
		"flow 1, flow 30, flow 1440.\n")
	out, _ := f.lint()
	wantLines(t, out, "flow 1: flow 1 is not", "flow 30: flow 30 is not", "flow 1440: flow 1440 is not")
	if n := strings.Count(out, "miss: "); n != 3 {
		t.Errorf("%d misses, want 3:\n%s", n, out)
	}
}

func TestLintClaims_RealFlowCatalogResolves(t *testing.T) {
	t.Parallel()
	flows := flowcatalog.Load("../..")
	for _, n := range []int{16, 63, 67, 69, 103, 209} {
		if !flows[n] {
			t.Errorf("flow %d is not in the real catalog", n)
		}
	}
}

func TestLintClaims_DraftMarkerRefuses(t *testing.T) {
	f := newLintFixture(t)
	f.ticket("01", "implement", "", "## What to build\n\n<!-- TODO -->\n")
	out, code := f.lint()
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	wantLines(t, out, "miss: 01: still has a <!-- TODO --> marker")
	f.ticket("01", "implement", "", "## What to build\n\nDone.\n")
	if out, code := f.lint(); code != 0 {
		t.Errorf("no marker: exit = %d\n%s", code, out)
	}
}

func TestLintClaims_BareFileNamesAndCaseClashes(t *testing.T) {
	f := newLintFixture(t)
	f.file("web/DraftImages.tsx", "export {}\n")
	f.file("web/CommandPalette.tsx", "export {}\n")
	f.ticket("01", "implement", "", "## Where to look\n\n"+
		"Edit `CommandMenu.tsx` and `CommandPalette.tsx`.\n\n## What to build\n\n"+
		"Add `web/draftImages.tsx` and `web/fresh.ts`.\n")
	out, code := f.lint()
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	wantLines(t, out,
		"miss: 01: CommandMenu.tsx: no such file anywhere in the repo",
		"miss: 01: web/draftImages.tsx: differs only by case from existing DraftImages.tsx")
	wantLines(t, out, "planned: 01: web/fresh.ts")
	wantNoLines(t, out, "CommandPalette.tsx:", "miss: 01: web/fresh.ts")
}

func TestLintClaims_WarningAloneExitsZero(t *testing.T) {
	f := newLintFixture(t)
	f.ticket("01", "implement", "", "see `server/x.go:42`\n")
	out, code := f.lint()
	if code != 0 {
		t.Errorf("exit = %d, want 0:\n%s", code, out)
	}
	wantLines(t, out, "name a symbol, not a line")
}

func TestLintClaims_ArchivedEpicWrite(t *testing.T) {
	f := newLintFixture(t)
	project := filepath.Dir(f.epicDir)
	testutil.EnsureEpicTicketMD(t, filepath.Join(project, ".archive", "old-epic"))
	testutil.EnsureEpicTicketMD(t, filepath.Join(project, ".archive", "both"))
	testutil.EnsureEpicTicketMD(t, filepath.Join(project, "both"))
	f.ticket("01", "implement", "", "## What to build\n\nCorrect the text in mine:old-epic/03.\n\n## Acceptance criteria\n\n- [ ] done\n")
	f.ticket("02", "implement", "", "## What to build\n\nSee `old-epic` and mine:old-epic/03 for the history.\n")
	f.ticket("03", "implement", "", "## What to build\n\nEdit both/01 and `both`.\n")
	f.ticket("04", "implement", "", "## Decisions\n\nWrite a note in mine:old-epic/03.\n\n## What to build\n\nNothing.\n")
	out, code := f.lint()
	if code != 0 {
		t.Errorf("exit = %d, want 0:\n%s", code, out)
	}
	wantLines(t, out, "warning: 01: mine:old-epic is in an archived epic and read-only")
	wantNoLines(t, out, "warning: 02", "warning: 03", "warning: 04")
}

func TestLintClaims_SeamNotVerifiedWarns(t *testing.T) {
	f := newLintFixture(t)
	f.ticket("01", "implement", "", "## Test seams\n\nReuse the setup (Seam not\nverified: needs a paid account).\n")
	f.ticket("02", "implement", "", "## Test seams\n\nrg result, not verified: a.go:1\n")
	out, code := f.lint()
	if code != 0 {
		t.Errorf("exit = %d, want 0:\n%s", code, out)
	}
	wantLines(t, out, "warning: 01: seam not verified")
	wantNoLines(t, out, "warning: 02")
}

func TestLintClaims_RawTestCommandInScopedRunRefuses(t *testing.T) {
	f := newLintFixture(t)
	// The packages must exist: a command's package arguments are checked too.
	for _, pkg := range []string{"a", "wrapped", "before", "after-wrap", "tail", "once", "next-line", "config", "verify"} {
		f.file(pkg+"/x.txt", "x\n")
	}
	f.ticket("01", "implement", "", "## Test seams\n\n"+
		"Scoped run: `cd webui && npx vitest run src`.\n\n"+
		"- scoped runs: `-run 'Test'`, `go test ./a`.\n\n"+
		"Scoped run:\n`go test ./wrapped`\n\n"+
		"Run `go test ./before` as the scoped run.\n\n"+
		"See `a wrapped\nspan` for the scoped run: `go test ./after-wrap`.\n\n"+
		"Run `cd x &&\ngo test ./tail` as the scoped run.\n\n"+
		"The scoped run\n`go test ./once` is the scoped run.\n")
	f.ticket("02", "implement", "", "## Test seams\n\n"+
		"Scoped run: `gx brief go-test ./a` and `gx brief -C webui vitest src`. Check `go test -list . ./a`.\n\n"+
		"`gx brief go-test ./a` is the scoped run.\n`go test ./next-line`\n\n"+
		"Regenerate with `go test ./config -update`.\n")
	f.ticket("03", "verify", "", "Scoped run: `go test ./verify`\n")
	out, code := f.lint()
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	wantLines(t, out,
		"miss: 01: cd webui && npx vitest run src: raw test command", "miss: 01: go test ./a: ",
		"miss: 01: go test ./wrapped: ", "miss: 01: go test ./before: ",
		"miss: 01: go test ./after-wrap: ", "miss: 01: go test ./tail: ",
		"miss: 01: go test ./once: ", "warning: 03: go test ./verify: ")
	wantNoLines(t, out, "miss: 03", "next-line")
	// Seven in 01 and one in 03: 02 has only allowed forms.
	if n := strings.Count(out, ": raw test command"); n != 8 {
		t.Errorf("%d raw test lines, want 8:\n%s", n, out)
	}
}

func TestLintClaims_BannedCommands(t *testing.T) {
	const (
		packageBin = "npx, bunx, pnpm dlx or pnpm exec"
		pnpmE2E    = "the pnpm e2e script"
		clipped    = "no clipping pipe"
		cdRunner   = "cd before a runner"
	)
	// rule "" means the body passes.
	cases := []struct{ name, body, rule string }{
		{"npx", "`npx vitest`", packageBin},
		{"bunx", "`bunx tsc`", packageBin},
		{"pnpm dlx", "`pnpm dlx cowsay`", packageBin},
		{"pnpm exec", "`pnpm exec playwright test`", packageBin},
		{"pnpm e2e", "`pnpm e2e disk`", pnpmE2E},
		{"clipped brief", "`gx brief go-test ./a | tail -5`", clipped},
		{"clipped check", "`gx check 2>&1 | head`", clipped},
		{"cd then runner", "`cd webui && pnpm test`", cdRunner},
		{"prose list marker", "- npx vitest run", packageBin},
		{"prose checkbox", "- [ ] npx vitest run", packageBin},
		{"prose run label", "Run: npx vitest run", packageBin},
		{"bare mention", "Never use `npx` or `pnpm exec`.", ""},
		{"fenced block", "```sh\nnpx vitest run\n```", ""},
		{"text fence", "```text\nnpx vitest run\n`npx vitest run`\n```", ""},
	}
	f := newLintFixture(t)
	f.file("a/x.txt", "x\n")
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f.t = t
			f.ticket("01", "implement", "", "## What to build\n\n"+c.body+"\n")
			out, code := f.lint()
			if c.rule == "" {
				if code != 0 {
					t.Errorf("exit = %d, want 0:\n%s", code, out)
				}
				wantNoLines(t, out, "banned command")
				return
			}
			if code != 1 {
				t.Errorf("exit = %d, want 1", code)
			}
			wantLines(t, out, "miss: 01: ", "banned command", c.rule)
		})
	}
	t.Run("verify only warns", func(t *testing.T) {
		f.t = t
		f.ticket("01", "verify", "", "## What to verify\n\n`npx vitest`\n")
		out, code := f.lint()
		if code != 0 {
			t.Errorf("exit = %d, want 0:\n%s", code, out)
		}
		wantLines(t, out, "warning: 01: npx vitest: banned command")
	})
}

func TestLintClaims_NamesInsideCommandSpans(t *testing.T) {
	f := newLintFixture(t)
	f.file("webui/e2e/CATALOG.md", "# Catalog\n\n- **5. Five.**\n")
	f.file("a/a_test.go", "package a\n\nfunc TestOther(t *testing.T) {}\n")
	f.ticket("01", "implement", "", "## What to build\n\nAdd `TestNew`.\n\n## Test seams\n\n"+
		"`gx brief go-test ./nopkg`\n"+
		"`gx brief -C webui vitest src/nope.test.ts`\n"+
		"`gx brief -C webui playwright nope.e2e.ts 999`\n"+
		"`gx brief go-test -run '^TestNew$' ./a`\n"+
		"`echo ok; gx brief go-test ./second`\n"+
		"`gx brief go-test ./a # ./commented`\n")
	out, code := f.lint()
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	wantLines(t, out,
		"miss: 01: `nopkg` in ",
		"miss: 01: `webui/src/nope.test.ts` in ",
		"miss: 01: `webui/e2e/nope.e2e.ts` in ",
		"miss: 01: flow 999 in ",
		"miss: 01: `second` in ",
		"planned: 01: ")
	wantNoLines(t, out, "miss: 01: `commented`")
	// The test command tree has no `brief`, so each such span also misses as an
	// unknown command; only the names are counted.
	if n := strings.Count(out, "miss: ") - strings.Count(out, `no such command "brief"`); n != 5 {
		t.Errorf("%d name misses, want 5:\n%s", n, out)
	}
}

func TestLintClaims_NewFlowMarkPlansACommandFlow(t *testing.T) {
	f := newLintFixture(t)
	f.file("webui/e2e/CATALOG.md", "# Catalog\n\n- **5. Five.**\n")
	f.file("webui/e2e/agents-composer.e2e.ts", "")
	seam := "## Test seams\n\n`gx brief -C webui playwright e2e/agents-composer.e2e.ts 265`\nCovers flow 265.\n"
	f.ticket("01", "implement", "", seam)
	f.ticket("02", "implement", "", "## What to build\n\nIt adds new flow 265.\n\n"+seam)
	f.ticket("03", "implement", `["02"]`, seam)
	out, _ := f.lint()
	wantLines(t, out,
		"miss: 01: flow 265 in ", "`new flow 265` in What to build or Acceptance criteria",
		"nearest catalog flows: 5",
		"planned: 02: flow 265", "planned: 03: flow 265")
	wantNoLines(t, out, "miss: 02: flow", "miss: 03: flow")
}

func TestLintClaims_PlannedByBlocker(t *testing.T) {
	f := newLintFixture(t)
	f.ticket("01", "implement", "", "## What to build\n\nAdd `docs/nowhere.md`.\n")
	f.ticket("02", "implement", `["01"]`, "## Test seams\n\n`docs/nowhere.md`\n")
	f.ticket("03", "implement", "", "## Test seams\n\n`docs/nowhere.md`\n")
	out, code := f.lint()
	wantLines(t, out, "planned: 01: ", "miss: 03: ")
	wantNoLines(t, out, "miss: 02", "miss: 01")
	wantLines(t, out, "planned: 02: ")
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
}

func TestLintClaims_OnlyCreationMarksPlan(t *testing.T) {
	cases := []struct {
		name    string
		build   string
		claim   string
		finding string
		planned bool
	}{
		{"bare command", "Run `gx tickets nosuch`.", "`gx tickets nosuch`", "gx tickets nosuch", false},
		{"bare path", "Read `docs/nowhere.md`.", "`docs/nowhere.md`", "docs/nowhere.md", false},
		{"bare file name", "Read `nowhere.md`.", "`nowhere.md`", "nowhere.md", false},
		{"bare test pattern", "Run `-run 'TestNoSuch'`.", "`-run 'TestNoSuch'`", "-run 'TestNoSuch'", false},
		{"address is not add", "address `docs/nowhere.md`", "`docs/nowhere.md`", "docs/nowhere.md", false},
		{"too far", "Add one two three four five `docs/nowhere.md`", "`docs/nowhere.md`", "docs/nowhere.md", false},
		{"other line", "Add a file:\n`docs/nowhere.md`", "`docs/nowhere.md`", "docs/nowhere.md", false},
		{"longer name", "Add `docs/nowhere.md-old`", "`docs/nowhere.md`", "docs/nowhere.md", false},
		{"command word is no marker", "`gx tickets add --nosuch`", "`gx tickets add --nosuch`", "gx tickets add --nosuch", false},
		{"marked command, flag elsewhere", "Add a test for `gx tickets add`.\nPass `--nosuch`.", "`gx tickets add --nosuch`", "gx tickets add --nosuch", false},
		{"adds", "This adds `docs/nowhere.md`.", "`docs/nowhere.md`", "docs/nowhere.md", true},
		{"new file", "- [ ] A new file `docs/nowhere.md`", "`docs/nowhere.md`", "docs/nowhere.md", true},
		{"suffix", "`docs/nowhere.md` (new)", "`docs/nowhere.md`", "docs/nowhere.md", true},
		{"suffix after arguments", "`gx tickets nosuch <epic>` (new)", "`gx tickets nosuch`", "gx tickets nosuch", true},
		{"added command", "Added: `gx tickets nosuch`", "`gx tickets nosuch`", "gx tickets nosuch", true},
		{"new flag", "`gx tickets add` gets a new `--nosuch` flag", "`gx tickets add --nosuch`", "gx tickets add --nosuch", true},
		{"command carries the flag", "Adding `gx tickets add <epic> --slug <slug> --type <type> --nosuch`", "`gx tickets add --nosuch`", "gx tickets add --nosuch", true},
		{"test pattern", "Add `TestNoSuch`.", "`-run 'TestNoSuch'`", "-run 'TestNoSuch'", true},
		{"function", "Add `a_test.go:helper`.", "`a_test.go:helper`", "a_test.go:helper", true},
		{"later bare mention", "Add `docs/nowhere.md`.\nThen read `docs/nowhere.md`.", "`docs/nowhere.md`", "docs/nowhere.md", true},
	}
	f := newLintFixture(t)
	f.file("a_test.go", "package a\n\nfunc TestOther(t *testing.T) {}\n")
	manifest := t.TempDir()
	var yaml strings.Builder
	for i, c := range cases {
		// One blocker carries the planning text, so each case also goes through blocked_by.
		fmt.Fprintf(&yaml, "- slug: plan%d\n  type: implement\n  body: plan%d.md\n", i, i)
		fmt.Fprintf(&yaml, "- slug: use%d\n  type: implement\n  blocked_by: [\"plan%d\"]\n  body: use%d.md\n", i, i, i)
		testutil.WriteFile(t, manifest, fmt.Sprintf("plan%d.md", i), "## What to build\n\n"+c.build+"\n")
		testutil.WriteFile(t, manifest, fmt.Sprintf("use%d.md", i), "## Test seams\n\n"+c.claim+"\n")
	}
	testutil.WriteFile(t, manifest, "m.yaml", yaml.String())
	out, _ := f.lint("--manifest", filepath.Join(manifest, "m.yaml"))
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			kind := "miss"
			if c.planned {
				kind = "planned"
			}
			wantLines(t, out, fmt.Sprintf("%s: use%d: %s:", kind, i, c.finding))
		})
	}
}

func TestLintClaims_SpecLine(t *testing.T) {
	f := newLintFixture(t)
	f.file("docs/specs/here.md", "# spec\n")
	abs := filepath.Join(f.repo, "docs", "specs", "here.md")
	f.ticket("01", "implement", "", "Spec: docs/specs/gone.md\nSpec: docs/specs/here.md\nSpec: "+abs+
		"\nSpec: see the map\n\n```text\nSpec: docs/specs/fenced.md\n```\n\nAlso `docs/specs/gone.md`.\n")
	f.ticket("02", "verify", "", "Spec: `docs/specs/lost.md`\n")
	f.ticket("03", "research", "", "## What to build\n\nAdd `docs/specs/later.md`.\n\nSpec: docs/specs/later.md\n")
	out, code := f.lint()
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	wantLines(t, out,
		"miss: 01: docs/specs/gone.md: no such file",
		"warning: 02: docs/specs/lost.md: no such file",
		"planned: 03: docs/specs/later.md")
	wantNoLines(t, out, "here.md", "fenced.md", "see the map")
	if n := strings.Count(out, "gone.md"); n != 1 {
		t.Errorf("gone.md reported %d times, want 1:\n%s", n, out)
	}
}

func TestLintClaims_VerifyRules(t *testing.T) {
	f := newLintFixture(t)
	f.ticket("01", "implement", "", "## Acceptance criteria\n\n- [ ] `gx tickets publish` works\n")
	f.ticket("02", "verify", "", "## What to verify\n\n`gx tickets publish`, `gx tickets nosuch`, `-run 'TestNoSuch'`\n")
	f.file("a_test.go", "package a\n\nfunc TestOther(t *testing.T) {}\n")
	out, code := f.lint()
	if code != 0 {
		t.Errorf("verify misses exit %d, want 0:\n%s", code, out)
	}
	wantLines(t, out, "warning: 02: gx tickets nosuch", "warning: 02: -run 'TestNoSuch'")
	wantNoLines(t, out, "miss:")

	f.ticket("03", "implement", "", "`gx tickets nosuch`\n")
	if _, code := f.lint(); code != 1 {
		t.Errorf("implement miss exit %d, want 1", code)
	}
}

func TestLintClaims_ManifestUsesEpicTickets(t *testing.T) {
	f := newLintFixture(t)
	f.ticket("01", "implement", "", "## What to build\n\nAdd `docs/nowhere.md` and `gx tickets publish`\n")
	manifest := t.TempDir()
	testutil.WriteFile(t, manifest, "a.md", "## Test seams\n\n`docs/nowhere.md`\n")
	testutil.WriteFile(t, manifest, "v.md", "## What to verify\n\n`gx tickets publish`\n")
	testutil.WriteFile(t, manifest, "m.yaml", "- slug: a\n  type: implement\n  blocked_by: [\"01\"]\n  body: a.md\n- slug: v\n  type: verify\n  body: v.md\n")
	out, code := f.lint("--manifest", filepath.Join(manifest, "m.yaml"))
	if code != 0 {
		t.Errorf("exit = %d:\n%s", code, out)
	}
	wantLines(t, out, "planned: a: ")
}

func TestLintClaims_SplitManifestPlansEarlierSlices(t *testing.T) {
	f := newLintFixture(t)
	manifest := t.TempDir()
	testutil.WriteFile(t, manifest, "a.md", "## What to build\n\nAdd `docs/nowhere.md`.\n")
	testutil.WriteFile(t, manifest, "b.md", "## Test seams\n\n`docs/nowhere.md`\n")
	testutil.WriteFile(t, manifest, "m.yaml", "slices: [{epic: e-impl-1}, {epic: e-impl-2}]\ntickets:\n"+
		"  - {slug: a, type: implement, body: a.md, slice: 1}\n  - {slug: b, type: implement, body: b.md, slice: 2}\n")
	out, err := runIn(t, f.repo, "tickets", "lint-claims", "mine:e-impl", "--manifest", filepath.Join(manifest, "m.yaml"))
	if err != nil {
		t.Errorf("lint-claims: %v", err)
	}
	wantLines(t, out, "planned: b: ")
	wantNoLines(t, out, "miss:")
}

func TestLintClaims_EpicAndManifestAgree(t *testing.T) {
	body := "## Test seams\n\n`gx tickets nosuch` `docs/nowhere.md` `server/x.go:42`\n"
	f := newLintFixture(t)
	manifest := t.TempDir()
	testutil.WriteFile(t, manifest, "a.md", body)
	testutil.WriteFile(t, manifest, "m.yaml", "- slug: a\n  type: implement\n  body: a.md\n")
	fromManifest, code := f.lint("--manifest", filepath.Join(manifest, "m.yaml"))
	if code != 1 {
		t.Errorf("manifest exit = %d, want 1", code)
	}
	f.ticket("01", "implement", "", body)
	fromEpic, _ := f.lint()
	norm := func(s string) string {
		return strings.ReplaceAll(strings.ReplaceAll(s, ": 01: ", ": X: "), ": a: ", ": X: ")
	}
	if norm(fromEpic) != norm(fromManifest) {
		t.Errorf("epic output:\n%s\nmanifest output:\n%s", fromEpic, fromManifest)
	}
}

func TestLintClaims_OrderAndSkips(t *testing.T) {
	f := newLintFixture(t)
	f.ticket("01", "implement", "", "## What to build\n\nAdd `docs/planned.md`\n")
	f.ticket("02", "implement", "", "`docs/planned.md` `server/x.go:42` `-run 'TestAny'` new flow 1\n")
	out, _ := f.lint()
	iMiss, iWarn, iPlanned, iSkip := strings.Index(out, "miss:"), strings.Index(out, "warning:"), strings.Index(out, "planned:"), strings.Index(out, "skipped:")
	if iMiss < 0 || !(iMiss < iWarn && iWarn < iPlanned && iPlanned < iSkip) {
		t.Errorf("want misses, warnings, planned, skipped in order:\n%s", out)
	}
	wantLines(t, out, "skipped: -run patterns", "skipped: flow ids")
}

func TestLintClaims_NoGoTestsSkipsAndExitsZero(t *testing.T) {
	f := newLintFixture(t)
	f.ticket("01", "implement", "", "`-run 'TestAny'` new flow 1\n")
	out, code := f.lint()
	if code != 0 {
		t.Errorf("exit = %d, want 0:\n%s", code, out)
	}
	wantNoLines(t, out, "miss:")
}

const sizeLimitsMain = `{"size-limits":{"warn-below":5,"rules":[
	{"per":"file","files":["**/*.go"],"max-lines":20},
	{"per":"dir","files":["**/*.go"],"exclude":["**/*_test.go"],"max-lines":30},
	{"per":"dir","files":["**/*_test.go"],"max-lines":40}]}}`

const (
	sourceDirRule = "(rule: per dir **/*.go, exclude **/*_test.go): name another file or package"
	testDirRule   = "(rule: per dir **/*_test.go): name another file or package"
	fileRule      = "(rule: per file **/*.go): name another file or package"
)

// sizeFiles writes, for each path, that many lines.
func (f *lintFixture) sizeFiles(lines map[string]int) {
	f.t.Helper()
	for rel, n := range lines {
		f.file(rel, strings.Repeat("//\n", n-1)+"//") // the last line is unterminated
	}
}

func TestLintClaims_SizeLimitWarnings(t *testing.T) {
	f := newLintFixture(t)
	f.file(".gx/config.json", sizeLimitsMain)
	f.sizeFiles(map[string]int{
		"full/a.go": 18, "full/b.go": 10, "full/sub/deep.go": 9,
		"tests/x_test.go": 13, "tests/y_test.go": 13, "tests/z_test.go": 12,
		"lone/only.go": 18, "d1/dup.go": 18, "d2/dup.go": 18,
		"edge/e.go": 15,
	})
	f.ticket("01", "implement", "", "## What to build\n\nAdd `full/new.go`\n\n"+
		"## Test seams\n\n`full/a.go`, `full/b.go`, `full/new.go`, `edge/e.go`, `dup.go`.\n\n"+
		"## Where to look\n\n`go test ./tests` and `only.go` and `full/a.go`.\n")
	f.ticket("02", "implement", "", "## Test seams\n\n`full/`\n")
	f.ticket("03", "implement", "", "## What to build\n\nAdd `full/new.go`\n\n## Where to look\n\n`full/new.go`\n")
	f.ticket("04", "research", "", "## Where to look\n\n`full/a.go`\n")
	f.ticket("05", "implement", "", "## What to build\n\nSee `full/a.go`\n")
	out, code := f.lint()
	if code != 0 {
		t.Errorf("exit = %d, want 0:\n%s", code, out)
	}
	wantLines(t, out,
		"warning: 01: size limit: full/a.go has 18 of 20 lines, headroom 2 "+fileRule,
		"warning: 01: size limit: full/ has 28 of 30 lines, headroom 2 "+sourceDirRule,
		"warning: 01: size limit: tests/ has 38 of 40 lines, headroom 2 "+testDirRule,
		"warning: 01: size limit: lone/only.go has 18 of 20 lines, headroom 2 "+fileRule,
		"warning: 02: size limit: full/ has 28 of 30 lines, headroom 2 "+sourceDirRule,
		"warning: 03: size limit: full/ has 28 of 30 lines, headroom 2 "+sourceDirRule,
	)
	if n := strings.Count(out, "size limit:"); n != 6 {
		t.Errorf("%d size warnings, want 6:\n%s", n, out)
	}
}

func TestLintClaims_SizeLimitsAbsentOrInvalid(t *testing.T) {
	for name, tc := range map[string]struct {
		main  string
		skips int
	}{
		"no config": {},
		"no key":    {main: `{"$schema":"s"}`},
		"invalid":   {main: `{"size-limits":{"max":1}}`, skips: 1},
	} {
		t.Run(name, func(t *testing.T) {
			f := newLintFixture(t)
			if tc.main != "" {
				f.file(".gx/config.json", tc.main)
			}
			f.sizeFiles(map[string]int{"full/a.go": 2000})
			f.ticket("01", "implement", "", "## Test seams\n\n`full/a.go`\n")
			f.ticket("02", "implement", "", "## Test seams\n\n`full/a.go`\n")
			out, code := f.lint()
			if code != 0 {
				t.Errorf("exit = %d, want 0:\n%s", code, out)
			}
			wantNoLines(t, out, "size limit:", "warning:")
			if n := strings.Count(out, "skipped: size limits: "); n != tc.skips {
				t.Errorf("%d size skip lines, want %d:\n%s", n, tc.skips, out)
			}
			if tc.skips > 0 {
				wantLines(t, out, `unknown field "max"`)
			}
		})
	}
}

func TestLintClaims_HeaderHasShortCommit(t *testing.T) {
	f := newLintFixture(t)
	f.ticket("01", "implement", "", "text\n")
	out, _ := f.lint()
	want, err := git.ShortHead(f.repo)
	if err != nil {
		t.Fatal(err)
	}
	first, _, _ := strings.Cut(out, "\n")
	if !strings.Contains(first, want) || !strings.Contains(first, "working tree") {
		t.Errorf("header %q lacks commit %q or working tree", first, want)
	}
}
