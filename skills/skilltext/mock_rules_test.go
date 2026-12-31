package skilltext

import (
	"strings"
	"testing"
)

// checkAnchors fails for each phrase missing from the file, ignoring whitespace differences.
var checkAnchors = CheckAnchors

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
			"](MOCK-TERMINAL.md)",
			"A later decision wins on behaviour",
			"gx skips the `Mock states:` units",
			"## Projects without the gx fixture",
			"`skipped: no gx fixture`",
			"`pnpm run <script>`",
			"Never pipe `gx brief` or `gx check` into `tail`, `head` or `cut`",
			"\"Fixture-unrenderable states\" in `webui/e2e/CATALOG.md`",
			"record it `unchecked` under `## Spec deviations` and finish without asking",
			"It does not block `finished`",
			"The repair compares the whole state, also the parts the ticket does not list",
			"Run the repair with a shell time limit of 600000 ms",
			"A refused run lists the differences that still need a proof",
			"a state the ticket does not check",
			"a state that cannot be run or does not open",
			"a state with no difference",
			"a part the mock hides or doubles, unless the Person removed it",
			"a part that a later open ticket or unfinished epic builds",
			"A time length, a clock time and a date are not compared",
		}},
		{"terminal mock check", "gx-ui-check/MOCK-TERMINAL.md", []string{
			"fresh general-purpose subagent", "never a fork", "run the steps inline",
			"Record its result lines as returned", "[tool names table](../gx-local-tracker.md#tool-names)",
			"[data-mock-state=<s>] [data-mock-part=<p>]",
			"`[data-mock-state=<s>]`",
			"device scale factor 1",
			"Start the fixture scenario as [FIXTURE.md](FIXTURE.md) says, with `gxfixture start`",
			"go run ./testutil/gxfixture start --stable-root <scenario>",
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
			"Do not edit UI files (webui sources, CSS, markup) while a mock check runs",
			"Never run the check in the background while you keep editing",
			"Style the built page from the mock's CSS before the first check",
			"Re-run the check after the last UI edit",
			"A `fail` line makes `mockcheck` exit 1", "`mockcheck: N pass, N fail, N unchecked`",
			"unchecked mock is broken", "`gx-follow-up`",
			"--terminal --unshowable", "one follow-up", "naming the mock file, state and part",
			"rg -o 'data-mock-(part|state)=", "is not in the mock",
			"by `[data-mock-part=<p>]`",
			"Never inject attributes or styles into the built page",
			"Whole-state check",
			"mock state with no parts",
			"the files directly in `mocks`, never `picks`",
		}},
		{"ui check fixture start", "gx-ui-check/FIXTURE.md", []string{
			"go run ./testutil/gxfixture start [--hold] <scenario>",
			"go run ./testutil/gxfixture gx <scenario|pid> <gx arguments>",
			"600000 ms",
			"`eval \"$(...)\"`",
			"env <scenario|pid> --show-secrets",
			"`gxfixture gx <scenario|pid> server logs`",
			"**In Codex**, run every `gxfixture` and `playwright-cli` command escalated",
			"`-tags gxfixture`",
			"`--mock-dir <path>`",
			"`PLAYWRIGHT_BROWSERS_PATH`",
			"Resolve `gx tickets root` before any `cd`",
			"`cookie_name`",
			"accepted only through the committed config",
		}},
		{"browser open rules", "gx-playwright-cli/SKILL.md", []string{
			"from that repo's root",
			"`playwright-cli open --browser=chromium`",
			"Never follow the `npx` hint",
			"`playwright-cli install-browser ...`",
			"`ls ~/Library/Caches/ms-playwright`",
		}},
		{"prototype UI open", "gx-prototype/UI.md", []string{
			"](../gx-playwright-cli/SKILL.md#open-parameters)",
		}},
		{"prototype mock open", "gx-prototype/MOCK.md", []string{
			"](../gx-playwright-cli/SKILL.md#open-parameters)",
		}},
		{"ui check browser", "gx-ui-check/SKILL.md", []string{
			"worktree root",
			"`playwright-cli install-browser ...`",
			"`--ignore-certificate-errors` to `browser.launchOptions.args`",
			"](FIXTURE.md)",
			"`gxfixture gx <scenario|pid> ...`",
			"env <pid> --show-secrets)\"",
			"In Codex, run both escalated",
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
			"](../gx-ui-check/MOCK-TERMINAL.md)",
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
			"`press:<key>`", "`type:<text>`", "`fail:<text>`",
			"render check", "gx mock save", "gx mock shot",
			"one approval card per mock", "small choices the Agent made",
			"`type: yes-no`", "one answer picks the layout", "`recommended` is the option `id`",
			"approves and asks for a fix is an approval", "with no new card",
			"does not approve gets a new card", "Store nothing before an approval",
			"what changed and why",
			"#### Pick file", "`gx mock save <states.json> --out <pick file> --switcher`",
			"`<root>/<map-slug>/mocks/picks/<NN>-<slug>-<round>.html`",
			"#### Named states and controls", "at each width",
			"is in the stored mock", "send a new approval card",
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
		{"design mock states and controls", "gx-design/SKILL.md", []string{
			"](../gx-prototype/UI.md#named-states-and-controls)",
		}},
		{"wayfinder", "gx-wayfinder/SKILL.md", []string{
			"\"Store the approved mock\" step in [UI.md](../gx-prototype/UI.md)",
		}},
		{"to-spec", "gx-to-spec/SKILL.md", []string{
			"**Mock states** list",
			"`$(gx tickets root)/<map-slug>/mocks/<NN>-<slug>.html`",
			"Each entry stands alone", "First-draft check",
			"the files directly in `mocks`, never `picks`",
			"how to reach the state",
			"the literal text `**Mock states**`",
		}},
		{"to-tickets mock parts", "gx-to-tickets/mock-parts.md", []string{
			"a ticket that blocks every ticket that checks the state", "`gx tickets mock clicks <addr>",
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
			"[gx-ui-check/MOCK-TERMINAL.md](../gx-ui-check/MOCK-TERMINAL.md)",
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

func TestFixTicketsMockIdsComeFromTheMock(t *testing.T) {
	checkAnchors(t, "gx-to-tickets/fix-tickets.md", "(`data-mock-state`) is never a part id (`data-mock-part`)",
		`rg -o 'data-mock-(state|part)="[^"]*"' <mock file> | sort -u`, "`rg -n '^#+ ' <spec file>`")
	checkAnchors(t, "gx-to-tickets/mock-parts.md", "](fix-tickets.md#mock-ids-and-spec-headings)")
	checkAnchors(t, "gx-code-review/SKILL.md", "](../gx-to-tickets/fix-tickets.md#mock-ids-and-spec-headings)")
}

// The gate is enforced by gx: the skill text explains how to settle a state.
func TestMockGateSkillText(t *testing.T) {
	for _, path := range []string{"gx-implement/mock-check.md", "gx-ui-check/MOCK-CHECK.md"} {
		checkAnchors(t, path, "Run the mock check yourself", "never skip it for budget or time",
			"before you tried the setup steps (`gxfixture start`, `gx mock shot`)")
	}
	checkAnchors(t, "gx-implement/stuck.md", `--premise-rejected "<reason>"`, `unit: "<state> | <part>"`,
		"mock-approve <addr> --question")
	checkAnchors(t, "gx-implement/SKILL.md", "state that is not in the mock", `unit: "<state>"`,
		"missing or empty mock file, name the file")
	checkAnchors(t, "gx-implement/mock-check.md", "gx tickets mock add", "gx tickets mock hand-over",
		"gx tickets mock check", "gx tickets mock repair", "--open-differences", "A fail does not block",
		"A terminal fail blocks until every difference is approved", "`test-setup.ts`) does not bind a result")
	checkAnchors(t, "gx-ui-check/MOCK-TERMINAL.md", "A terminal fail blocks until every difference is approved",
		`unit: "<state>"`)
	checkAnchors(t, "gx-ui-check/MOCK-CHECK.md", "## Web mocks", "gx tickets mock check <addr>",
		"gx tickets mock clicks", "gx tickets mock repair", "gx tickets add --parent <id> --open-differences",
		"refuses a touch state", "Ask nothing about a part the mock cannot show")
	checkAnchors(t, "gx-tracker-questions.md", "a part the mock cannot show")
	for _, path := range []string{"gx-implement/SKILL.md", "gx-implement/mock-check.md", "gx-implement/stuck.md", "gx-ui-check/MOCK-CHECK.md", "gx-ui-check/MOCK-TERMINAL.md", "gx-verify-epic/SKILL.md", "gx-verify-epic/collect-and-lone.md"} {
		text := normalizeSpace(readFile(t, path))
		for _, g := range []string{`difference: "<state>`, "every Mock row is `pass` or an approved `fail`", "each unapproved `fail`"} {
			if strings.Contains(text, normalizeSpace(g)) {
				t.Errorf("%s still has %q", path, g)
			}
		}
	}
	checkAnchors(t, "gx-tracker-forking.md", "checked at least one inherited mock state")
	checkAnchors(t, "gx-tracker-forking.md",
		"copies the original's unsettled mock states", "--no-mock-check", "unless the fork body has a `## Recovery plan`", "gx tickets mock hand-over <parent> mock-review --note")
	for _, path := range []string{"gx-to-tickets/writer.md", "gx-to-tickets/fix-tickets.md"} {
		if text := normalizeSpace(readFile(t, path)); strings.Contains(text, "Parts this ticket builds:") {
			t.Errorf("%s still has the old parts line", path)
		}
	}
	checkAnchors(t, "gx-to-tickets/SKILL.md", "List a state only in the ticket that builds what makes it visible")
	for path, gone := range map[string][]string{
		"gx-implement/SKILL.md":      {"each option carries one key"},
		"gx-implement/stuck.md":      {"each option carries one key"},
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

// The child inherits only recorded results, so they are recorded before it is created.
func TestMockResultsRecordedBeforeChild(t *testing.T) {
	text := normalizeSpace(readFile(t, "gx-implement/forking.md"))
	_, fork, _ := strings.Cut(text, "## Finish a tiny remainder, or fork")
	fork, _, _ = strings.Cut(fork, "## When the fork guard")
	record := strings.Index(fork, "gx tickets mock add")
	if record < 0 || record > strings.Index(fork, "gx tickets add <epic> --parent") {
		t.Error("forking.md does not record mock results before it creates the child")
	}
}

// An Agent hears about the hand-over before the step that creates a child.
func TestMockHandOverNamedBeforeChild(t *testing.T) {
	for path, step := range map[string]string{
		"gx-implement/forking.md":    "**Create the follow-up ticket(s)**",
		"gx-tracker-forking.md":      "gx tickets add <epic>",
		"gx-implement/mock-check.md": "[fork](forking.md)",
		"gx-tracker-questions.md":    "",
	} {
		text := normalizeSpace(readFile(t, path))
		at := strings.Index(text, "mock-review --note")
		if at < 0 || (step != "" && at > strings.Index(text, step)) {
			t.Errorf("%s does not name the hand-over before %q", path, step)
		}
		if !strings.Contains(text, "second follow-on in a row that checked none") {
			t.Errorf("%s does not say when the hand-over applies", path)
		}
	}
	if n := strings.Count(readFile(t, "gx-implement/mock-check.md"), "mock-review --note"); n < 2 {
		t.Errorf("gx-implement/mock-check.md names the hand-over %d times, want both bullets", n)
	}
	checkAnchors(t, "gx-tracker-questions.md", "removing an approved part (`unit:` key)",
		"a mock file that is missing or has no content", "a whole screen that is not in the mock",
		"a terminal difference", "rejected premise")
	checkAnchors(t, "gx-ui-check/MOCK-CHECK.md", "**A whole screen is not in the mock.**")
}

func TestMockGateVerifyAndPlannerText(t *testing.T) {
	checkAnchors(t, "gx-verify-epic/SKILL.md", "`handed to the mock review` is no finding and gets no fix ticket")
	checkAnchors(t, "gx-verify-epic/collect-and-lone.md",
		"## Mock check", "gx tickets ask", "makes it reachable")
	checkAnchors(t, "gx-to-tickets/fix-tickets.md", "`<mock file>, <state>, <width>, parts: <parts>`")
	for _, path := range []string{
		"gx-verify-epic/SKILL.md", "gx-verify-epic/collect-and-lone.md", "gx-verify-epic/part-body.md",
		"gx-ui-check/MOCK-CHECK.md", "gx-ui-check/MOCK-TERMINAL.md", "gx-to-tickets/SKILL.md", "gx-to-tickets/writer.md", "gx-to-tickets/fix-tickets.md",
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

// gx writes the state and fixture lines of a Mock check, and hand-in refuses a
// writer file that repeats them.
func TestWriterTemplateHoldsOnlyWriterParts(t *testing.T) {
	_, rest, opened := strings.Cut(readFile(t, "gx-to-tickets/writer.md"), "\n<ticket-template>\n")
	template, _, closed := strings.Cut(rest, "\n</ticket-template>\n")
	if !opened || !closed {
		t.Fatal("gx-to-tickets/writer.md has no <ticket-template> block")
	}
	if !strings.Contains(template, "### Styling facts") {
		t.Error("ticket template lacks the Styling facts heading")
	}
	for _, bad := range []string{"<mock file>, <state>, <width>", "Fixture scenario:"} {
		if strings.Contains(template, bad) {
			t.Errorf("ticket template holds %q, which gx writes", bad)
		}
	}
	for _, section := range []string{"## Test seams", "## Where to look"} {
		if !strings.Contains(template, section+"\n\n### Details\n") {
			t.Errorf("ticket template has no Details subsection under %q", section)
		}
	}
}

func TestMockCheckFixtureCheckPrecedesSteps(t *testing.T) {
	// The ship gate (`gx brief go-test -run ShipGate ./mockcapture`) passes, so MOCK-CHECK may use the look helper.
	checkAnchors(t, "gx-ui-check/MOCK-TERMINAL.md", "gx mock look <mock> --out <dir>", "pass helper <dir>/look.tsv", "\n## Steps")
	text := readFile(t, "gx-ui-check/MOCK-CHECK.md")
	fixture := strings.Index(text, "[ -d testutil/gxfixture ]")
	link := strings.Index(text, "](MOCK-TERMINAL.md)")
	if fixture < 0 || link < 0 || fixture > link {
		t.Errorf("gx-ui-check/MOCK-CHECK.md: fixture check at %d must precede the terminal steps link at %d", fixture, link)
	}
	for _, moved := range []string{"\n## Steps", "\n## Run the check in a subagent"} {
		if strings.Contains(text, moved) {
			t.Errorf("gx-ui-check/MOCK-CHECK.md still has %q", moved)
		}
	}
	// A web mock ticket never reads the terminal file, so its section must not point there.
	_, web, _ := strings.Cut(text, "\n## Web mocks")
	web, _, _ = strings.Cut(web, "\n## ")
	for _, banned := range []string{"subagent", "steps below", "MOCK-TERMINAL"} {
		if strings.Contains(normalizeSpace(web), banned) {
			t.Errorf("gx-ui-check/MOCK-CHECK.md: the web mock section has %q", banned)
		}
	}
	checkAnchors(t, "gx-ui-check/MOCK-CHECK.md", "`--mock-label` is no longer used")
	// The repair takes the unlisted parts too, so a ticket needs no result for them.
	if strings.Contains(normalizeSpace(text), "Every part of the state needs a pass or a fail") {
		t.Error("gx-ui-check/MOCK-CHECK.md still asks for a pass or a fail on every part")
	}
	if n := strings.Count(text, "[ -d testutil/gxfixture ]"); n != 1 {
		t.Errorf("gx-ui-check/MOCK-CHECK.md: %d no-fixture sections, want 1", n)
	}
}

// A link alone was skipped by parent agents, so the brief list holds a copy of the block.
func TestMockCheckBriefCarriesShellBlock(t *testing.T) {
	_, block, _ := strings.Cut(readFile(t, "gx-shell-rules.md"), "\n## Short block\n")
	_, block, _ = strings.Cut(block, "\n```text\n")
	block, _, closed := strings.Cut(block, "\n```\n")
	if !closed {
		t.Fatal("gx-shell-rules.md has no text fence under Short block")
	}
	if !strings.Contains(readFile(t, "gx-ui-check/MOCK-TERMINAL.md"), "\n```text\n"+block+"\n```\n") {
		t.Error("gx-ui-check/MOCK-TERMINAL.md does not hold the shell rules short block as gx-shell-rules.md has it")
	}
	checkAnchors(t, "gx-ui-check/MOCK-TERMINAL.md", "the shell rules short block below", "paste it into the brief as is")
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

func TestMockPageLines(t *testing.T) {
	for _, path := range []string{"gx-to-tickets/writer.md", "gx-to-tickets/fix-tickets.md"} {
		checkAnchors(t, path, "`page (<state>): <page name>`", "scenario's `pages`", "click")
	}
	checkAnchors(t, "gx-ui-check/MOCK-CHECK.md", "`page (<state>): <page name>`", "Never loop over session ids",
		"`data-mock-part` hook", "a verify ticket never edits code", "playwright-cli run-code", "waitFor()",
		"follow-up message to the same sub-agent")
	checkAnchors(t, "gx-ui-check/FIXTURE.md", "`design_<address>`", "`session_<name>`")
}

// The clicks command is already anchored with the mock review's other commands.
func TestMockReviewReadsTheNotesFirst(t *testing.T) {
	checkAnchors(t, "gx-mock-review/SKILL.md", "`## Notes for the mock review`",
		"Read the notes first", "run the check again before you write the groups")
}

func TestPrototypeLogicHasNoStoreStep(t *testing.T) {
	text := readFile(t, "gx-prototype/LOGIC.md")
	for _, banned := range []string{"Store the approved mock", "data-mock-", "/mocks/"} {
		if strings.Contains(text, banned) {
			t.Errorf("gx-prototype/LOGIC.md has %q", banned)
		}
	}
}
