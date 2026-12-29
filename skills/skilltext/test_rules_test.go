package skilltext

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/elentok/gx/skills"
)

// checkRuleHeadings fails when the skill has no `##` rule heading or when a
// rule lacks a Why or Fix line.
func checkRuleHeadings(t *testing.T, path string) {
	t.Helper()
	text := readFile(t, path)
	var headings []string
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "## ") {
			headings = append(headings, strings.TrimPrefix(line, "## "))
		}
	}
	if len(headings) == 0 {
		t.Fatalf("%s has no rule headings", path)
	}
	for _, h := range headings {
		section := text[strings.Index(text, "## "+h):]
		if i := strings.Index(section[3:], "\n## "); i >= 0 {
			section = section[:i+3]
		}
		for _, part := range []string{"**Why:**", "**Fix:**"} {
			if !strings.Contains(section, part) {
				t.Errorf("%s: rule %q lacks %s", path, h, part)
			}
		}
	}
}

const (
	verifyEpicMain     = "gx-verify-epic/SKILL.md"
	verifyEpicCollect  = "gx-verify-epic/collect-and-lone.md"
	verifyEpicPartBody = "gx-verify-epic/part-body.md"
)

var verifyEpicPaths = []string{verifyEpicMain, verifyEpicCollect, verifyEpicPartBody}

func checkVerifyEpicAnchors(t *testing.T, wants ...string) {
	t.Helper()
	var parts []string
	for _, path := range verifyEpicPaths {
		parts = append(parts, normalizeSpace(readFile(t, path)))
	}
	for _, want := range wants {
		anchor := normalizeSpace(want)
		if !slices.ContainsFunc(parts, func(part string) bool { return strings.Contains(part, anchor) }) {
			t.Errorf("verify skill lacks %q", want)
		}
	}
}

func TestVerifyEpicMainKeepsAgentRules(t *testing.T) {
	text := normalizeSpace(readFile(t, verifyEpicMain))
	for _, anchor := range []string{
		"`cat >>`",
		"the server closes every other ticket, so do not ask a person",
		"starts its own server with temporary state",
	} {
		if !strings.Contains(text, normalizeSpace(anchor)) {
			t.Errorf("%s lacks %q", verifyEpicMain, anchor)
		}
	}
}

func TestVerifyEpicSplitMainHoldsNoCollectStep(t *testing.T) {
	main := readFile(t, verifyEpicMain)
	normalized := normalizeSpace(main)
	for _, anchor := range []string{
		"## 5. Merge the results into one table",
		"## 6. Decide and open the work",
		"## 7. Close out",
		"### Lone and collect cap stops",
		"gx check --full",
	} {
		if strings.Contains(normalized, normalizeSpace(anchor)) {
			t.Errorf("%s still holds %q", verifyEpicMain, anchor)
		}
	}
	if size := utf8.RuneCountInString(main); size > 14000 {
		t.Errorf("%s has %d characters, want at most 14000", verifyEpicMain, size)
	}
	checkAnchors(t, verifyEpicCollect,
		"gx check --auto",
		"gx check --affected --since <trunk>",
		"`affected-verify`",
		"runs no e2e flow",
		"## 5. Merge the results into one table",
		"## 6. Decide and open the work",
		"## 7. Close out",
		"### Lone and collect cap stops",
	)
	checkAnchors(t, verifyEpicPartBody, "## The verify part body", "at most 45K tokens")
}

func TestVerifyEpicSplitHeadingLinks(t *testing.T) {
	checkAnchors(t, "gx-to-tickets/verify-planning.md", "](../gx-verify-epic/part-body.md#the-verify-part-body)")
}

func TestVerifyEpicRunsFullCheckRequireQuiet(t *testing.T) {
	checkVerifyEpicAnchors(t, "`--require-quiet`")
}

// A shared host is never quiet, so a timing story records the load instead.
func TestVerifyEpicLoadedHostTimingRule(t *testing.T) {
	checkVerifyEpicAnchors(t,
		"**Timing runs on a loaded host.**", "1-minute load average", "report the result anyway",
		"scripts/timing.sh <package> <base-ref>", "covers timing runs only")
}

// The paragraph names the launch note's groups.
func TestVerifyEpicNamesUnrecordedGroup(t *testing.T) {
	checkVerifyEpicAnchors(t, "Not yet checked")
}

// A check that cannot fit the load window made a verify part rerun it for ever.
func TestLoadWindowCheckRules(t *testing.T) {
	checkAnchors(t, "gx-to-spec/SKILL.md", "runs times duration must fit inside the window with a margin")
	checkAnchors(t, "gx-design/review-rubric.md", "cannot fit the window, is a finding")
	checkVerifyEpicAnchors(t,
		"cannot pass as written", "do not rerun it", "no new part repeats the same wording")
}

func TestVerifyEpicUncheckedNeedsUndrivable(t *testing.T) {
	checkVerifyEpicAnchors(t, "cannot be driven", "code read alone", "is a cap-stop leftover to rerun")
}

// gx-design runs this skill in a subagent, which cannot ask a person about the seams.
func TestToSpecRecordsSeams(t *testing.T) {
	checkAnchors(t, "gx-to-spec/SKILL.md", "record each one, with its reason, under `## Testing Decisions`")
}

func TestVerifyEpicRoundCapRule(t *testing.T) {
	checkVerifyEpicAnchors(t,
		"**Round cap.**", "`Round: 3` or `Round: 4`", "clear fix ticket", "load-only",
		"`Round: 5`", "never open round 6", "`gx tickets ask`")
	for _, path := range verifyEpicPaths {
		if strings.Contains(normalizeSpace(readFile(t, path)), "**Round 3**") {
			t.Errorf("%s still stops at round 3", path)
		}
	}
}

func TestTestGuidelinesHeadings(t *testing.T) {
	checkRuleHeadings(t, "gx-test-guidelines/SKILL.md")
	checkAnchors(t, "gx-test-guidelines/SKILL.md",
		"## What not to test",
		"## One test per behavior",
		"## State over interactions",
		"## Real fast objects over mocks",
		"## Test through the public API",
		"## The smallest test that can fail for the bug",
		"## Size tiers",
		"small",
		"medium",
		"large",
		"0.1 s",
		"1 s",
		"5 s",
		"20 s",
		"// Large: <the bug a smaller test cannot see>",
		"## Tests never retry themselves",
		"## CI setup that hides failures",
	)
}

func TestGoTestsSkill(t *testing.T) {
	checkRuleHeadings(t, "gx-go-tests/SKILL.md")
	checkAnchors(t, "gx-go-tests/SKILL.md",
		"(../gx-test-guidelines/SKILL.md)",
		"## Readiness signal",
		"## State files",
		"## Process limits",
		"## Cleanups",
		"## Wire fields",
		"## Spawn few processes",
		"## Share read-only fixtures",
		"## Test the seed layer directly",
		"## Package budgets only rise with a spec line",
		"`spawnguard`",
		"`budgetguard`",
		"`## Test budgets`",
		"## Fatal only on the test goroutine",
		"## Failure message form",
		"## Never compare error text or foreign bytes",
		"## Map order is not stable",
		"## Parallel tests: no Setenv or Chdir",
		"## Straight-line tests",
	)
}

func TestPlaywrightTestsSkill(t *testing.T) {
	checkRuleHeadings(t, "gx-playwright-tests/SKILL.md")
	checkAnchors(t, "gx-playwright-tests/SKILL.md",
		"(../gx-test-guidelines/SKILL.md)",
		"`expect.poll`",
		"`error-context.md`",
		"## Read `error-context.md` first",
		"## Assert the destination after you navigate",
		"URL assertion alone is not enough with client routing",
		"## Read boxes together in `expect.poll`",
		"## Review renames by diff",
		"## Visible and enabled is not clickable",
		"## A fixture exit and a SecurityError are one failure",
		"## Update the flow when the change was on purpose",
		"## Write an e2e only when a lower test cannot cover it",
		"## A state read follows an `expect` on the same locator",
		"## `-g` patterns match the full title",
		"## Wait for the event, never for time",
		"## A new sibling changes the counts",
		"## Prove a rare flake under load",
		"`--max-failures=1`", "`outerHTML`", "`data-ghost`", "## A closing toast still takes clicks",
		"## Keep each `expect` timeout below its test timeout",
		"## A `check()` that did not change state can be an unmount",
	)
}

func TestVitestSkill(t *testing.T) {
	checkRuleHeadings(t, "gx-vitest-tests/SKILL.md")
	checkAnchors(t, "gx-vitest-tests/SKILL.md",
		"(../gx-test-guidelines/SKILL.md)",
		"## Prefer spyOn over mock",
		"## Blank line between blocks",
		"## Wait on what you read",
		"## A spinner does not prove the fetcher ran",
		"## Renders share one cache",
		"## Never click a disabled control",
		"## Never fix a timeout with a longer wait",
		"## A product timer needs a disposer",
		"## Prove a race with an injected delay",
		"in the test's cleanup",
		"with `-t`",
		"## Check the whole run",
		"## Use the global async wait",
		"## Name a non-default environment",
		"## Restore real timers",
		"needs a disposer",
	)
}

func TestTestReviewSkill(t *testing.T) {
	checkAnchors(t, "gx-test-review/SKILL.md",
		"## 1. Skip when no test file changed",
		"(../gx-test-guidelines/SKILL.md)",
		".ai/index.md",
		"(../gx-code-review/SKILL.md)",
		"consultant triage",
		"(../gx-go-tests/SKILL.md)",
		"(../gx-vitest-tests/SKILL.md)",
		"(../gx-playwright-tests/SKILL.md)",
		"**Meaningful coverage:**",
		"**Assertions that pass early:**",
		"**Timing assumptions:**",
		"**Isolation:**",
		"**Cleanup:**",
		"**Diagnostics:**",
		"needs a disposer",
		// Rule checks mirror the rule headings of the two skills.
		"**What not to test:**",
		"**One test per behavior:**",
		"**State over interactions:**",
		"**Real fast objects over mocks:**",
		"**Test through the public API:**",
		"**The smallest test that can fail for the bug:**",
		"**Size tiers:**",
		"**Spawn few processes:**",
		"**Share read-only fixtures:**",
		"**Test the seed layer directly:**",
		"**Package budgets only rise with a spec line:**",
		"**Tests never retry themselves:**",
		"**Go style rules**",
		"**Fatal only on the test goroutine:**",
		"**Failure message form:**",
		"**Never compare error text or foreign bytes:**",
		"**Map order is not stable:**",
		"**Parallel tests: no Setenv or Chdir:**",
		"**Straight-line tests:**",
		// Delete verdict.
		"**Delete verdict:**",
		"a change-detector test",
		"a duplicate of a named existing test",
		"a seed-only test",
		"a test of a scenario nobody uses",
		"incident regression test",
		"security check",
		"only test of a public contract",
		// Flags.
		"`// Large:`",
		".gx/test-budgets.json",
		"`## Test budgets`",
	)
	text := normalizeSpace(readFile(t, "gx-test-review/SKILL.md"))
	for _, bad := range []string{"go test", "gx check", "gx brief", "gx-playwright-e2es"} {
		if strings.Contains(text, bad) {
			t.Errorf("gx-test-review/SKILL.md names a command to run: %q", bad)
		}
	}
}

const gxOnlySkill = "../.claude/skills/gx-only-e2es/SKILL.md"

func TestGxOnlyE2esSkillIsWired(t *testing.T) {
	dir := "../.claude/skills/gx-only-e2es"
	info, err := os.Lstat(dir)
	if err != nil {
		t.Fatalf("skill dir: %v", err)
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		t.Errorf("%s must be a real directory", dir)
	}
	text := readFile(t, gxOnlySkill)
	fm, _, _ := strings.Cut(strings.TrimPrefix(text, "---\n"), "\n---")
	if !strings.Contains(fm, "name: gx-only-e2es") {
		t.Errorf("frontmatter lacks name: gx-only-e2es")
	}
	for _, want := range []string{"webui/e2e/*.e2e.ts", "playwrightguard", "CATALOG.md"} {
		if !strings.Contains(fm, want) {
			t.Errorf("description lacks %q", want)
		}
	}

	link := "../.agents/skills/gx-only-e2es"
	li, err := os.Lstat(link)
	if err != nil {
		t.Fatalf("agents link: %v", err)
	}
	if li.Mode()&os.ModeSymlink == 0 {
		t.Errorf("%s must be a symlink", link)
	}
	got, err := filepath.EvalSymlinks(link)
	if err != nil {
		t.Fatalf("resolve link: %v", err)
	}
	want, _ := filepath.EvalSymlinks(dir)
	if got != want {
		t.Errorf("link resolves to %s, want %s", got, want)
	}

	checkAnchors(t, "../.ai/index.md", "`gx-only-e2es`")
	checkAnchors(t, "../playwrightguard/budget_test.go", "gx-only-e2es")
	checkAnchors(t, "../playwrightguard/playwrightguard_test.go", "gx-only-e2es")
	names, err := skills.BundleSkillNames()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if name == "gx-only-e2es" || strings.HasSuffix(name, "playwright-e2es") {
			t.Errorf("bundle lists %s", name)
		}
	}
	checkAnchors(t, gxOnlySkill, "## Catalog layout", "short title line", "sub-bullets", "120 characters", "`playwrightguard`")
	checkAnchors(t, gxOnlySkill, "`landed()`", "`data-main-heading`")
	checkAnchors(t, gxOnlySkill, "search `webui/e2e` for the old text", "update this list")
	checkAnchors(t, gxOnlySkill, "`clickPastToasts`")
}

func TestPlaywrightE2esSkillIsWired(t *testing.T) {
	checkAnchors(t, "gx-to-tickets/writer.md", "gx-playwright-tests")
}

func TestGxUICheckBlocksWorkersByDefault(t *testing.T) {
	checkAnchors(t, "gx-ui-check/SKILL.md", "`serviceWorkers: \"block\"`", "bypass `page.route`")
	checkAnchors(t, "gx-ui-check/FIXTURE.md", "gxfixture stop <scenario|pid>", "Never use `pkill -f gxfixture`",
		"`pages`", "`<web_url>/#/<tab>`")
	checkAnchors(t, "gx-ui-check/SKILL.md", "${GXF_WEB_COOKIE#*=}", "addCookies", "`<web_url>/#/<tab>`",
		"waitFor()", "`--raw`", "gxfixture open <scenario|pid>", "Do not print the fixture JSON just to get the URL")
	checkAnchors(t, "gx-ui-check/MOCK-TERMINAL.md", "gxfixture open <scenario|pid>")
	checkAnchors(t, "gx-playwright-cli/references/running-code.md", "## Run a script file", "`--raw`")
	checkAnchors(t, "gx-playwright-cli/SKILL.md", "(references/running-code.md#run-a-script-file)", "`require`")
	checkAnchors(t, "gx-ui-check/SKILL.md", "(../gx-playwright-cli/references/running-code.md#run-a-script-file)", "`require`")
	checkAnchors(t, "gx-prototype/MOCK.md", "playwright-cli --raw run-code --filename=")
	checkAnchors(t, "gx-playwright-cli/SKILL.md", "playwright-cli --raw run-code --filename=script.js")
	checkAnchors(t, "gx-playwright-cli/references/running-code.md", "playwright-cli --raw run-code --filename=./my-script.js")
	checkAnchors(t, "gx-playwright-cli/references/video-recording.md", "playwright-cli --raw run-code --filename your-script.js")
	checkAnchors(t, "gx-ui-check/MOCK-TERMINAL.md", "`--raw` before `run-code`")
	checkAnchors(t, "gx-ui-check/SKILL.md", "playwright-cli --raw -s=<session> run-code --filename=")
}

func TestSingleFlowRunRoute(t *testing.T) {
	for _, path := range []string{"gx-ui-check/SKILL.md", "../webui/e2e/CATALOG.md"} {
		checkAnchors(t, path, "gx brief -C webui playwright <file> <flow numbers>", "pnpm run e2e -- <filter>", "unreliable")
		if strings.Contains(normalizeSpace(readFile(t, path)), "Playwright's `-g <flow>`") {
			t.Errorf("%s still tells people to pass -g to make web-e2e", path)
		}
	}
}

// A piped or polled e2e run hangs an agent, so every text it reads gives the one way to wait.
func TestBackgroundE2eWaitRule(t *testing.T) {
	checkAnchors(t, "../.claude/skills/gx-only-e2es/SKILL.md",
		"Never pipe an e2e run", "neither `gx brief` nor `make web-e2e`", "wait for the completion notice")
	checkAnchors(t, "gx-local-tracker.md",
		"A background command that ends by itself", "completion notice only",
		"| wait for a condition in a process that keeps running | Monitor |")
	for _, path := range []string{"gx-ui-check/SKILL.md", "../webui/e2e/CATALOG.md"} {
		if strings.Contains(normalizeSpace(readFile(t, path)), "make web-e2e ARGS") {
			t.Errorf("%s still offers make web-e2e ARGS", path)
		}
	}
}

// An agent reads the rule before its first work step, and only once.
func TestCloseVerbRuleComesFirst(t *testing.T) {
	const rule = "`gx tickets set --status done` is refused"
	for skill, heading := range map[string]string{
		"gx-verify-epic/SKILL.md": "## Roles",
	} {
		text := normalizeSpace(readFile(t, skill))
		at, end := strings.Index(text, rule), strings.Index(text, heading)
		if n := strings.Count(text, rule); n != 1 {
			t.Errorf("%s states %q %d times, want once", skill, rule, n)
		}
		if at < 0 || end < 0 || at > end {
			t.Errorf("%s: rule at %d, want it before %q at %d", skill, at, heading, end)
		}
	}
}

func TestGxImplementTestRules(t *testing.T) {
	checkAnchors(t, "gx-implement/SKILL.md",
		"(../gx-test-guidelines/SKILL.md)",
		"(../gx-go-tests/SKILL.md)",
		"(../gx-vitest-tests/SKILL.md)",
		"(../gx-playwright-tests/SKILL.md)",
		".ai/index.md",
		"before you write the first one",
		"Before `--iteration-status finished`, check each new or changed test",
		"pause with `gx tickets ask`",
		"There is no exemption list",
		"`gx check --full`",
		"changed-file `gx check`",
		"search the end-to-end tests for the old text",
		"the `gx-only-e2es` skill",
		"Every new test needs a red run",
		"packages that import the changed package",
		"Do not extend a shared test fixture",
		"`gx brief -C <web dir> tsc`",
	)
	checkVerifyEpicAnchors(t,
		"`gx tickets set --status done` is refused",
		"use `gx tickets close`",
	)
	for _, skill := range []string{"gx-implement/SKILL.md", "gx-tdd/SKILL.md"} {
		if strings.Contains(readFile(t, skill), "gx-playwright-e2es") {
			t.Errorf("%s still names gx-playwright-e2es", skill)
		}
	}
	checkAnchors(t, "gx-tdd/SKILL.md",
		"(../gx-test-guidelines/SKILL.md)",
		"(../gx-go-tests/SKILL.md)",
		"(../gx-vitest-tests/SKILL.md)",
		"(../gx-playwright-tests/SKILL.md)",
		".ai/index.md",
	)
	for _, skill := range []string{"gx-tdd/SKILL.md", "gx-to-tickets/writer.md"} {
		checkAnchors(t, skill, "Spec deviations", "cannot be shown")
	}
	if strings.Contains(readFile(t, "gx-implement/SKILL.md"), "If you cannot make it fail, pause with `gx tickets ask`") {
		t.Error("gx-implement still tells the agent to ask when a red cannot be shown")
	}
	checkAnchors(t, "gx-implement/SKILL.md", "cannot be shown")
	checkAnchors(t, "../.ai/index.md", "`gx check --full`", "skills/gx-test-guidelines/SKILL.md", "GOMAXPROCS", "claudeenv", "envguard")
	checkAnchors(t, "../.ai/index.md", "start it with `run_in_background` from the first call", "TaskStop")
}

func TestNewE2eFlowsApprovalRule(t *testing.T) {
	checkAnchors(t, "gx-to-spec/SKILL.md", "## New e2e flows", "New e2e flows: N", "N=0")
	checkAnchors(t, "gx-implement/e2e.md", "## New e2e flows", "`maxFlows` unchanged", "45 s", "raises the cap by 0")
	checkAnchors(t, gxOnlySkill, "## New e2e flows", "`maxFlows` unchanged", "45 s", "raises the cap by 0")
	checkAnchors(t, gxOnlySkill, "## Flow time budget", "60 s", "6 fixture starts", "--repeat-each 3 --workers 1")
	checkAnchors(t, "gx-to-tickets/writer-checks.md", "60 s", "fixture starts")
	checkAnchors(t, "gx-to-tickets/writer.md", "New e2e flows: N", "extend", "describe title", "Never ask to raise `maxFlows`", "title justifies a raise")
}

func TestUnrelatedFlakyFlowRule(t *testing.T) {
	checkAnchors(t, gxOnlySkill,
		"## An unrelated failing flow: rerun once, file it, stop",
		"`gx-follow-up`",
		"`gx-flake-tickets`",
		"`--repeat-each`",
	)
	checkAnchors(t, "gx-implement/e2e.md", "(../gx-playwright-tests/SKILL.md)", ".ai/index.md", "rerun the flow once")
}

// The steps were once scattered, so agents ran them out of order and repeated them.
func TestE2eWorkOrder(t *testing.T) {
	const path = "gx-implement/e2e.md"
	const heading = "## E2e work: one order"
	checkAnchors(t, path, heading, "`--repeat-each 20`, on new or rewritten flows only",
		"`Red-first: n/a: <reason>`", "`gx check --kind format,lint,guards`")
	checkAnchors(t, "gx-implement/SKILL.md", "](e2e.md)", "](e2e.md#e2e-work-one-order)")
	checkAnchors(t, gxOnlySkill, "## Red run of a flow", "reaches the new steps")

	text := normalizeSpace(readFile(t, path))
	_, section, _ := strings.Cut(text, heading)
	section, _, _ = strings.Cut(section, " ## ")
	last := -1
	for _, step := range []string{"**Red run.**", "**Green.**", "**Diff review.**", "**Format and lint.**", "**Repeat runs.**", "**`gx check`.**", "**Commit.**"} {
		at := strings.Index(section, step)
		if at <= last {
			t.Errorf("%s: step %q at %d, want it after %d", path, step, at, last)
		}
		last = at
	}
}

// A ticket that edits a flow once never loaded gx-only-e2es, so its guard failures showed late.
func TestToTicketsE2eLoadLine(t *testing.T) {
	checkAnchors(t, "gx-to-tickets/SKILL.md", "`gx-only-e2es`", "`webui/e2e/*.e2e.ts`")
}

// The documents once disagreed on how often to rerun a flow and when to run the base.
func TestPlaywrightRerunRuleAgrees(t *testing.T) {
	checkAnchors(t, "gx-failing-tests.md",
		"**Exception: a Playwright flow in an implement ticket**", "rerun it once, with no base run")
	checkAnchors(t, "gx-implement/e2e.md",
		"A flow file you touched is the exception", "](../gx-failing-tests.md#what-to-do)")
	checkAnchors(t, gxOnlySkill,
		"A flow file you touched is the exception", "](../../../skills/gx-failing-tests.md#what-to-do)", "both logs")
	checkVerifyEpicAnchors(t, "](../gx-failing-tests.md#sorting-a-failing-test)")
}

func TestPlaywrightE2esRunsGuardBeforeFirstBrowserRun(t *testing.T) {
	checkAnchors(t, gxOnlySkill,
		"## Before the first browser run",
		"`gx brief go-test ./playwrightguard`",
	)
}

func TestFailingFlowReadsErrorContextFirst(t *testing.T) {
	checkAnchors(t, gxOnlySkill,
		"## A failing flow: read `error-context.md` before anything else",
		"clean worktree at HEAD",
		"`gx tickets ask`",
	)
	checkAnchors(t, "gx-implement/e2e.md", "read its `error-context.md` first", "(../gx-playwright-tests/SKILL.md)", ".ai/index.md")
}

var portableTestSkills = []string{"gx-test-guidelines", "gx-go-tests", "gx-vitest-tests", "gx-playwright-tests"}

var gxOnlyTerms = []string{"GOMAXPROCS", "claudeenv", "envguard", "gx-only-e2es", ".ai/index.md", "scripts/"}

// A "gx" followed by a space and a lowercase word is a command. "gx-name"
// (hyphen) is a skill name and "gx." or "gx Foo" is prose.
var gxCommandRe = regexp.MustCompile(`\bgx [a-z]`)

// gxOnlyTextHits returns "file:line: what" for each gx-only text found in the
// given files (name -> text).
func gxOnlyTextHits(files map[string]string) []string {
	var hits []string
	for name, text := range files {
		for i, line := range strings.Split(text, "\n") {
			if m := gxCommandRe.FindString(line); m != "" {
				hits = append(hits, fmt.Sprintf("%s:%d: gx command %q", name, i+1, m))
			}
			for _, term := range gxOnlyTerms {
				if strings.Contains(line, term) {
					hits = append(hits, fmt.Sprintf("%s:%d: gx-only text %q", name, i+1, term))
				}
			}
		}
	}
	sort.Strings(hits)
	return hits
}

func TestTestGuidelinesKeepGxOnlyRulesInIndex(t *testing.T) {
	checkAnchors(t, "../.ai/index.md", "GOMAXPROCS", "claudeenv.In(home)", "envguard/envguard_test.go")
}

// A new CLI spawn in a fixture test fails the spawn guard, so agents and writers learn it first.
func TestFixtureTestsUseInProcessClient(t *testing.T) {
	checkAnchors(t, "../.ai/index.md", "`apiclient.New(r.Socket)`, never `r.Gx` or `r.TryGx`")
	checkAnchors(t, "gx-go-tests/SKILL.md", "through the in-process client, not the CLI binary")
	checkAnchors(t, "gx-to-tickets/writer.md", "names no CLI invocation")
	checkAnchors(t, "../.ai/index.md", "`testutil.MustGitExported`", "`testutil.RepoLog`", "`testutil.TempEmptyBareRepo`")
	checkAnchors(t, "gx-go-tests/SKILL.md", "A shared test helper that runs git is a spawn too")
}

// Each portable Go test rule has one home, the Go tests skill. The index keeps the gx helpers.
func TestPortableGoRulesLiveInGoTestsSkill(t *testing.T) {
	checkAnchors(t, "../.ai/index.md", "skills/gx-go-tests/SKILL.md", "skills/gx-test-guidelines/SKILL.md",
		"shortTempDir", "cmdtest.ShortTempDir", "servertest", "scripts/proc-cap", "GX_PROC_HEADROOM", "800", "`$PWD/scripts/proc-cap`", "path must be absolute")
	checkAnchors(t, "gx-go-tests/SKILL.md", "connect: invalid argument")
	index := normalizeSpace(readFile(t, "../.ai/index.md"))
	for _, gone := range []string{"t.TempDir", `-exec "$PWD/scripts/proc-cap"`} {
		if strings.Contains(index, gone) {
			t.Errorf("../.ai/index.md still holds %q", gone)
		}
	}
	checkAnchors(t, "gx-go-tests/SKILL.md", "## Test state", "## Socket paths", "## Clocks",
		"## Real machine state", "## Fakes on idle paths")
}

func TestPortableTestSkillsHoldNoGxOnlyText(t *testing.T) {
	files := map[string]string{}
	for _, dir := range portableTestSkills {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
				continue
			}
			path := filepath.Join(dir, e.Name())
			files[path] = readFile(t, path)
		}
	}
	for _, hit := range gxOnlyTextHits(files) {
		t.Error(hit)
	}
}

func TestClosingSkillsJudgeOnlySliceStories(t *testing.T) {
	checkAnchors(t, "gx-code-review/SKILL.md",
		"## Slice stories",
		"Only the Slice's own stories must be complete",
		`A later Slice's stories are never "missing"`,
		"pure refactor Slice against its tickets and its one line",
	)
	checkVerifyEpicAnchors(t,
		"gx tickets slices show",
		"`design:` line",
		"after the last Slice",
	)
}

func TestPortableSkillGuardCatchesBadInput(t *testing.T) {
	bad := "run `gx brief go-test ./x`\nthen gx check\nsee scripts/proc-cap\nsee .ai/index.md\nuse gx-only-e2es\nset GOMAXPROCS"
	got := gxOnlyTextHits(map[string]string{"bad.md": bad})
	for _, want := range []string{"bad.md:1: gx command", "bad.md:2: gx command", "bad.md:3:", "bad.md:4:", "bad.md:5:", "bad.md:6:"} {
		found := false
		for _, h := range got {
			found = found || strings.HasPrefix(h, want)
		}
		if !found {
			t.Errorf("no hit starting %q in %v", want, got)
		}
	}
	good := "load gx-playwright-tests and gx-test-review.\nThe gx server is not a command line.\nGX Check and gx."
	// "gx server" matches by design: a lowercase word after "gx" reads as a command.
	if got := gxOnlyTextHits(map[string]string{"good.md": good}); len(got) != 1 || !strings.HasPrefix(got[0], "good.md:2:") {
		t.Errorf("good text hits = %v, want only line 2", got)
	}
}
