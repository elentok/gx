package skilltext

import (
	"strings"
	"testing"
)

// checkAnchors fails for each phrase missing from the file, ignoring whitespace differences.
func checkAnchors(t *testing.T, path string, wants ...string) {
	t.Helper()
	text := normalizeSpace(readFile(t, path))
	for _, want := range wants {
		if !strings.Contains(text, normalizeSpace(want)) {
			t.Errorf("%s lacks %q", path, want)
		}
	}
}

// The estimate table lives in gx (`verify-plan --table`), not in the skill.
func TestToTicketsHasNoEstimateTable(t *testing.T) {
	for _, path := range []string{"gx-to-tickets/SKILL.md", "gx-to-tickets/publishing.md"} {
		text := normalizeSpace(readFile(t, path))
		for _, gone := range []string{"Web flow run", "the same table"} {
			if strings.Contains(text, gone) {
				t.Errorf("%s still has %q", path, gone)
			}
		}
	}
	checkAnchors(t, "gx-to-tickets/publishing.md", "verify-plan", "--plan", "--table")
}

func TestMockRulesAnchors(t *testing.T) {
	cases := []struct {
		name  string
		path  string
		wants []string
	}{
		{"mock check", "gx-ui-check/MOCK-CHECK.md", []string{
			"fresh general-purpose subagent", "never a fork", "run the steps inline",
			"Record its result lines as returned", "[tool names table](../gx-local-tracker.md#tool-names)",
			"[data-mock-state=<s>] [data-mock-part=<p>]",
			"`[data-mock-state=<s>]`",
			"device scale factor 1",
			"Start the fixture scenario as [FIXTURE.md](FIXTURE.md)",
			"A later decision wins on behaviour",
			"gx mock save", "gx mock shot",
			"`gx tickets epic design <ticket's epic address>`",
			"Never start `python3 -m http.server` yourself",
			"Resolve the mock directory first",
			"gx skips the `Mock states:` units",
			"never set `allowUnrestrictedFileAccess`",
			"from inside the repo worktree",
			"`--filename` an absolute path",
			"`<state>-<part>-built.png`",
			"empty result means the state is unchecked",
			"`pass`, `fail`",
			"After the first empty read of a state, stop",
			"Never write `pass` for a state whose PNGs you did not see",
			"go run ./testutil/mockcheck/cmd <file>",
			"`<state>: pass <mock.png> <built.png> | <mock selector> | <built selector>`",
			"the state is `unchecked` with that reason, never `pass`",
			"prints one line per image it validated",
			"## Projects without the gx fixture",
			"`skipped: no gx fixture`",
			"`pnpm run <script>`",
			"unchecked mock is broken", "`gx-follow-up`",
			"rg -o 'data-mock-(part|state)=", "is not in the mock",
			"Never pipe `gx brief` or `gx check` into `tail`, `head` or `cut`",
			"by `[data-mock-part=<p>]`",
			"Never inject attributes or styles into the built page",
			"Whole-state check",
			"mock state with no parts",
			"\"Fixture-unrenderable states\" in `webui/e2e/CATALOG.md`",
			"record it `unchecked` under `## Spec deviations` and finish without asking",
			"It does not block `finished`",
			"the files directly in `mocks`, never `picks`",
		}},
		{"ui check fixture start", "gx-ui-check/FIXTURE.md", []string{
			"go run ./testutil/gxfixture [--hold] <scenario>",
			"`-tags gxfixture`",
			"`--mock-dir <path>`",
			"`PLAYWRIGHT_BROWSERS_PATH`",
			"Resolve `gx tickets root` before any `cd`",
			"`cookie_name`",
		}},
		{"ui check browser", "gx-ui-check/SKILL.md", []string{
			"](FIXTURE.md)",
			"`playwright-cli -s=<browser_session>",
			"`waitUntil: \"domcontentloaded\"`",
			"`nextTotpCode()`",
			"## 0. Preflight the browser",
			"open about:blank",
			"Never retry with the sandbox disabled on your own",
		}},
		{"implement", "gx-implement/mock-check.md", []string{
			"## Mock check",
			"](../gx-ui-check/MOCK-CHECK.md)",
			"does not read `MOCK-CHECK.md`",
			"$(gx tickets root)/<map-slug>/mocks/",
			"`gx tickets epic design <ticket's epic address>`",
			"gx refuses `finished` while a state is unsettled",
			"A `pass` needs a PNG read that returned an image",
			"Skipping the check is never a question to ask a person",
			"`gx tickets ask`",
			"Read the mock HTML styling for the parts you build before you write any code",
			"Run the mock check before the final `gx check`, not after it",
			"`data-mock-part=\"<p>\"`",
			"Never inject it at check time",
			"the files directly in `mocks`, never `picks`",
		}},
		{"catalog", "../webui/e2e/CATALOG.md", []string{
			"## Fixture-unrenderable states",
			"`dev-mode` `running`",
		}},
		{"prototype", "gx-prototype/UI.md", []string{
			"### 5a. Store the approved mock",
			"`<root>/<map-slug>/mocks/<NN>-<slug>.html`",
			"`data-mock-state=\"<name>\"`",
			"`data-mock-width=\"<px>\"`",
			"`data-mock-part=\"<kebab-name>\"`",
			"render check", "gx mock save", "gx mock shot",
			"one approval card per mock", "small choices the Agent made",
			"`type: yes-no`", "one answer picks the layout", "`recommended` is the option `id`",
			"approves and asks for a fix is an approval", "with no new card",
			"does not approve gets a new card", "Store nothing before an approval",
			"what changed and why",
			"#### Pick file", "`gx mock save <states.json> --out <pick file> --switcher`",
			"`<root>/<map-slug>/mocks/picks/<NN>-<slug>-<round>.html`",
			"A new round writes a new file",
			"No pick file is overwritten or deleted while the map exists",
			"[hosted page limits](MOCK.md#check-a-page-under-the-hosted-limits) with a mobile device profile",
			"`gx files url <pick file>`",
			"only the chosen version and no switcher",
		}},
		{"design mock card exception", "gx-design/asking.md", []string{
			"## The mock approval card", "](../gx-prototype/UI.md#5-hand-it-over)",
		}},
		{"grilling mock card exception", "gx-grilling/SKILL.md", []string{
			"](../gx-design/asking.md#the-mock-approval-card)",
			"[Final review card](../gx-design/final-review.md#the-card)",
		}},
		{"wayfinder", "gx-wayfinder/SKILL.md", []string{
			"\"Store the approved mock\" step in [UI.md](../gx-prototype/UI.md)",
		}},
		{"to-spec", "gx-to-spec/SKILL.md", []string{
			"**Mock states** list",
			"`$(gx tickets root)/<map-slug>/mocks/<NN>-<slug>.html`",
			"Each entry stands alone", "First-draft check",
			"the files directly in `mocks`, never `picks`",
		}},
		{"design spec step", "gx-design/spec.md", []string{
			"`<root>/<map-slug>/mocks/`",
			"the files directly in `mocks`, never `picks`",
		}},
		{"design review steps", "gx-design/review.md", []string{
			"`<root>/<map-slug>/mocks/`",
			"the files directly in `mocks`, never `picks`",
		}},
		{"design amend", "gx-design/amend-spec.md", []string{
			"Mock states line",
		}},
		{"design rubric", "gx-design/review-rubric.md", []string{
			"point elsewhere for its surfaces or lists", "names a fixture that does not exist",
			"`<root>/<map-slug>/mocks/`",
			"the files directly in `mocks`, never `picks`",
		}},
		{"to-tickets writer", "gx-to-tickets/writer.md", []string{
			"## Mock check",
			"### Styling facts",
			"one line per part",
			"colours, casing, placement, tokens",
			"the files directly in `mocks`, never `picks`",
		}},
		{"to-tickets publishing", "gx-to-tickets/publishing.md", []string{
			"gx tickets verify-plan <project:slice-epic> --plan <file>",
			"verify-plan --table` prints the estimates",
			"`### Styling facts`",
			"**Verify acceptance criteria must apply.**",
			"no acceptance criterion that cannot apply to the epic's project",
		}},
		{"to-tickets", "gx-to-tickets/SKILL.md", []string{
			"## Mock check",
			"add 14000 to `expected_context_window` per mock state",
			"at most 4 mock states per implement ticket",
			"never list a fixture-unrenderable state",
			"checks the first 4 states",
			"writer adds `### Styling facts`",
			"No `testutil/gxfixture`: plan no mock units",
			"**Never publish person-only work.**",
			"`## Person-only checks`",
			"`gx tickets section --append <project:epic> \"Person-only checks\" -`",
		}},
		{"verify-planning", "gx-to-tickets/verify-planning.md", []string{
			"**Human-only stories.**",
			"`needs_human: true`",
			"`## What to verify`",
			"`unchecked, needs human`",
			"`## Person-only checks`",
			"`[ -d testutil/gxfixture ]` fails from the repo root, list no `scenario` and no `mock_states`",
		}},
		{"verify-epic", verifyEpicMain, []string{
			"**Mock states lines.**",
			"[gx-ui-check/MOCK-CHECK.md](../gx-ui-check/MOCK-CHECK.md)",
			"estimate from `gx tickets verify-plan --table`",
			"A missing mock file is a finding with a fix ticket",
			"makes it reachable",
			"`gx tickets mock add <addr> --terminal",
			"`gx tickets mock check <addr>`",
			"never settles a verify row",
			"`## Mock approvals`",
			"**Human-only stories.**",
			"`- Story <n>: unchecked, needs human`",
			"`## Person-only checks`",
			"`gx tickets section --append <project:epic> \"Person-only checks\" -`",
			"`gx tickets show <epic> --section \"Person-only checks\"`",
			"Never run `gx tickets ask` for them",
			"`## Verification blocks`",
			"`[ -d testutil/gxfixture ]` fails from the repo root, start no gx server",
			"Without `testutil/gxfixture` (step 2), skip the list",
			"Without `testutil/gxfixture` (step 2), skip the flow-catalog mapping",
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.path == verifyEpicMain {
				checkVerifyEpicAnchors(t, tc.wants...)
			} else {
				checkAnchors(t, tc.path, tc.wants...)
			}
		})
	}
}

// The gate is enforced by gx: the skill text explains how to settle a state.
func TestMockGateSkillText(t *testing.T) {
	checkAnchors(t, "gx-implement/stuck.md", `--premise-rejected "<reason>"`, `unit: "<state> | <part>"`,
		"mock-approve <addr> --question")
	checkAnchors(t, "gx-implement/mock-check.md", "gx tickets mock add", "gx tickets mock hand-over",
		"gx tickets mock check", "gx tickets mock repair", "--open-differences", "A fail does not block",
		"A terminal fail blocks until every difference is approved")
	checkAnchors(t, "gx-ui-check/MOCK-CHECK.md", "A terminal fail blocks until every difference is approved")
	checkAnchors(t, "gx-ui-check/MOCK-CHECK.md", "## Web mocks", "gx tickets mock check <addr>",
		"gx tickets mock clicks", "gx tickets mock repair", "gx tickets add --parent <id> --open-differences",
		"refuses a touch state")
	for _, path := range []string{"gx-implement/SKILL.md", "gx-implement/mock-check.md", "gx-implement/stuck.md", "gx-ui-check/MOCK-CHECK.md", "gx-verify-epic/SKILL.md", "gx-verify-epic/collect-and-lone.md"} {
		text := normalizeSpace(readFile(t, path))
		for _, g := range []string{`difference: "<state>`, "every Mock row is `pass` or an approved `fail`", "each unapproved `fail`"} {
			if strings.Contains(text, normalizeSpace(g)) {
				t.Errorf("%s still has %q", path, g)
			}
		}
	}
	checkAnchors(t, "gx-tracker-forking.md", "checked at least one inherited mock state")
	checkAnchors(t, "gx-tracker-forking.md",
		"copies the original's unsettled mock states", "--no-mock-check", "unless the fork body has a `## Recovery plan`", "`gx tickets ask`")
	for _, path := range []string{"gx-to-tickets/writer.md", "gx-to-tickets/fix-tickets.md"} {
		if text := normalizeSpace(readFile(t, path)); strings.Contains(text, "Parts this ticket builds:") {
			t.Errorf("%s still has the old parts line", path)
		}
	}
	checkAnchors(t, "gx-to-tickets/SKILL.md", "List a state only in the ticket that builds what makes it visible")
	for path, gone := range map[string][]string{
		"gx-implement/mock-check.md": {"never report `finished`", "still blocks `finished`", "A difference kept on purpose goes under"},
		"gx-tracker-forking.md":      {"records nothing about what it forked"},
	} {
		text := normalizeSpace(readFile(t, path))
		for _, g := range gone {
			if strings.Contains(text, g) {
				t.Errorf("%s still has %q", path, g)
			}
		}
	}
}

func TestMockGateVerifyAndPlannerText(t *testing.T) {
	checkAnchors(t, "gx-verify-epic/collect-and-lone.md",
		"## Mock check", "gx tickets ask", "makes it reachable")
	checkAnchors(t, "gx-to-tickets/writer.md", "`<mock file>, <state>, <width>, parts: <parts>`")
	checkAnchors(t, "gx-to-tickets/fix-tickets.md", "`<mock file>, <state>, <width>, parts: <parts>`")
	for _, path := range []string{
		"gx-verify-epic/SKILL.md", "gx-verify-epic/collect-and-lone.md", "gx-verify-epic/part-body.md",
		"gx-ui-check/MOCK-CHECK.md", "gx-to-tickets/SKILL.md", "gx-to-tickets/writer.md", "gx-to-tickets/fix-tickets.md",
	} {
		text := normalizeSpace(readFile(t, path))
		for _, banned := range []string{
			"verified add <addr> --unit '<unit key>' --verdict unchecked --note 'no gx fixture",
			"mock `unchecked` is accepted",
			"A difference listed in the epic's `## Spec deviations` is not a finding",
			"is an `unchecked` line plus a finding",
		} {
			if strings.Contains(text, banned) {
				t.Errorf("%s still has %q", path, banned)
			}
		}
		for line := range strings.SplitSeq(readFile(t, path), "\n") {
			if strings.Contains(line, "verified add") && strings.Contains(line, "--mock-label") {
				t.Errorf("%s pairs `verified add` with `--mock-label`: %q", path, line)
			}
		}
	}
}

func TestMockCheckFixtureCheckPrecedesSteps(t *testing.T) {
	// The ship gate (`gx brief go-test -run ShipGate ./mockcapture`) passes, so MOCK-CHECK may use the look helper.
	checkAnchors(t, "gx-ui-check/MOCK-CHECK.md", "gx mock look <mock> --out <dir>", "pass helper <dir>/look.tsv")
	text := readFile(t, "gx-ui-check/MOCK-CHECK.md")
	fixture := strings.Index(text, "[ -d testutil/gxfixture ]")
	steps := strings.Index(text, "\n## Steps")
	if fixture < 0 || steps < 0 || fixture > steps {
		t.Errorf("gx-ui-check/MOCK-CHECK.md: fixture check at %d must precede the Steps heading at %d", fixture, steps)
	}
	checkAnchors(t, "gx-ui-check/MOCK-CHECK.md", "`--mock-label` is no longer used")
	if n := strings.Count(text, "[ -d testutil/gxfixture ]"); n != 1 {
		t.Errorf("gx-ui-check/MOCK-CHECK.md: %d no-fixture sections, want 1", n)
	}
}

// A look finding fixed inline is re-shot in the same ticket, or it is not fixed inline.
func TestVerifyCollectInlineVisualFix(t *testing.T) {
	checkAnchors(t, "gx-verify-epic/collect-and-lone.md",
		"**Visual inline fix.**", "re-shoots that Mock state at its width", "revert the inline edit and open a fix ticket",
		"`unchecked` (never `pass`, never \"fail, fixed inline\" as a final state)", "needs re-check in round N+1",
		"opens Round N+1 with a part that re-shoots it, within the round cap",
		"never say \"every story passes\", \"all passing\"", "list those rows by name",
		"follows the table rule above, not a clean round")
}

func TestPrototypeLogicHasNoStoreStep(t *testing.T) {
	text := readFile(t, "gx-prototype/LOGIC.md")
	for _, banned := range []string{"Store the approved mock", "data-mock-", "/mocks/"} {
		if strings.Contains(text, banned) {
			t.Errorf("gx-prototype/LOGIC.md has %q", banned)
		}
	}
}
