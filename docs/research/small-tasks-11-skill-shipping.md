# How a new bundled skill ships to Claude and Codex (`gx-small-task`)

Question: how does a new bundled skill ship to both Claude and Codex in this repo? Source: the repo at
commit a0e51f7c4 (branch `small-tasks-design`). `gx-implement-subagent` is the worked example.
All paths are repo-relative.

## Short answer

One embedded bundle in `skills/` serves both harnesses. There is no per-skill list in the
installer or the manifest: the installer walks the embedded files. A new skill needs edits in
four places, plus its own files:

1. `skills/gx-small-task/SKILL.md` (new)
2. `skills/gx-small-task/agents/openai.yaml` (new, only if the skill is manual-only)
3. `skills/bundle.go`, the `//go:embed` directive (lines 19-20)
4. `skills/bundle_test.go`, `requiredFiles` (26-197) and `wantInvocationPolicy` (301-348)

Optional documentation: the layout tree in `skills/gx.md` (195-329), and the invocation-policy
prose there (76-122). No test checks the tree, and `gx-implement-subagent` is absent from it.

## Skills bundle step

- `skills/bundle.go:19` lists every embedded path in one `//go:embed` line: shared files and skill
  directories. `skills/bundle.go:20` is a second `//go:embed gx-implement-subagent` line. A skill
  directory must be named in one of these two lines. Go silently omits any path that is not named.
  Add `gx-small-task` to line 19 (the usual home; line 20 looks like a one-off).
- `Bundle` (`skills/bundle.go:21`) is the `embed.FS`. `BundleFiles` (33-48) walks it.
  `BundleSkillNames` (52-66) derives skill names from the first path segment, so no name list exists.
- `ExtractBundle` (72-94) writes the files to disk. `DevSourceFiles` (105-121) maps every embedded
  file to `<checkout>/skills/<rel>`, for `gx skills install --dev`. It fails if a file is missing.
- Installer and manifest need no edit. `rg` for quoted `gx-...` names in non-test Go under `skills/`
  finds only the two ids `BundleID = "gx-canonical"` (`skills/bundle.go:25`) and `ClaudeAgentsID`
  (`skills/claude_agents.go:24`). The manifest (`skills/manifest.go`) records installed files by path.
- `skills/claudeagents/` and `skills/claude_agents.go` are for Claude subagent files (`gx-writer.md`).
  They are not a skill list. A skill needs nothing there.
- `scripts/vendored-skills.json` lists only vendored skills (a skill dir with a `LICENSE`). It is
  checked by `TestEveryVendoredSkillHasManifestRow` (`skills/bundle_test.go:630`). `gx-small-task` is
  gx's own skill: no `LICENSE`, no row.

Install targets (same layout in both): `~/.claude/skills` and `~/.agents/skills` (`skills/gx.md:112,
126-128`). Codex finds skills in `~/.agents/skills`, not `~/.codex/prompts` (`skills/gx.md:112`,
`docs/specs/codex-support.md:399-404`).

## Every file or list that names a skill

| Place | What to add |
| --- | --- |
| `skills/gx-small-task/SKILL.md` | New. Frontmatter `name: gx-small-task`, `description:`, and `disable-model-invocation: true` if manual. Example: `skills/gx-implement-subagent/SKILL.md:1-5` |
| `skills/gx-small-task/agents/openai.yaml` | New if manual-only. Content, as in `skills/gx-implement-subagent/agents/openai.yaml:1-2`: `policy:` / `  allow_implicit_invocation: false` |
| `skills/bundle.go:19` | Append `gx-small-task` to the `//go:embed` list |
| `skills/bundle_test.go:26-197` `requiredFiles` | Add `"gx-small-task/SKILL.md"` and, if manual, `"gx-small-task/agents/openai.yaml"` (compare lines 72-73) |
| `skills/bundle_test.go:301-348` `wantInvocationPolicy` | Add `"gx-small-task": true` (manual) or `false` (model-invocable). Compare line 308 |
| `skills/gx.md:195-329` (layout tree) and 76-122 (policy prose) | Docs only. Not test-enforced |

`TestEmbeddedBundleContainsRequiredFiles` (`skills/bundle_test.go:211-228`) demands an exact match
between `requiredFiles` and the embedded files. A file in the skill dir that is not listed, or a listed
file that is missing, fails it. So list every supporting `.md` file too.

## Codex invocation policy (per-skill `agents/openai.yaml`)

- Claude reads `disable-model-invocation` from `SKILL.md`. Codex ignores it and reads
  `policy.allow_implicit_invocation` from `agents/openai.yaml` (`skills/gx.md:115-118`).
- Rule: every skill with `disable-model-invocation: true` has the yaml with
  `allow_implicit_invocation: false`. A model-invocable skill has no yaml, or a yaml that does not set
  false. `TestManualSkillsHaveCodexInvocationPolicy` (`skills/bundle_test.go:371-398`) checks both
  directions, over the keys of `wantInvocationPolicy`.
- Spec source: `docs/specs/codex-support.md:401-404`.
- The `gx-small-task` choice: if it should run only when a person types it, use the flag plus the
  yaml. If other skills or the model must be able to call it (as `gx-follow-up`, line 325), set
  `false` and add no yaml. Both are passing states.

## Skill text tests a SKILL.md must pass

All run from `skills/` (`go test ./skills/...`). Generic rules that hit any new SKILL.md:

- `TestSkillMetadataAndInvocationPolicy` (`skills/bundle_test.go:350-366`): frontmatter parses
  between `---` lines; `name` equals the directory; `description` is non-empty;
  `disable-model-invocation` equals the map value. A skill missing from the map is not tested by it.
- `TestEmbeddedBundleIncludesEverySkillDir` (`:236-257`): fails if the dir exists on disk but is not in
  `//go:embed`. This is the guard for the `bundle.go` edit.
- `TestRelativeReferencesResolve` (`:422-438`): every `](...md)` relative link in files listed in
  `requiredFiles` (outside fenced blocks) must resolve. The skill must be in `requiredFiles` for its
  links to be checked. Use `../gx-shell-rules.md` style links (see `gx-implement-subagent/SKILL.md:15`).
- `TestBundleCallsStayInsideBundle` (`:539-546`, regexes `:480-483`): any `/name` slash call, `Skill(`
  call or `](..SKILL.md)` link to a skill must name a bundled skill dir. Only `notSkillCalls`
  (`:486-495`) is exempt (`/clear`, `/compact`, `/command`, `/name`, ...). Mentions of
  `/gx-small-task` pass once the dir exists. A `/wayfinder` style name outside the bundle fails.
- `TestBundleToolWording` (`:866-903`): outside parentheses and the `## Tool names` table, a skill may
  not name `` `Read` ``, `` `Edit` ``, `` `Write` ``, `TaskStop`, `ToolSearch`, `run_in_background`,
  `isolation: "worktree"`, "Skill tool", `` `Agent` `` or Bash `timeout:`. Use neutral phrases
  ("file edit (Edit)", "start a subagent (Agent tool)"). The phrase table is at
  `skills/gx-local-tracker.md:179-194`.
- `TestBundleDropsRetiredTrackerTerms` (`:468-477`, terms `:456-466`): no `--children`, `children:`,
  `needs-triage`, `ready-for-agent`, `ready-for-human`, `needs-info`, `needs-attention`,
  `isHumanClearable`, `agent_status:`.
- `TestBundleHasNoRetiredPauseWords` (`:671-684`): no word that starts with the retired roots
  (land, drain, park, unpark, any suffix), case-insensitive. Note that "land" also hits words such as
  "landing" and "Scotland".
- `TestBundleHasNoRetiredSectionWrite` (`:658-665`): no instruction to write the retired question or
  Handoff sections by hand with `gx tickets section`; use `gx tickets ask`.
- `TestBundleHasNoConflictMarkers` (`:577-593`): no `<<<<<<<`, `=======`, `>>>>>>>` line.
- `TestFollowUpAddHasOneRoute` (`:942`): `follow-up add` may be named only in the tracker files and
  `gx-follow-up/SKILL.md`. File follow-ups by pointing at `gx-follow-up`.
- `skills/skilltext/skilltext_test` rules: `TestSkillConventionSubagentWaitRule`
  (`skills/skilltext/gx_design_rules_test.go:113-127`) requires the "A start call may return before the
  subagent finishes" text to occur exactly once in the bundle. Do not copy that sentence into a skill.
  A skill that reads `gx agent model` must mention `reasoning_effort` or link
  `gx-local-tracker.md#skill-conventions` (`:102-110`). `gx-implement-subagent` links neither, because
  it does not call `gx agent model`.
- Per-skill phrase pins live in `skills/skilltext/check_rules_test.go` and the other
  `skills/skilltext/*_test.go` files. They key on existing skill names, so a new skill is free of them
  unless a test is added. `gx-implement-subagent` appears at `check_rules_test.go:407`
  (it must contain `short block of [gx-shell-rules.md](../gx-shell-rules.md)`). A new skill gets such a
  pin only if its ticket adds one.
- Lint, link and format checks: no separate markdown linter was found for `skills/`. The "link" check is
  `TestRelativeReferencesResolve`; the "format" checks are the frontmatter test and the phrase tests
  above. Agent docs under `.ai/` have line-length and size tests
  (`skills/skilltext/index_lines_test.go:14-29`, `doc_size_test.go:9-27`); they do not cover SKILL.md.
  `gx check` runs the project's configured checks beyond these: run it for a code commit.
- `TestCodexDiscoversDirectorySkillAndSiblingReferences` (`skills/codex_discovery_test.go:17`) is an
  optional contract test with its own probe skill. It skips without the `codex` binary and does not
  involve the new skill.

## The Codex form of the call (`$` prefix)

- Claude types `/gx-small-task`; Codex types `$gx-small-task`. One function builds this:
  `harness.SkillCommand(harnessName, skill, arg)` (`harness/skillprefix.go:7-16`). `codex` gives `$`;
  anything else, including test fakes, gives `/`. Spec: `docs/specs/codex-support.md:391-394`.
- Go code must not hardcode the literal. `TestNoHardcodedSkillLiteralInNonTestGoCode`
  (`harness/skillprefix_test.go:53-107`) fails on any non-test Go string that starts with `/gx-` or
  `$gx-`, outside `testutil`, `webui`, `node_modules`, `.git`, `.scratch`, except the entries in
  `literalExemptions` (`:38-43`). If the server launches `gx-small-task`, build it with
  `harness.SkillCommand(h, "gx-small-task", arg)`. The name itself needs no registry entry.
- The webui hint for Codex users ("Codex skills start with `$`") is user story 40 in
  `docs/specs/codex-support.md:96`. The web UI source is skipped by the literal test.
- Skill text (markdown) may name `/gx-small-task`; the slash-call guard accepts it. Text that names
  another skill for a reader to type should be harness-neutral, or name both forms. The spec says the
  run-end example names `$gx-design` for Codex (`docs/specs/codex-support.md:408-409`).
- Other differences, from `skills/gx-local-tracker.md:149-194` and `docs/specs/codex-support.md:385-410`:
  - Skill text uses neutral tool phrases; the table maps each to the Claude and Codex tool. Codex has
    no `TaskStop`, `ToolSearch`, `run_in_background` or `Monitor`; those steps wait or run inline.
  - Subagents: start all in one turn, then wait. Parallel cap is 3 on Codex v2 and 6 on v1.
    On a tier override use `fork_turns: none`. If the Codex spawn call has no model or effort field, the
    subagent inherits the session's.
  - `gx agent model <tier>` prints `model [effort]`. Claude prints the model only.
  - A skill reads another skill by relative `SKILL.md` path, not the Skill tool.
  - Codex discovers whole skill directories; `--dev` links directories because a file symlink is
    not found (`docs/specs/codex-support.md:399-401`).
  - Codex finds a skill twice if it also sits in `$CODEX_HOME/skills`; install only warns
    (`skills/gx.md:120-122`).

## `gx-implement-subagent` as the worked example

- `skills/bundle.go:20`: own `//go:embed` line.
- `skills/bundle_test.go:72-73`: `SKILL.md` and `agents/openai.yaml` in `requiredFiles`.
- `skills/bundle_test.go:308`: `"gx-implement-subagent": true` in `wantInvocationPolicy`.
- `skills/gx-implement-subagent/SKILL.md:1-5`: frontmatter with the flag. `agents/openai.yaml:1-2`: policy.
- `skills/skilltext/check_rules_test.go:407`: one phrase pin.
- Not listed in the `skills/gx.md` layout tree, and no other registry names it (`rg implement-subagent`
  finds only these).

## Findings and caveats

- A new skill that skips `bundle.go` still passes `TestBundleRequiredFilesPresent` (it reads the disk)
  but fails `TestEmbeddedBundleContainsRequiredFiles` and `TestEmbeddedBundleIncludesEverySkillDir`.
- A skill missing from `wantInvocationPolicy` passes every test and its policy is never checked, so
  add it there. This is the easiest step to forget.
- `skills/gx.md` lists skills in a tree and prose, but `gx-implement-subagent`, `gx-pwa` and others are
  not all in it, so the tree is not maintained in lockstep. Updating it for `gx-small-task` is
  optional and unchecked.
- I ran no command that changes state; this was a read-only source analysis, so there is no
  `Probe commands` section. No tests were executed.
