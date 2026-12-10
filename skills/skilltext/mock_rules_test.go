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
		{"implement", "gx-implement/SKILL.md", []string{
			"## Mock check",
			"](../gx-ui-check/MOCK-CHECK.md)",
			"does not read `MOCK-CHECK.md`",
			"$(gx tickets root)/<map-slug>/mocks/",
			"`gx tickets epic design <ticket's epic address>`",
			"blocks `finished`",
			"A `pass` needs a PNG read that returned an image",
			"Skipping the check is never a question to ask a person",
			"## Spec deviations",
			"`gx tickets ask`",
			"Read the mock HTML styling for the parts you build before you write any code",
			"Run the mock check before the final `gx check`, not after it",
			"`data-mock-part=\"<p>\"`",
			"Never inject it at check time",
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
		}},
		{"wayfinder", "gx-wayfinder/SKILL.md", []string{
			"\"Store the approved mock\" step in [UI.md](../gx-prototype/UI.md)",
		}},
		{"to-spec", "gx-to-spec/SKILL.md", []string{
			"**Mock states** list",
			"`$(gx tickets root)/<map-slug>/mocks/<NN>-<slug>.html`",
			"Each entry stands alone",
		}},
		{"design spec step", "gx-design/spec.md", []string{
			"`<root>/<map-slug>/mocks/`",
		}},
		{"design review steps", "gx-design/review.md", []string{
			"`<root>/<map-slug>/mocks/`",
		}},
		{"design amend", "gx-design/amend-spec.md", []string{
			"Mock states line",
		}},
		{"design rubric", "gx-design/review-rubric.md", []string{
			"point elsewhere for its surfaces or lists",
		}},
		{"to-tickets writer", "gx-to-tickets/writer.md", []string{
			"## Mock check",
			"- Mock file: `<full path>`",
			"### Styling facts",
			"one line per part",
			"colours, casing, placement, tokens",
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
			"`pass`, `fail`, `unchecked`",
			"A missing mock file named by a Mock states line is an `unchecked` line plus a finding",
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

func TestMockCheckOmitsLookHelper(t *testing.T) {
	for _, path := range []string{"gx-ui-check/MOCK-CHECK.md", verifyEpicMain} {
		text := normalizeSpace(readFile(t, path))
		for _, banned := range []string{"gx mock look", "look helper"} {
			if strings.Contains(text, banned) {
				t.Errorf("%s contains %q before the ship gate passes", path, banned)
			}
		}
	}
}

func TestMockCheckFixtureCheckPrecedesSteps(t *testing.T) {
	text := readFile(t, "gx-ui-check/MOCK-CHECK.md")
	fixture := strings.Index(text, "[ -d testutil/gxfixture ]")
	steps := strings.Index(text, "\n## Steps")
	if fixture < 0 || steps < 0 || fixture > steps {
		t.Errorf("gx-ui-check/MOCK-CHECK.md: fixture check at %d must precede the Steps heading at %d", fixture, steps)
	}
	checkAnchors(t, "gx-ui-check/MOCK-CHECK.md", "`unchecked` with a reason counts as checked for the finish gate")
	if n := strings.Count(text, "[ -d testutil/gxfixture ]"); n != 1 {
		t.Errorf("gx-ui-check/MOCK-CHECK.md: %d no-fixture sections, want 1", n)
	}
}

func TestPrototypeLogicHasNoStoreStep(t *testing.T) {
	text := readFile(t, "gx-prototype/LOGIC.md")
	for _, banned := range []string{"Store the approved mock", "data-mock-", "/mocks/"} {
		if strings.Contains(text, banned) {
			t.Errorf("gx-prototype/LOGIC.md has %q", banned)
		}
	}
}
