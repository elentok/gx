package skilltext

import (
	"strings"
	"testing"
)

var inlinedSummaryFormat = []string{
	"](../gx-local-tracker.md#iteration-summaries)",
	"`gx tickets summary add <addr>",
	"--did", "--went-wrong", "--decisions", "--left", "--red-first",
	"`Did`, `Went wrong`, `Decisions`, `Left`, `Red-first`",
}

var editOnlyRule = []string{"`sed -i`", "Write the file first", "one command per call"}

func TestVerifyEpicHandWrittenFollowOnParts(t *testing.T) {
	text := normalizeSpace(readFile(t, verifyEpicCollect))
	const link = "](#write-follow-on-parts-by-hand)"
	if !strings.Contains(text, "### Write follow-on parts by hand") {
		t.Errorf("%s lacks the hand-written part instructions", verifyEpicCollect)
	}
	for _, section := range []struct{ start, end string }{
		{"**Cap-stop leftovers.**", "**Checks that cannot pass as written.**"},
		{"**Next round.**", "**Round cap.**"},
	} {
		_, rest, _ := strings.Cut(text, section.start)
		body, _, found := strings.Cut(rest, section.end)
		if !found || !strings.Contains(body, link) {
			t.Errorf("%s lacks %q in %s", verifyEpicCollect, link, section.start)
		}
	}
}

func TestCheckRulesAnchors(t *testing.T) {
	cases := []struct {
		name  string
		path  string
		wants []string
	}{
		{"coding checklist", "gx-simple-code.md", []string{
			"Write the least code that works", "1. Code this project already has.", "Never cut:",
			"say so in one line of the report you already write",
		}},
		{"checklist in implement", "gx-implement/SKILL.md", []string{"](../gx-simple-code.md)"}},
		{"checklist in subagent brief", "gx-subagent-build.md", []string{"Paste the whole of [gx-simple-code.md](gx-simple-code.md)"}},
		{"checklist in merge fix brief", "gx-merge/SKILL.md", []string{"[gx-simple-code.md](../gx-simple-code.md), pasted whole"}},
		{"checklist in conflict fixes", "gx-resolving-merge-conflicts/SKILL.md", []string{"](../gx-simple-code.md)"}},
		{"checklist in CI fixes", "gx-ci-fix/SKILL.md", []string{"](../gx-simple-code.md)"}},
		{"checklist in final check fix", "gx-verify-epic/collect-and-lone.md", []string{"](../gx-simple-code.md)"}},
		{"failing tests", "gx-failing-tests.md", []string{
			"3 times", "git merge-base", "`gx brief <tool> --base <target> ...`", "flake", "pre-existing failure", "branch fault",
			"30 changed lines or fewer in at most 2 files", "](gx-follow-up/SKILL.md)", "--check-failures",
			"More than 10 failing tests", "## Many failures at once", "one grouped follow-up", "--workers=2",
			"touches", "child tickets", "`gx tickets ask`", "verify ticket", "`gx brief failures", "`guards.log`",
			"new on the branch",
		}},
		{"ui-check build order and repo path", "gx-ui-check/FIXTURE.md", []string{
			"only when the build is missing or stale", "Never run a web build in parallel with a Go test", "`repo`",
		}},
		{"index links fixture start", "../.ai/index.md", []string{"`skills/gx-ui-check/FIXTURE.md`"}},
		{"verify-epic links fixture start", verifyEpicMain, []string{"](../gx-ui-check/FIXTURE.md)"}},
		{"verify-epic passes on seen results", verifyEpicMain, []string{
			"confirm each expected result", "observed in this session", "`unchecked`, and the note names that result",
		}},
		{"verify-epic follow-on parts", verifyEpicCollect, []string{
			"gx tickets verify-parts", "corrected", "](part-body.md#the-verify-part-body)",
		}},
		{"to-tickets names fixture start", "gx-to-tickets/writer.md", []string{"`skills/gx-ui-check/FIXTURE.md`"}},
		{"mock-check web build", "gx-ui-check/MOCK-TERMINAL.md", []string{"needs a stop and a new `start`"}},
		{"route change in implement", "gx-implement/SKILL.md", []string{
			"Changing or removing a route or URL pattern", "`rg` the old pattern", "handed to a named later ticket",
		}},
		{"route change in writer checks", "gx-to-tickets/writer-checks.md", []string{
			"**Changed routes**", "a route or URL pattern", "never listed under \"Should pass unchanged\"",
		}},
		{"index server route verb", "../.ai/index.md", []string{"`--json`", "`gx brief go-test -run '^TestRouteTableHasCLIVerbs$' ./cmd`"}},
		{"new route in implement", "gx-implement/SKILL.md", []string{`"Adding a server route"`}},
		{"new route in writer checks", "gx-to-tickets/writer-checks.md", []string{"verb and tests in the criteria"}},
		{"verify-epic files flakes", "gx-verify-epic/collect-and-lone.md", []string{
			"**Flakes.**", "[gx-follow-up](../gx-follow-up/SKILL.md), unattended", "`load flake`", "address of its follow-up",
		}},
		{"implement slow suite", "gx-implement/SKILL.md", []string{"**Slow suite.**", "more than 2 minutes", "new or affected cases", "once, at the end"}},
		{"writer checks slow suite", "gx-to-tickets/writer-checks.md", []string{"**Slow suites**", "not whole before the change"}},
		{"implement whole slow package", "gx-implement/SKILL.md", []string{
			"even when the ticket text asks for the whole package", "green run meets the criterion", "only the tests of the changed behaviour",
		}},
		{"ticket writing slow package", "gx-ticket-writing.md", []string{"whole run of a slow package", "more than 2 minutes"}},
		{"writer slow package", "gx-to-tickets/writer.md", []string{"whole run of a slow package", "over 2 minutes"}},
		{"index slow packages", "../.ai/index.md", []string{"`./server/prflow`", "`./server/merge`", "`-timeout 600s`"}},
		{"flake tickets", "gx-flake-tickets.md", []string{"`uptime`", "shared state", "`-run '^TestX$' -count=20`"}},
		{"repeat-run forms", "gx-test-guidelines/SKILL.md", []string{
			"## Repeat runs", "`-count=20`", "`--repeat 20`", "`--parallel M`", "at most 4", "`--repeat-each 20`", "new or rewritten flows", "shell loop",
		}},
		{"repeat-run link in implement", "gx-implement/SKILL.md", []string{"](../gx-test-guidelines/SKILL.md#repeat-runs)"}},
		{"repeat-run link in tdd", "gx-tdd/SKILL.md", []string{"](../gx-test-guidelines/SKILL.md#repeat-runs)"}},
		{"repeat-run link in failing tests", "gx-failing-tests.md", []string{"](gx-test-guidelines/SKILL.md#repeat-runs)"}},
		{"repeat-run link in flake tickets", "gx-flake-tickets.md", []string{"](gx-test-guidelines/SKILL.md#repeat-runs)"}},
		{"flake tickets test-health", "gx-flake-tickets.md", []string{"test-health", "seen again"}},
		{"flake tickets in follow-up", "gx-follow-up/SKILL.md", []string{"](../gx-flake-tickets.md)"}},
		{"flake tickets in to-tickets", "gx-to-tickets/writer.md", []string{"](../gx-flake-tickets.md)"}},
		{"implement", "gx-implement/SKILL.md", []string{
			"](../gx-failing-tests.md)", "`gx check`",
			"A red-first run names one test (one `-t` name or `-run` pattern), not all new tests.",
		}},
		{"implement blocked sibling", "gx-implement/stuck.md", []string{
			"`gx tickets block <addr> --on <addr>`", "Revert uncommitted changes first", "Never report a commitless finish for it",
		}},
		{"archived epics are read-only in the writer file", "gx-to-tickets/writer.md", []string{
			"Archived epics are read-only", "its own `## Spec deviations` section", "never asks the agent to unarchive",
		}},
		{"archived epics are read-only in the tracker layout", "gx-local-tracker.md", []string{"Archived epics are read-only"}},
		{"bump marks release runs", "gx-bump/SKILL.md", []string{"GX_CHECK_ORIGIN=release"}},
		{"implement blockers block", "gx-implement/SKILL.md", []string{"**Blockers** block", "blocker's recorded state wins"}},
		{"implement guards kind", "gx-implement/SKILL.md", []string{
			"`gx check --kind format,lint,guards` after each batch of edits and before running tests",
			"rewrites files", "does not replace the required changed-file `gx check`",
		}},
		{"implement narrow rerun", "gx-implement/SKILL.md", []string{
			"rerun `gx check --kind typecheck,lint` until it passes", "does not replace the full check",
			"a parameter that must stay but is unused with `_`",
		}},
		{"implement red guards", "gx-implement/red-checks.md", []string{"`guards failed`", "`gx check --tests-on-red-guards`"}},
		{"implement known failures", "gx-implement/red-checks.md", []string{"--known-failures", "--check-failures", "Both flags need a recorded failed run", "a file the ticket touched or a count it raised"}},
		{"implement follow-up batch", "gx-implement/follow-up-tickets.md", []string{
			"# Tickets made from follow-ups", "`## Follow-ups`", "`### From <address>`", "`Judged commit:`", "`Files:`",
			"changes made to those files since that commit", "already fixed", "evidence", "at least one commit per follow-up",
			"[commitless finish](SKILL.md#check-the-diff-against-the-ticket)",
		}},
		{"implement known red", "gx-implement/red-checks.md", []string{"gx tickets follow-up search", "\"known red\" line", "`project:epic/ID`"}},
		{"implement failure log", "gx-implement/SKILL.md", []string{"`gx brief failures <log> <test>`", "`guards.log`"}},
		{"implement follow-up route", "gx-implement/SKILL.md", []string{"](../gx-follow-up/SKILL.md)"}},
		{"progress skill", "gx-progress/SKILL.md", []string{
			"`gx agent progress start <step>... [--replace]`", "`gx agent progress step <step> [--detail <text>]`",
			"`gx agent progress skip <step>`", "`gx agent progress stop <reason>`", "`gx agent progress finish`",
			"1-12 steps", "1-40 characters", "at most 120 characters", "A markdown link gives the label",
		}},
		{"index go run", "../.ai/index.md", []string{"`go run . <cmd>`"}},
		{"index guard list", "../.ai/index.md", []string{"size, sleep, env, old-word, Playwright and setstate guards"}},
		{"index server check time", "../.ai/index.md", []string{"`./server` tests alone take about 4 minutes"}},
		{"index webui typecheck", "../.ai/index.md", []string{"no `typecheck` pnpm script"}},
		{"to-tickets go run", "gx-to-tickets/writer.md", []string{"go run ."}},
		{"to-tickets no live server", "gx-to-tickets/writer.md", []string{"never acts on the live server", "Name a fixture server, or leave the step out"}},
		{"fix tickets no live server", "gx-to-tickets/fix-tickets.md", []string{"never acts on the live server", "Name a fixture server, or leave the step out"}},
		{"index fixture recipe", "../.ai/index.md", []string{"`go run ./testutil/gxfixture start <scenario>`", "600000 ms", "escalated from the start", "Never run a server command that acts on the live server"}},
		{"verify-epic fixture start and stop", verifyEpicMain, []string{"go run ./testutil/gxfixture start <scenario>", "`gxfixture stop <pid>`", "600000 ms", "escalated from the start"}},
		{"verify-epic collect fixture stop", verifyEpicCollect, []string{"`gxfixture stop <pid>`"}},
		{"implement red run helper", "gx-implement/SKILL.md", []string{"`gx brief go-test --against <target> -run '^TestX$' ./pkg`", "exit 1 is the red run"}},
		{"implement edit-only", "gx-implement/SKILL.md", []string{"Follow the [Shell rules](../gx-shell-rules.md)", "give `rg` a path"}},
		{"code-review edit-only", "gx-code-review/SKILL.md", []string{"file edit (Edit) or file write (Write) only", "`sed -i`", "`cat >`", "Write the file first"}},
		{"verify edit-only", "gx-verify/SKILL.md", editOnlyRule},
		{"merge edit-only", "gx-merge/SKILL.md", editOnlyRule},
		{"resolving-merge-conflicts edit-only", "gx-resolving-merge-conflicts/SKILL.md", editOnlyRule},
		{"ui-check edit-only", "gx-ui-check/SKILL.md", editOnlyRule},
		{"mock-check edit-only", "gx-ui-check/MOCK-CHECK.md", []string{"Follow the [Shell rules](../gx-shell-rules.md)", "write a file and pipe it"}},
		{"mock-check bounded search", "gx-ui-check/MOCK-TERMINAL.md", []string{"`rg -o '.{0,80}PATTERN.{0,80}' <mock>`"}},
		{"follow-up edit-only", "gx-follow-up/SKILL.md", editOnlyRule},
		{"flake tickets edit-only", "gx-flake-tickets.md", editOnlyRule},
		{"verify-epic edit-only", verifyEpicMain, editOnlyRule},
		{"to-tickets edit-only", "gx-to-tickets/SKILL.md", editOnlyRule},
		{"design edit-only", "gx-design/SKILL.md", editOnlyRule},
		{"design amends with Edit", "gx-design/amend-spec.md", []string{"Amend the spec with a file edit (Edit), never by regenerating it through a script"}},
		{"to-spec edit-only", "gx-to-spec/SKILL.md", editOnlyRule},
		{"research edit-only", "gx-research/SKILL.md", editOnlyRule},
		{"code-review shared diff", "gx-code-review/SKILL.md", []string{
			"### Shared review file", "scratchpad", "### Size gate", "50 changed lines",
			"`rules.md`", "Read rules.md first and follow it", "Never type those rules into a prompt yourself",
			"gx tickets review-bundle <project:epic>", "`deviations.md`", "`tickets-<n>.md`",
			"`review skills:` lines",
		}},
		{"code-review ticket digests", "gx-code-review/SKILL.md", []string{
			"M comes from `index.md`", "digest's range", "(../gx-to-tickets/fix-tickets.md)",
		}},
		{"to-tickets fix ticket add command", "gx-to-tickets/fix-tickets.md", []string{
			"gx tickets add <epic> --parent <id> --slug <slug> --type implement --blocked-by <ids> --expected-context-window <tokens> --body -",
			"one call per ticket", "consultant's verified facts",
		}},
		{"fix tickets claim lint on add", "gx-to-tickets/fix-tickets.md", []string{"`--allow-claim-misses`", "claim lint"}},
		{"code-review per-area files, spec path and coverage", "gx-code-review/SKILL.md", []string{
			"at most 32 KB and under 2000 lines", "several chunks", "`offset` and `limit`", "listed under `Not read:`", "`gx tickets epic design <epic address>`", "`Covered:", "Spec reviewed N of M code-changing tickets", "Covered: <addresses reviewed> of <R> code-changing tickets", "`<R>` is the ticket count of that range", "`<M>` is only the epic total", "tickets with no commit, left out of M", "left-out list", "must be in a `Covered:` line", "`implement` tickets plus their fix children", "`gx tickets root`", "**deferred**, never **approved**",
		}},
		{"code-review range diffs", "gx-code-review/SKILL.md", []string{
			"`range-<n>-<area>-<m>.diff`", "`late-tickets.md`", "each chunk of its own scope in full",
		}},
		{"code-review reads before the report", "gx-code-review/SKILL.md", []string{
			"All reads come first and the report write comes last",
			"A diff read after the write is listed under `Not read:`",
			"the chunk is read only in part",
			"A chunk never opened is listed under `Not read:`",
			"Finish every read before you write the report",
		}},
		{"code-review report files", "gx-code-review/SKILL.md", []string{
			"### Report files", "Reply with the report path", "`Covered:` and `Not read:`",
			"verdict lines", "report file paths",
			"`cr-quality-<skill>.md`", "`cr-spec-<range>.md`",
			"never starts with `report`, `summary`, `findings` or `analysis`",
			"the refused-write fallback are in `rules.md`",
			"save that reply to the assigned path with a file write (Write), unchanged",
			"the one exception to \"Do not read the reviewer reports yourself\"",
			"Reply with the whole result as text",
		}},
		{"code-review shared rules text", "../cmd/ticketsreview/review_rules.md", []string{
			"verify a suspicion", "Open verify tickets own test gaps", "no open verify ticket covers that story",
			"finished through its own finish gate", "Do not run `gx check`", "do not claim the merged branch is green",
			"Do not rerun a test this prompt lists as already run", "`gx brief go-test -run <Test> <pkg>`", "`gx brief -C <web dir> vitest <paths>`",
			"Never use a raw `go test`", "never pipe or `tail`", "`gx brief failures <log> <test>`",
			"`###` or deeper", "`### Quality / <skill-name>` or `### Spec / <range>`",
			"the one exception to a reviewer skill's \"You only read. Do not edit files\"",
			"If the write is refused, do not retry under another name and do not write through the shell",
			"Reply with the whole result as text", "`Not read: <diff files, or none>`", "`Covered: <addresses reviewed> of <R> code-changing tickets`",
		}},
		{"research refused write", "gx-research/SKILL.md", []string{
			"## For the caller", "## For the researcher", "start no subagent",
			"If the write is refused, do not retry under another name and do not write through the shell",
			"save that reply to the path with a file write (Write), unchanged",
		}},
		{"design refused review write", "gx-design/review.md", []string{
			"`design-review-1.md` (new)", "`design-review-2.md` (new)", "## Review file rule",
			"If the write is refused, do not retry under another name and do not write through the shell",
			"save that reply to the step's review file with a file write (Write), unchanged",
			"## Live database rule", "[live database rule](#live-database-rule)",
			"Never open a live `.db` file", "`sqlite3 -readonly <copy>`", "`-wal` and `-shm`", "Copy once per run",
		}},
		{"spec writer fact checks", "gx-design/spec.md", []string{`"not measured"`, "named Person step or UI action"}},
		{"amend fact checks", "gx-design/amend-spec.md", []string{
			"rewritten or added story", "a named Person step or UI action exists in today's code"}},
		{"gx-to-spec fact checks", "gx-to-spec/SKILL.md", []string{"A measured number", "A named Person step or UI action"}},
		{"rubric fact checks", "gx-design/review-rubric.md", []string{
			"measured number with no fresh source", "named Person step or UI action with no claim"}},
		{"design refused pass write", "gx-design/claims.md", []string{
			"save that text to the pass path with a file write (Write), unchanged",
		}},
		{"claim checker refused write", "gx-design/claim-check.md", []string{
			"If the write is refused, do not retry under another name and do not write through the shell",
			"Reply with the whole pass file text",
			"Never open a live `.db` file", "`sqlite3 -readonly <copy>`", "`-wal` and `-shm`",
			"the one allowed write besides the pass file", "copy once per run",
			"A schema alone is `not verified`", "contradicts is `wrong`",
		}},
		{"evolve report files", "gx-evolve/SKILL.md", []string{
			"`###` or deeper", "Reply with the report path", "`Not read: <digests, or none>`", "`joined.md`",
			"verdict lines",
			"`evolve-ticket-<id>.md`",
			"never starts with `report`, `summary`, `findings` or `analysis`",
			"If the write is refused, do not retry under another name and do not write through the shell",
			"save that reply to the assigned path with a file write (Write), unchanged",
			"Reply with the whole result as text",
		}},
		{"code-review subagent test rules", "gx-code-review/SKILL.md", []string{
			"names the command, the result and the log path", "Give it the `rules.md` path", "the same as the Quality and Spec subagents",
		}},
		{"code-review rg path rule", "gx-code-review/SKILL.md", []string{
			"Give `rg` an explicit path", "`rg PATTERN .`", "is not a path", "Run one search per call",
			"It also gets the rg path rule",
		}},
		{"code-review follow-up target", "gx-code-review/SKILL.md", []string{
			"real project name", "[routing test](../gx-tracker-follow-ups.md#follow-ups)", "Never write the word `project`", "category unchanged", "Never replace them",
		}},
		{"code-review target is a project name", "gx-code-review/SKILL.md", []string{
			"The target is only the project name: no colon, no epic part", "never\n  `gx:unified-composer-impl-2`", "An epic address is never a target",
			"the project is the part before the\ncolon",
		}},
		{"code-review repo-root claims", "gx-code-review/SKILL.md", []string{
			"each entry is the repo-root path, a colon, then one\n  symbol", "never a bare file name or a path cut at a\n  subdirectory",
		}},
		{"fix tickets repo-root claims", "gx-to-tickets/fix-tickets.md", []string{
			"Each entry is the repo-root path, a colon, then one symbol", "never a bare file name or a path cut at a subdirectory",
			"reads this guide before it writes the first body",
		}},
		{"follow-up epic address target", "gx-follow-up/SKILL.md", []string{
			"`project:epic` (it contains a\n   colon) is an epic address", "take the part before the colon as the named project", "apply the routing test. Unattended, never ask",
		}},
		{"research worktree per researcher", "gx-research/SKILL.md", []string{
			"## Worktree per researcher", "`research/<name>` with the same suffix", "fails with `already exists`", "never reuses, or force-removes",
			"`git worktree remove <path>`", "The research branch stays", "never `--force` silently", "`git worktree list --porcelain` to the researcher's own path",
		}},
		{"code-review verification items", "gx-code-review/SKILL.md", []string{"\"Verification item N\""}},
		{"code-review bug reachability", "gx-code-review/SKILL.md", []string{
			"entry point", "call chain", "gates", "contradicting test", "`unverified`",
		}},
		{"code-review consultant body files", "gx-code-review/SKILL.md", []string{
			"ready-to-file **body file**", "for each deferred group", "Pipe it in unchanged", "never retype or rewrite it",
			"`## Source`", "`## Problem`", "`## Evidence`", "`## Suggested fix`",
		}},
		{"fix tickets body from consultant file", "gx-to-tickets/fix-tickets.md", []string{
			"comes from the consultant's file", "pipe it in unchanged",
		}},
		{"commitless ticket with no commit out of M", "gx-code-review/SKILL.md", []string{
			"so does a commitless `implement` ticket with no trailer commit", "is not in M or N and is never re-dispatched",
		}},
		{"tdd", "gx-tdd/SKILL.md", []string{"](../gx-failing-tests.md)"}},
		{"verify", "gx-verify/SKILL.md", []string{
			"gx check --staged", "`0`: pass", "`1`: fail", "`2`: could not run", "`3`: no applicable checks",
		}},
		{"verify single e2e flow", "gx-verify/SKILL.md", []string{
			"gx brief -C <web dir> playwright <file> <flow numbers>", "`--all`", "`pnpm` e2e script", "`gx agent guard-bash`",
		}},
		{"index pnpm e2e refused", "../.ai/index.md", []string{
			"`gx agent guard-bash` refuses `pnpm e2e` and `pnpm run e2e`",
			"brief builds a missing `webui/dist`, and the e2e global setup rebuilds a stale one",
			"Do not run `make web-build` before `gx brief playwright`",
			"use `gx brief web-build` instead of an ad hoc `pnpm build`",
		}},
		{"merge", "gx-merge/SKILL.md", []string{"gx check --since <target>", "](../gx-failing-tests.md)", "A fix subagent runs `gx check --since <target> --kind guards` after each batch of edits", "put the real target name in place of `<target>` in its prompt", "`guards failed`", "`gx check --since <target> --tests-on-red-guards`"}},
		{"merge branch faults", "gx-merge/SKILL.md", []string{
			"### Guard failure", "Fix guards after rebase onto <target>", "A mechanical move is not a design choice",
			"### Fixing a failing test", "whatever the size", "changes a test expectation", "## Spec deviations",
			"`gx tickets section --append <addr> \"Spec deviations\" -`",
			"### When to ask", "two designs", "raising any limit", "adding an exemption", "fails on trunk too",
		}},
		{"merge target guard failure", "gx-merge/SKILL.md", []string{
			"Fix guards also failing on <target>", "separate commit", "`gx tickets follow-up search`",
			"`gx tickets section --append <addr> Evidence -`", "](../gx-tracker-questions.md)", "```gx-question",
			"answer only after the fix is on the target",
		}},
		{"merge flake rule", "gx-merge/SKILL.md", []string{
			"Fix the flake only when the branch changed that test file", "`gx tickets close <addr> --reason fixed --note <note>`",
			"Close it before the fix is on <target>", "any follow-ups closed",
		}},
		{"merge regenerate commands", "gx-merge/SKILL.md", []string{
			"### Regenerate command", "own output names a command", "the change is mechanical", "run it without asking",
			"in the report", "allowlist entry",
		}},
		{"merge markdown-only rerun", "gx-merge/SKILL.md", []string{
			"### Rerun after a fix commit",
			"A fix is **Markdown-only** when every file changed since the commit that the last check run covered is a Markdown file (extension `md`)",
			"all fix commits made since that run", "`git diff --name-only <commit> HEAD`",
			"A fix is **test-only** when every file changed since that commit is a Go test file (name ends in `_test.go`) or a Markdown file, and at least one is a Go test file",
			"Any other fix reruns all checks from the start with `gx check --since <target>`",
			"testdata and fixture files, and web test files", "After a test-only fix, run these and nothing else",
			"`gx check --since <target> --kind guards,format,lint,typecheck`",
			"commit the rewrite on the rebased branch and judge the rerun again",
			"**Each changed package, whole:**", "run `gx brief go-test` on that directory",
			"only a test that opens, walks, parses or embeds files counts",
			"[Markdown-only, test-only or package-scoped](#rerun-after-a-fix-commit)",
			"`gx check --since <target> --kind guards`",
			"**The tests that failed**, through `gx brief`",
			"**The tests that read the changed files.**", "each changed file name and for its directory names",
			"**Anything not yet passed:**", "`gx check --since <target> --kind <kinds>`",
		}},
		{"merge package-scoped rerun", "gx-merge/SKILL.md", []string{
			"A fix is **package-scoped** when every file changed since that commit is a Go file (test or not)",
			"the changed packages or in packages that import them", "keep the full rerun",
			"After a package-scoped fix, run these and nothing else",
			"each in-repo package that imports one of them", "A non-test fix can break an importer",
			"at most once more, at the end", "red outside the changed packages and their importers",
			"does not repeat a rerun that a fix subagent already ran on the same commit",
		}},
		{"merge triage stops at verdict", "gx-merge/SKILL.md", []string{
			"That verdict is final", "no more repeat runs (`-count`, `--repeat`)", "no root-cause work",
			"returns at once with one verdict per test", "`branch 3/3 passed`",
			"`gx tickets follow-up search <test name>`", "Three runs can miss a branch",
			"The parent does not repeat the triage runs after the verdict",
		}},
		{"implement no-confirm", "gx-implement/stuck.md", []string{
			"the ticket itself allows a fallback", "could be answered with \"agree\"",
			"your own diff causes", "before raising a limit", "gx refuses `finished` while a [Mock check](SKILL.md#mock-check) state is unsettled",
		}},
		{"verify-epic", verifyEpicMain, []string{
			"gx check --full", "](../gx-failing-tests.md)", "git merge-base main HEAD", "playwright --base main", "pre-existing, <addr of the follow-up>",
		}},
		{"verify-epic inline fix", verifyEpicMain, []string{
			"**Findings.**", "1. Edit the code. 2. Rerun the check that failed.",
			"3. Run `gx check` on the changed files: no `--full`, no `--kind`", "600000 ms",
			"4. Commit everything", "5. Report `finished`", "needs another `gx check` before its commit",
			"Never ask a person to accept an unchecked inline fix", "revert it and open a fix ticket",
		}},
		{"verify-epic unchecked search", verifyEpicMain, []string{
			"Before `unchecked` or \"does not exist\" for a flow, test or step", "for a note that moved the step",
			"search the e2e files and tests for the story's step text", "not only the flow name", "Read the matching test",
			"Only when both found nothing", "name what you searched",
		}},
		{"verify-epic no other runs during background check", verifyEpicMain, []string{
			"start no other test, build or e2e run", "Do not `sleep` and poll",
		}},
		{"tracker slow check", "gx-local-tracker.md", []string{
			"### A check that outlasts the shell limit", "Do not run it again", "Wait for the completion notice",
			"Read the output", "start no other test, build or e2e run",
		}},
		{"implement slow check", "gx-implement/SKILL.md", []string{"](../gx-local-tracker.md#a-check-that-outlasts-the-shell-limit)"}},
		{"verify slow check", "gx-verify/SKILL.md", []string{"](../gx-local-tracker.md#a-check-that-outlasts-the-shell-limit)"}},
		{"verify-epic slow check", verifyEpicMain, []string{"](../gx-local-tracker.md#a-check-that-outlasts-the-shell-limit)"}},
		{"verify-epic look fix mock check", verifyEpicMain, []string{
			"look or layout", "`## Mock check` section", "mock path plus the width",
		}},
		{"verify-epic verified", verifyEpicMain, []string{
			"### Verified section", "`## Verified`", "`- <story> — <verdict> @ <commit>`", "equals the current HEAD",
			"gx tickets verified add <addr>", "gx tickets mock add",
			"ends with its own record command", "Run the block's own record command before you read the next story",
		}},
		{"verify-epic fixture gx and bulk record", verifyEpicMain, []string{
			"`gxfixture gx <scenario|pid> ...`", "never the `gx` on PATH", "--units 1-10,13", "never cite a test you did not run in this session",
		}},
		{"verify-epic part body fixture gx and bulk record", "gx-verify-epic/part-body.md", []string{
			"`gxfixture gx <scenario|pid> ...`", "never the `gx` on PATH", "--units 1-10,13", "never cite a test you did not run in this session",
			"Mock states units stay single", "they never go in `--units`", "`gx tickets mock add`",
		}},
		{"verify-epic part scenario and pass rule", verifyEpicMain, []string{
			"uses a scenario named in its ticket", "the one its story needs", "did not read or verify",
		}},
		{"verify-epic collect fixture gx", "gx-verify-epic/collect-and-lone.md", []string{
			"`gxfixture gx <scenario|pid> ...`", "never the `gx` on PATH", "never cite a test you did not run in this session",
		}},
		{"verify-epic blocked preconditions", verifyEpicMain, []string{
			"### Blocked preconditions", "short timeout", "`- Story <n>: unchecked, blocked: <reason>`",
			"gx tickets show <epic> --section Results`", "unchanged blocker",
		}},
		{"verify-epic copied table", verifyEpicMain, []string{
			"Write your own final `## Table` before you open", "gx copies your table", "Only a lone cap stop",
		}},
		{"verify-epic pass last, fail first", verifyEpicMain, []string{
			"only after every check in its Verification entry or shared block has run and none is red",
			"A red check is recorded in the next call", "`fail` for each story whose entry or block names it",
			"replaces an earlier verdict", "no `pass` for that story until the rerun ends",
		}},
		{"verify-epic red flow recorded before sorting", verifyEpicCollect, []string{
			"`## Results` as a finding in the next call, before you sort it", "](SKILL.md#4-run-and-record)",
			"`not sorted yet`", "sort those lines first", "a flake is `pass` with the flake note",
			"`unchecked`, naming the follow-up",
		}},
		{"to-tickets runnable script", "gx-to-tickets/writer-checks.md", []string{"runnable script", "run it once"}},
		{"implement unrunnable script", "gx-implement/SKILL.md", []string{"script your ticket ships"}},
		{"iteration summaries", "gx-local-tracker.md", []string{
			"## Iteration summaries", "`Did`, `Went wrong`, `Decisions`, `Left`, `Red-first`", "labelled `gx`", "never blocks finishing",
			"`gx tickets block <addr> --on <addr>`",
		}},
		{"implement iteration summaries", "gx-implement/SKILL.md", inlinedSummaryFormat},
		{"implement red-first quote", "gx-implement/SKILL.md", []string{"`yes: <the failing assertion line>`"}},
		{"iteration summaries context overrun", "gx-local-tracker.md", []string{"above 2x `expected_context_window`", "`--overrun`", "what cost the tokens"}},
		{"implement context overrun", "gx-implement/SKILL.md", []string{"above 2x `expected_context_window`", "`--overrun`", "what cost the tokens"}},
		{"verify-epic iteration summaries", verifyEpicMain, inlinedSummaryFormat},
		{"merge iteration summaries", "gx-merge/SKILL.md", inlinedSummaryFormat},
		{"code-review iteration summaries", "gx-code-review/SKILL.md", inlinedSummaryFormat},
		{"research", "gx-research/SKILL.md", []string{
			"`gx check`", "## Map research", "`research/<name>`", "push that branch", "Open no PR", "no remote, or when the push fails",
			"never a temporary worktree path", "docs-only commit elsewhere skips it",
			"`git show <branch>:<path> > <scratchpad file>`", "then opens that file with Read", "Do not print the file to the shell",
			"This redirect is allowed", "second-level headings", "without the `##` marks", "`origin/<branch>`",
		}},
		{"design research branch read", "gx-design/spec.md", []string{
			"`git show <branch>:<path> > <scratchpad file>`", "opens that file with Read", "Never print the file to the shell",
			"`origin/<branch>`",
		}},
		{"design ticket research branch read", "gx-design/ticket.md", []string{
			"`git show <branch>:<path> > <scratchpad file>`", "`origin/<branch>`",
		}},
		{"wayfinder research branch read", "gx-wayfinder/SKILL.md", []string{
			"`git show <branch>:<path> > <scratchpad file>`", "open that file with Read", "never print it to the shell",
			"this redirect is allowed", "`origin/<branch>`",
		}},
		{"tdd red-first allowed no openings", "gx-tdd/SKILL.md", []string{
			"`premise rejected`, `interrupted` or `test-only`", "a partial red is not a `no:` case",
		}},
		{"implement red-first allowed no openings", "gx-implement/SKILL.md", []string{
			"`premise rejected`, `interrupted` or `test-only`", "any other partial red is refused",
		}},
		{"shared shell rules block", "gx-shell-rules.md", []string{
			"## Short block", "Never pipe `gx brief` or `gx check` into `tail`, `head` or `cut`",
			"`sed -i`", "Use Edit or Write", "`rg PATTERN .`", "`gx config show`",
		}},
		{"shell rules linked from implement", "gx-implement/SKILL.md", []string{"](../gx-shell-rules.md)"}},
		{"shell rules linked from verify", "gx-verify/SKILL.md", []string{"](../gx-shell-rules.md)"}},
		{"shell rules linked from verify part body", "gx-verify-epic/part-body.md", []string{"](../gx-shell-rules.md)"}},
		{"shell rules linked from collect", "gx-verify-epic/collect-and-lone.md", []string{"](../gx-shell-rules.md)"}},
		{"shell rules linked from design", "gx-design/SKILL.md", []string{"](../gx-shell-rules.md)"}},
		{"shell rules in design review prompt", "gx-design/review.md", []string{"short block of [gx-shell-rules.md](../gx-shell-rules.md)"}},
		{"shell rules in spec writer brief", "gx-design/spec.md", []string{"short block of [gx-shell-rules.md](../gx-shell-rules.md)"}},
		{"shell rules in claim-check prompt", "gx-design/claims.md", []string{"short block of [gx-shell-rules.md](../gx-shell-rules.md)"}},
		{"shell rules in code-review prompts", "gx-code-review/SKILL.md", []string{"short block of [gx-shell-rules.md](../gx-shell-rules.md)"}},
		{"shell rules in merge prompts", "gx-merge/SKILL.md", []string{"short block of [gx-shell-rules.md](../gx-shell-rules.md)"}},
		{"merge fix subagent commit and rename rules", "gx-merge/SKILL.md", []string{"commits only after", "never joins a check and `git commit` with `;`", "`gopls rename`", "one Edit per file", "never `perl -pi`"}},
		{"merge subagents run Go tests through gx brief", "gx-merge/SKILL.md", []string{"run Go tests with `gx brief go-test`", "`gx brief sort-failure`", "never a raw `go test`"}},
		{"shell rules in research prompt", "gx-research/SKILL.md", []string{"short block of [gx-shell-rules.md](../gx-shell-rules.md)"}},
		{"shell rules in subagent build brief", "gx-subagent-build.md", []string{"short block of [gx-shell-rules.md](gx-shell-rules.md)"}},
		{"subagent build uses the worker tier", "gx-subagent-build.md", []string{"pass the output of `gx agent model worker`"}},
		{"subagent build linked from implement-subagent", "gx-implement-subagent/SKILL.md", []string{"](../gx-subagent-build.md)"}},
		{"subagent build linked from small-task", "gx-small-task/SKILL.md", []string{"](../gx-subagent-build.md)"}},
		{"small-task unlinks before removal", "gx-small-task/SKILL.md", []string{
			"run `gx agents link-worktree --clear` and then\n`gx server cleanup-remove",
		}},
		{"small-task question cards", "gx-small-task/SKILL.md", []string{
			"round format of\n[gx-grilling](../gx-grilling/SKILL.md). Never use AskUserQuestion",
			"body lists the plan steps as a numbered list",
		}},
		{"small-task progress", "gx-small-task/SKILL.md", []string{
			"](../gx-progress/SKILL.md)",
			"`gx agent progress start Grilling Worktree Plan Build Check <last> --small-task <delivery> --replace`",
			"`<delivery>` is `merge` for `Merge` and `pr` for `\"Open PR\"`", "`\"Open PR\"`",
			"`gx agent progress step Grilling`", "`gx agent progress step Worktree`", "`gx agent progress step Plan`",
			"`gx agent progress step Build`", "`gx agent progress step Check`", "`gx agent progress step Merge`",
			"`gx agent progress step \"Open PR\"`", "`gx agent progress skip Plan`",
			"`gx agent progress stop \"<reason>\"`", "`gx agent progress finish`",
			"\"2 of 4: Add the settings page\"", "\"Fix 1 of 2\"", "`[PR #<number> <title>](<url>)`",
		}},
		{"shell rules in writer", "gx-to-tickets/writer.md", []string{"](../gx-shell-rules.md)"}},
		{"shell rules linked from investigate", "gx-investigate/SKILL.md", []string{"](../gx-shell-rules.md)"}},
		{"shell rules linked from follow-up", "gx-follow-up/SKILL.md", []string{"](../gx-shell-rules.md)"}},
		{"shell rules in mock check", "gx-ui-check/MOCK-CHECK.md", []string{"](../gx-shell-rules.md)"}},
		{"shell rules in fixture", "gx-ui-check/FIXTURE.md", []string{"](../gx-shell-rules.md)"}},
		{"shell rules in tracker conventions", "gx-local-tracker.md", []string{"[gx-shell-rules.md](gx-shell-rules.md)"}},
		{"implement red-first before the first edit", "gx-implement/SKILL.md", []string{
			"3. Every new test needs a red run on the old code before the change is written",
			"`premise rejected`, `interrupted` or `test-only`; gx refuses any other at `summary add`",
			"it is only a build failure (the change adds symbols), write the test first against a stub",
		}},
		{"research files gx faults", "gx-research/SKILL.md", []string{
			"](../gx-follow-up/SKILL.md)", "target project `gx`", "`unattended`",
			"two gx data sources that disagree with no cause found", "Third-party tools",
			"next to the finding in the findings file, before any commit", "Do not stop the research",
		}},
		{"research probe commands", "gx-research/SKILL.md", []string{
			"## Probe commands", "second-level section headed `Probe commands`", "Commit no separate script files",
			"goes in full, as text in a code block", "remove secrets and personal data", "before any cleanup deletes",
			"names a deleted script cannot be rerun", "its `Probe commands` section before building a setup",
			"Never `killall`, and never `pkill` without `-P`", "Save the PID of a probe you start",
		}},
		{"research denied probe", "gx-research/SKILL.md", []string{
			"## Denied probe", "**The subagent:**", "**The caller**", "such as searching the tool's binary",
			"`gx tickets ask`", "remove secrets", "\"no verdict\" error is not a denial",
			"](../gx-wayfinder/SKILL.md#denied-probe)",
			"with its command the host, port, profile directory, worktree and build", "One self-contained command set",
			"Mark what ran", "calls a command the Agent never ran a guess", "the Agent starts it first",
			"short-timeout version call", "answer \"skip\"", "one script in a code block",
		}},
		{"wayfinder denied probe", "gx-wayfinder/SKILL.md", []string{
			"### Denied probe", "no Resolution", "`gx tickets section <addr> \"Waiting for the Person\" -`",
			"`gx tickets set <addr> --status open`", "](../gx-research/SKILL.md#denied-probe)",
		}},
		{"design denied probe", "gx-design/SKILL.md", []string{
			"**Denied research probe.**", "`type: text`", "in place of the run-end line", "stops the chain",
			"](../gx-wayfinder/SKILL.md#denied-probe)",
		}},
		{"implement interrupted commands", "gx-implement/forking.md", []string{
			"## Commands a gx stop interrupted", "](#commands-a-gx-stop-interrupted)",
			"`gx tickets show <epic> --brief`", "`Red-first: no: <reason>`",
			"](#when-the-fork-guard-rejects-gx-check)",
		}},
		{"red-first no cases gx-implement", "gx-implement/SKILL.md", []string{"`premise rejected`, `interrupted` or `test-only`"}},
		{"red-first no cases gx-tdd", "gx-tdd/SKILL.md", []string{"`premise rejected`, `interrupted` or `test-only`"}},
		{"red-first no cases tracker", "gx-local-tracker.md", []string{"`premise rejected`, `interrupted` or `test-only`"}},
		{"verify-epic interrupted commands", verifyEpicMain, []string{
			"**Interrupted commands.**", "](SKILL.md#part-cap-stop)",
		}},
		{"wayfinder links research push rule", "gx-wayfinder/SKILL.md", []string{"](../gx-research/SKILL.md#map-research)"}},
		{"investigate", "gx-investigate/SKILL.md", []string{
			"`gx check`", "**Write files with Write, in their own call.**", "never end on an \"Open question\"",
			"closes an idle or done agent", "never pass `--ignore-live-tab`",
			"`empty_range`", "`--from C^ --to C`", "`merge --abort` first", "`merge_conflict_pending`",
		}},
		{"writer edit-only", "gx-to-tickets/writer.md", editOnlyRule},
		{"writer repo-root paths", "gx-to-tickets/writer.md", []string{"Write every file path from the repo root"}},
		{"to-tickets", "gx-to-tickets/writer.md", []string{"iteration hint", "`gx brief`", "`go_symbol_references`", "verified at {{commit}}", "not verified", "Generated files", "`make web-types`", "Test environment", "@vitest-environment", "Playwright filters", "Mock path", "must fail on an assertion against a stub", "Examples against the helper", "`size limit:`"}},
		{"to-tickets changed label names e2e flows", "gx-to-tickets/writer.md", []string{"name the e2e flows to run"}},
		{"to-tickets implement-only seams", "gx-to-tickets/writer.md", []string{"Every `implement` ticket"}},
		{"to-tickets bundled", "gx-to-tickets/SKILL.md", []string{"5 or more"}},
		{"to-tickets publish lint", "gx-to-tickets/publishing.md", []string{"lint-claims", "--allow-claim-misses"}},
		{"to-tickets writer lint", "gx-to-tickets/writer.md", []string{"Name a symbol", "`Spec:`", "](writer-checks.md#claim-marks)", "with the repo named on the same line", "in the gx repo:"}},
		{"to-tickets claim marks", "gx-to-tickets/writer-checks.md", []string{"## Claim marks", "`new`, `add`, `adds`, `added` or `adding`", "five words before the name", "`(new)`", "file, test, flag, command, heading and generated path", "What to build and Acceptance criteria", "blocker's mark", "function or `-run` pattern", "unknown flag or a new command word", "heading text", "\"new flow N\"", "later mentions"}},
		{"to-tickets writer placeholders", "gx-to-tickets/writer.md", []string{"Word a placeholder as prose", "mark every test and file the ticket creates"}},
		{"ticket writing placeholders", "gx-ticket-writing.md", []string{"Word a placeholder as prose", "Mark every test and file the ticket creates"}},
		{"to-tickets spec heading", "gx-to-tickets/writer.md", []string{"`### Entry list format`", "heading search", "not a heading"}},
		{"to-spec decision headings", "gx-to-spec/SKILL.md", []string{"`### <name>` heading"}},
		{"to-tickets premises", "gx-to-tickets/writer-checks.md", []string{"name the flow number or test name"}},
		{"to-tickets reused setup is run", "gx-to-tickets/writer-checks.md", []string{"run it once for the behaviour", "`seam not verified: <why>", "Only when running is impractical", "`lint-claims` warns"}},
		{"to-tickets file overlap", "gx-to-tickets/SKILL.md", []string{"--allow-file-overlap"}},
		{"verify-epic file overlap", verifyEpicMain, []string{"--allow-file-overlap"}},
		{"implement claim passes file overlap", "gx-implement/SKILL.md", []string{"gx tickets validate <addr> --allow-file-overlap"}},
		{"to-tickets premises rules", "gx-to-tickets/writer-checks.md", []string{"### Premises", "Run it on the base", "`unverified`", "Search strings, not line numbers", "Shared file ordering", "](../../.ai/fixture-knobs.md", "`test.limits.slow`", "planned split", "`not verified` label", "exact command that checks the claim", "`gx tickets follow-up search --project", "no new failures beyond", "`## Spec deviations`"}},
		{"to-tickets precondition edge", "gx-to-tickets/SKILL.md", []string{"is blocked by the ticket whose change it needs"}},
		{"writer missing edge", "gx-to-tickets/writer-checks.md", []string{"never for another unfinished ticket's change", "report the missing edge"}},
		{"publish reported edges", "gx-to-tickets/publishing.md", []string{"add each reported edge to the plan", "cannot be added"}},
		{"writer no wide test tree", "gx-to-tickets/writer.md", []string{"never `/...` over a large tree"}},
		{"ticket writing no wide test tree", "gx-ticket-writing.md", []string{"never `/...` over a large tree"}},
		{"to-tickets assertion removal", "gx-to-tickets/writer-checks.md", []string{"Removing an assertion", "root cause"}},
		{"to-tickets related tickets", "gx-to-tickets/writer.md", []string{"`<project:epic>/<ID>`"}},
		{"writer split and shell rules", "gx-to-tickets/writer.md", []string{"](writer-checks.md)", "before a runner", "(../gx-tdd/SKILL.md)"}},
		{"tracker verbs take addresses", "gx-local-tracker.md", []string{"not file paths", "](gx-tracker-frontmatter.md)"}},
		{"fixture timing knobs", "../.ai/fixture-knobs.md", []string{"## 8. Timing knobs", "`GX_LAUNCH_TIMINGS`"}},
		{"to-tickets estimate", "gx-to-tickets/SKILL.md", []string{"median work-to-expected ratio", "more than about three jobs", "60K"}},
		{"to-tickets calibration", "gx-to-tickets/SKILL.md", []string{"gx tickets calibration", "3 or more finished", "1.4"}},
		{"implement fork triggers", "gx-implement/SKILL.md", []string{
			"## Forking when the ticket outgrows budget", "10000 below the smart zone", "read [forking.md](forking.md)",
		}},
		{"implement fork guard", "gx-implement/forking.md", []string{
			"10000 below the smart zone",
			"`gx tickets add <epic> --parent <original-id> --slug <descriptive-slug> --expected-context-window <tokens> --body - < <file>`",
			"`# <title>`", "](../gx-tracker-forking.md#mid-flight-forking)",
			"## When the fork guard rejects `gx check`",
			"**Finish a tiny remainder.**", "about **10K** of work or less", "Finishing steps are", "A named edit",
			"`git status` and `git diff`",
			"restore any temporary break", "only when the ticket has no commit of its own and `git status` is clean",
			"## Unfinished diff", "git stash create", "git apply --3way", "word for word",
		}},
		{"index tickets root", "../.ai/index.md", []string{"current project's folder in the ticket store"}},
		{"tracker root parent", "gx-local-tracker.md", []string{
			"parent folder of `gx tickets root`", "`.archive`", "`--hidden`", "read-only",
		}},
		{"implement fork sizing", "gx-implement/forking.md", []string{
			"**Size the child by the work that is left.**",
			"the exploration the child must redo",
			"open two or more children",
		}},
		{"tracker fork steps", "gx-tracker-forking.md", []string{
			"`gx tickets add <epic> --parent <original-id> --slug <descriptive-slug> --expected-context-window <tokens> --body - < <file>`",
			"`# <title>`", "A refused add creates nothing", "`--allow-claim-misses`", "`--blocked-by <other child>`",
			"](gx-local-tracker.md#reading-writing-and-validating)",
		}},
		{"implement budget is work", "gx-implement/SKILL.md", []string{"compare **work** with the ticket's `expected_context_window`", "`total=<n> prefix=<n> work=<n>`", "**105K** of **total**", "gx also sends one note when total passes **105K**", "Work above `expected_context_window` alone is not a fork trigger"}},
		{"tracker budget is work", "gx-tracker-frontmatter.md", []string{"estimated **work** tokens"}},
		{"to-tickets publish", "gx-to-tickets/publishing.md", []string{"gx tickets publish", "--manifest", "--dry-run", "{{slug}}", "--allow-unordered-refs"}},
		{"to-tickets 4c literal commands and helper fit", "gx-to-tickets/writer-checks.md", []string{"**Literal commands**", "**Seam commands are dry-run**", "**Reused helpers fit**", "**Criteria vs must-keep-passing tests**"}},
		{"to-tickets 4c helper rule", "gx-to-tickets/writer-checks.md", []string{"**Names a seam or hint relies on**", "seam that finds nothing is not a seam"}},
		{"to-tickets slug ID", "gx-to-tickets/writer.md", []string{"that ticket's ID."}},
		{"implement edit rules", "gx-implement/SKILL.md", []string{
			"**Make one Edit per contiguous region, not one per line.**",
			"**Send file edits to one file one after another, never in parallel.**",
		}},
		{"implement wip, stdin and retry", "gx-implement/SKILL.md", []string{
			"**A WIP commit before a long background run is allowed.**",
			"`</dev/null`",
			"The finishing commit still needs `gx check` first.",
			"retry the same command once",
		}},
		{"implement spec deviation triggers", "gx-implement/SKILL.md", []string{
			"weaken or loosen an assertion", "unresolved product bug", "say so before finishing", "never only in the final message",
		}},
		{"follow-up", "gx-follow-up/SKILL.md", []string{"search the candidates for that test name first"}},
		{"follow-up open cap", "gx-follow-up/SKILL.md", []string{"at most 10 per query", "`--all`"}},
		{"tracker old addresses", "gx-tracker-follow-ups.md", []string{
			"**Old addresses**: reads follow", "writes refuse and name the new address", "never reused", "share one number space",
		}},
		{"resolving-merge-conflicts full hunks", "gx-resolving-merge-conflicts/SKILL.md", []string{"ours, base, theirs", "line numbers", "no extra Read"}},
		{"code-review bundle stdout", "gx-code-review/SKILL.md", []string{"`bundle:`", "`index:`", "`rules:`", "`merge-base:`", "commit count"}},
		{"follow-up seen again", "gx-follow-up/SKILL.md", []string{"gx tickets section --append <addr> Evidence -"}},
		{"follow-up test-health", "gx-follow-up/SKILL.md", []string{"test-health", "`test-health` hits (every status) are their own group", "also when the name is only part of a longer word"}},
		{"evolve", "gx-evolve/SKILL.md", []string{
			"### Check rows", "### Launch rows", "`slower:`", "`flake:`", "](../gx-follow-up/SKILL.md)", "Category `bug`", "Category `idea`",
			"`design-session`", "`many-rounds`", "share the deep-read cap", "by rounds",
			"### Map flags", "`map flags:`", "`map_flags`", `gx tickets section <project:epic> "Review findings"`,
			`gx tickets section <project:epic> "Re-review findings"`,
			"**never** read, with one exception: the epic's `code-review` ticket", "counts toward the cap",
			"A code-review fix ticket is read only when flagged",
		}},
		{"implement check gate", "gx-implement/SKILL.md", []string{"Run it in the foreground, unpiped"}},
		{"index", "../.ai/index.md", []string{"## Shell is zsh", "${=var}"}},
		{"index ticket reads", "../.ai/index.md", []string{
			"`gx tickets section <addr> <heading>`", "`gx tickets show <epic> --section <heading>`",
			"`gx tickets show <epic> --brief`", "`gx tickets epics | rg <name>`", "`gx tickets validate <addr>` alone",
		}},
		{"gate cards", "gx-tracker-questions.md", []string{
			"## Gate cards",
			"What is held and why the gate holds, in terms of what the Person will see",
			"what the Person does next and what happens to the held work",
			"Every step still left before release, in order",
			"every card of the gate, re-asks included",
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.path == verifyEpicMain {
				checkVerifyEpicAnchors(t, c.wants...)
			} else {
				checkAnchors(t, c.path, c.wants...)
			}
		})
	}
}

func TestCodeReviewNotReadLineAndNoReportReading(t *testing.T) {
	review := collapseSpace(readFile(t, "gx-code-review/SKILL.md"))
	requirePhrases(t, "code-review briefs", sectionAfter(t, review, "### Launch", "**Coverage.**"),
		"the `Not read:` line as `rules.md` describes")
	requirePhrases(t, "review rules.md", collapseSpace(readFile(t, "../cmd/ticketsreview/review_rules.md")),
		"with nothing else on that line", "separate `Read note:` line", "`Not read: none`", "is listed")
	step4 := sectionAfter(t, review, "## 4. Triage", "## 5.")
	requirePhrases(t, "code-review step 4", step4,
		"do not read the reviewer report files yourself (no Read, no `cat`)",
		"its location (file and symbol or hunk) and its suggested fix",
		"written as `file:func`", "never a line number or `line N`")
	requirePhrases(t, "code-review step 5", sectionAfter(t, review, "## 5.", "## 6."),
		"do not read the reviewer report files (no Read, no `cat`)",
		"Pipe it in unchanged", "never retype or rewrite it",
		"Never hide them with `tail`, `head` or a `2>&1` pipe")
	requirePhrases(t, "code-review step 7", sectionAfter(t, review, "## 7. Close out", "## 8."),
		"without opening it (no Read, no `cat`)", "character for character", "Never reword, merge or summarize",
		"re-dispatched reviewer gets its own line")
}

func TestCodeReviewSkipsConsultantOnZeroFindings(t *testing.T) {
	review := collapseSpace(readFile(t, "gx-code-review/SKILL.md"))
	launch := sectionAfter(t, review, "### Launch", "**Coverage.**")
	if got := strings.Count(launch, "`Findings:`"); got != 2 {
		t.Errorf("the Quality and Spec briefs ask for `Findings:` %d times, want 2", got)
	}
	requirePhrases(t, "code-review step 4", sectionAfter(t, review, "## 4. Triage", "## 5."),
		"Skip the consultant only when all of these hold", "`Findings: 0`", "`Not read: none`",
		"the Coverage check passed", "A missing `Findings:` line")
	requirePhrases(t, "code-review step 7", sectionAfter(t, review, "## 7. Close out", "## 8."),
		"the consultant was skipped", "\"No findings; consultant skipped\"", "names the skip")
}

func TestRedRunRule(t *testing.T) {
	checkAnchors(t, "gx-tdd/SKILL.md", "runner timeout", "harness failure", "awaited event")
	checkAnchors(t, "gx-implement/SKILL.md", "runner timeout", "harness failure", "awaited event", "](../gx-tdd/SKILL.md)",
		"`Red-first: n/a: red cannot be shown, see Spec deviations`")
}

func TestEvolveVerifyPartDefinition(t *testing.T) {
	text := collapseSpace(section(t, readFile(t, "gx-evolve/SKILL.md"), "### Verify parts", "### Check rows"))
	requirePhrases(t, "Verify parts", text, "`type: verify`", "`Role: part`", "`Role: collect`", "`## Mock states`")
	if old := "A verify part is a ticket with `expected_context_window`"; strings.Contains(text, old) {
		t.Errorf("Verify parts still holds %q", old)
	}
}

func TestSectionReadUsesTicketsFlag(t *testing.T) {
	checkVerifyEpicAnchors(t,
		"gx tickets show <epic> --section Results --tickets 31-46", "hand-built `sed` or `head` loops over",
		"`--tickets 31-46,18b,21c1`")
	checkAnchors(t, "gx-code-review/SKILL.md",
		`gx tickets show <epic> --section "Spec deviations"`, "--tickets", "hand-built `sed` or `head` loops over")
}

// Scoped to the section because the rest of the skill already holds the flag and
// the link.
func TestImplementPremiseRejectedAnchors(t *testing.T) {
	_, rest, found := strings.Cut(readFile(t, "gx-implement/stuck.md"), "\n## Premise rejected\n")
	if !found {
		t.Fatal("gx-implement/stuck.md has no \"## Premise rejected\" section")
	}
	section, _, _ := strings.Cut(rest, "\n## ")
	section = normalizeSpace(section)
	for _, want := range []string{"`Premise rejected`", "--commitless true", "](../gx-follow-up/SKILL.md)"} {
		if !strings.Contains(section, want) {
			t.Errorf("Premise rejected section lacks %q", want)
		}
	}
}

// Everything inside the template is copied into ticket bodies, so notes for the
// ticket author must stay outside it.
func TestTicketTemplateHoldsNoAuthorNotes(t *testing.T) {
	text := readFile(t, "gx-to-tickets/writer.md")
	_, rest, opened := strings.Cut(text, "\n<ticket-template>\n")
	template, after, closed := strings.Cut(rest, "\n</ticket-template>\n")
	if !opened || !closed {
		t.Fatal("gx-to-tickets/writer.md has no <ticket-template> block")
	}
	template = normalizeSpace(template)
	for _, bad := range []string{"go run", "drops or changes a seam"} {
		if strings.Contains(template, bad) {
			t.Errorf("ticket template holds %q", bad)
		}
	}
	if !strings.Contains(after, "go run .") {
		t.Error(`no "go run ." rule after </ticket-template>`)
	}
}

func TestCheckRulesAbsences(t *testing.T) {
	cases := []struct {
		name   string
		path   string
		unwant []string
	}{
		{"implement", "gx-implement/SKILL.md", []string{"whole package once at the end", "gofmt -l", "with `rg` for the details"}},
		{"implement gx-only rules", "gx-implement/SKILL.md", []string{
			"Fixture-unrenderable", "CATALOG.md", "sizeguard", "./server", "go run .", "setstate", "-C webui playwright",
		}},
		{"implement uses the coding checklist", "gx-implement/SKILL.md", []string{"DRY, KISS & YAGNI"}},
		{"implement edit rules", "gx-implement/SKILL.md", []string{"each call is a turn", "one failed edit makes the rest of the batch fail"}},
		{"implement one-call fork", "gx-implement/SKILL.md", []string{"--status open --expected-context-window"}},
		{"implement no hand-written token count", "gx-implement/SKILL.md", []string{"Tokens used", "from the last budget check"}},
		{"tracker one-call fork", "gx-tracker-forking.md", []string{"--status open --expected-context-window"}},
		{"to-tickets stamp and seams", "gx-to-tickets/SKILL.md", []string{"verified at <commit>", "git rev-parse --short HEAD", "Every ticket must declare"}},
		{"to-tickets lint", "gx-to-tickets/SKILL.md", []string{"CLI commands the ticket quotes", "go test -list"}},
		{"to-tickets estimate", "gx-to-tickets/SKILL.md", []string{"for the whole session", "median of 2 times", "check their actual cost", "1.12", "1.28", "0.83"}},
		{"writer stamp and seams", "gx-to-tickets/writer.md", []string{"verified at <commit>", "git rev-parse --short HEAD", "Every ticket must declare"}},
		{"writer lint", "gx-to-tickets/writer.md", []string{"CLI commands the ticket quotes", "go test -list", "with `rg` or `fd`"}},
		{"publishing holds no writer text", "gx-to-tickets/publishing.md", []string{
			"verified at <commit>", "Every ticket must declare", "CLI commands the ticket quotes",
			"gx tickets epic add <project:epic> --kind loop --status draft",
		}},
		{"to-tickets publish", "gx-to-tickets/SKILL.md", []string{
			"gx tickets epic add <project:epic> --kind loop --status draft",
			"gx tickets add <epic-slug> --slug <slug> --type implement",
		}},
		{"evolve", "gx-evolve/SKILL.md", []string{"and its fix tickets"}},
		{"verify", "gx-verify/SKILL.md", []string{"## Check Table"}},
		{"merge", "gx-merge/SKILL.md", []string{
			"touches neither the test file", "Any other branch-fault test", "Small test drift", "10 lines or fewer",
			"gx tickets section <addr> \"Spec deviations\"", "then rerun **all** checks from the start",
			"not a detached sub-agent",
		}},
		{"verify-epic", verifyEpicMain, []string{"CI does that", "gofmt -l"}},
		{"index", "../.ai/index.md", []string{"make test-server", "-timeout 60s"}},
		{"code-review diff files no longer 50 KB", "gx-code-review/SKILL.md", []string{"each at most 50 KB"}},
	}
	for _, c := range cases {
		paths := []string{c.path}
		if c.path == verifyEpicMain {
			paths = verifyEpicPaths
		}
		for _, path := range paths {
			text := normalizeSpace(readFile(t, path))
			for _, bad := range c.unwant {
				if strings.Contains(text, normalizeSpace(bad)) {
					t.Errorf("%s still holds %q", path, bad)
				}
			}
		}
	}
}

// The test-gap rule lives once, in rules.md, and carries the verify-ticket reading rule.
func TestCodeReviewTestGapRuleSaysHowToReadVerifyTickets(t *testing.T) {
	text := normalizeSpace(readFile(t, "../cmd/ticketsreview/review_rules.md"))
	skill := normalizeSpace(readFile(t, "gx-code-review/SKILL.md"))
	for _, want := range []string{
		"Read verify tickets only when you have a test gap to report.",
		"`gx tickets show <epic> --section Stories`",
		"and read it whole, never through `head`.",
		"Empty output with exit 0 means no ticket in the epic has a Stories section.",
		"list the epic's tickets with `gx tickets show <epic>`",
	} {
		if got := strings.Count(text, want); got != 1 {
			t.Errorf("rules.md has %q %d times, want 1", want, got)
		}
		if strings.Contains(skill, want) {
			t.Errorf("gx-code-review/SKILL.md repeats %q", want)
		}
	}
}

// The bullets of the check command must not read as part of the Flakes list.
func TestVerifyEpicFlakesFollowsTheCommandBullets(t *testing.T) {
	text := normalizeSpace(readFile(t, "gx-verify-epic/collect-and-lone.md"))
	command := strings.Index(text, "- Plain command: no pipe")
	lastBullet := strings.Index(text, "- A failing check is a result to read.")
	flakes := strings.Index(text, "**Flakes.** File each test")
	record := strings.Index(text, "**Record a red one before you sort it.**")
	if command < 0 || lastBullet < command || flakes < lastBullet || record < flakes {
		t.Errorf("want command bullets, then Flakes, then Record; offsets %d, %d, %d, %d", command, lastBullet, flakes, record)
	}
}

// The language-server log reaches evolve only as code's digest, and its
// anomalies are findings.
func TestEvolveReadsTheLSPDigestNotTheLog(t *testing.T) {
	checkAnchors(t, "gx-evolve/SKILL.md",
		"### LSP calls", "`lsp-calls.jsonl`", "Never read the log itself", "`lsp anomaly:`",
		"`Not read: lsp log (...)`", "LSP anomalies")
}
