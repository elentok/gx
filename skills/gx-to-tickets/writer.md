# Writing ticket bodies

A ticket writer reads this file and [writer-checks.md](writer-checks.md), and no other part of
gx-to-tickets. Read writer-checks.md before you write a body. Whoever writes a body (a writer
subagent, the main session) follows both. Code-review fix tickets have their own file.

Follow the [Shell rules](../gx-shell-rules.md); a prompt that starts a writer pastes their short block.

The implementing agent starts cold and runs unattended. A wrong detail costs it several runs, so
check each claim against the code.

## Writer steps

For each of your tickets:

1. Run the pack command from your prompt once and read its output first. Read its body file once,
   for the facts, and never edit it. Add what its body's `## Area pointers` name, if present.
   Open raw files only for what the pack lacks (its `Not read:` list, a cut-off caller list), then verify each
   claim ([writer-checks.md](writer-checks.md)). Your prompt holds the user
   stories, so read no more of the spec.
2. Write `draft-parts-<slug>.md` next to it, in one go, with these template parts only:
   `## What to build`, `## Acceptance criteria`, `### Details` under `## Test seams` and under
   `## Where to look` (what the rules below ask for) and, with a Mock check, `### Styling facts`
   under `## Mock check`, one line per part. Shape:

   ```markdown
   ## What to build
   ...
   ## Test seams
   ### Details
   - Seam 1: ...
   ## Where to look
   ### Details
   - ...
   ## Mock check
   ### Styling facts
   - ...
   ## Acceptance criteria
   - [ ] ...
   ```
3. Hand it in from the repo checkout: `gx tickets draft submit <project:epic> <slug>` (a run with no
   Design adds `--manifest <file>`).
4. Fix each problem it prints in that file and submit again, until it prints `written`.

- Change files with a file edit (Edit) or file write (Write) only, never `sed -i`, `cat >` or a
  heredoc. Write the file first, then use it. Run one command per call: a blocked call runs nothing.
- A writer never edits slugs or `blocked_by`, or windows.
- Archived epics are read-only. Write no ticket that edits an archived epic or its tickets: the
  ticket records the correction in its own `## Spec deviations` section or in a repo doc, and never
  asks the agent to unarchive. The claim lint warns about such a line.
- Use the names in your prompt's contracts list exactly, and invent no other name for the same
  package, type or storage. Report a shared name the list lacks or gets wrong with the plan facts.
- Report each missing or wrong plan fact (an edge, entry symbol, test file, mock state, a cost the
  window lacks) in your final answer, and any body submit still refuses, with why.

## Read once, within the cap

The pack has the signatures, callers, tests, helpers and sizes: do not read them again. Your prompt
names a cap on tool calls: this file, the pack, each body file, the parts write and the submits, plus
6 spare.

- Read this file once, whole, and never again. Read the spec only through the user stories in your
  prompt; if a story is cut off, read that section by `rg -n` and a ranged Read.
- Find with `rg -n '<symbol>' <path>`, then Read with `offset` and `limit` around the hit. Read a
  whole file only when it is under about 150 lines.
- Read no path twice, unless you edited it since or the first read was a different range. Take
  what you need from each read in one pass: signature, callers, helper needs.
- Another writer reads the same area. Read only what your tickets need, as ranges.
- At the cap, write the parts and submit with what you have. End your final answer with
  `Not read: <each pack gap or check you skipped, or none>`. Say it there when the cap blocks a read
  the template asks for (a caller list, a seam dry-run). Never guess a path, symbol or caller.

## Your shell calls

- Run a package binary with `pnpm exec <bin>` or a package script, never `npx`.
- Search text with `rg <pattern> <path>` and find files with `fd <name>`.
- No `cd` before a runner: pass `-C <dir>`.
- `go test` runs only under `proc-cap`; `gx brief go-test` adds it.

A ticket body never tells its agent to run `pnpm exec`, `npx` or a raw `go test`. Run lines come
from the facts `gx tickets draft` printed (`gx brief ...`).

## What submit checks

`gx tickets draft submit` checks the `gx` commands and flags, file paths (also a plain `Spec:`
line), packages, `-run` patterns, flow ids, banned commands, `{{slug}}` references and mock paths.

- Write every file path from the repo root, for example `skills/gx-design/spec.md`.
- A miss is real until you find a reason, often a name an unwritten blocker creates. A bare mention
  plans nothing: mark each created name as [Claim marks](writer-checks.md#claim-marks) says.
- Word a path in another repo as prose, with the repo named on the same line ("in the gx repo: ..."),
  so the lint can skip it.
- Word a placeholder as prose ("the new test file of the package"), not as a code span, and mark
  every test and file the ticket creates.
- Quote a banned command as evidence only in a fenced code block.
- Name a symbol, not a line number (a warning).

## Template

<ticket-template>

```markdown
# <Ticket title>

## What to build

The end-to-end behaviour this ticket makes work, from the user's view, not a layer-by-layer list.

## Test seams

### Details

- Seam 1: the public interface and the behavior it should demonstrate.
- Seam 2: ...

A Run line or acceptance criterion never acts on the live server (restart, stop, start, queue or any
other server write). Name a fixture server, or leave the step out: tests cover it.

## Where to look

### Details

- Entry points: `file:func` ...
- Test helpers: ...
- Shared contract (callers, tests, fixtures): ...

## Mock check

### Styling facts

- `<part>`, or a state with no parts: colours, casing, placement, tokens from the mock HTML, and
  the numbers: width, height, padding, gap, font size, radius, row labels (short or full name) and
  icons (a check mark, a tag). Read each from the mock's CSS (`rg -o '.{0,80}PATTERN.{0,80}' <mock>`),
  never from a screenshot. "Colours and placement" alone is not enough: the implementer copies these
  numbers.
- One line per state, `page (<state>): <page name>`, the name taken from the scenario's `pages`. When
  the state needs a click after the page opens, the line says which.

A part with a `data-mock-sample` element says its text is a sample, not final, never matched or asserted.

## Acceptance criteria

- [ ] Acceptance criterion 1 (name the flow number or test name; label a runnable premise you did not run `unverified`, with the checking command)
- [ ] Acceptance criterion 2
```

</ticket-template>

- **Mock check.** A ticket has one only when the plan lists `mock_states` for it, which you see as
  a `## Mock check` section in the body file that draft wrote. With none, your file has no Mock check
  section. With one, gx writes the states and the fixture scenario: never repeat them. Report a state
  you think is missing as a wrong or missing plan fact.
- **gx CLI Run lines.** In the gx repo, a gx CLI ticket's Run lines say `go run . <cmd>`: the
  installed `gx` is stale.
- **Flake and timeout tickets** follow [gx-flake-tickets](../gx-flake-tickets.md): the criterion
  names one exact `-run '^TestX$'` and one `-count`.
- Name file paths and code only in "Test seams" and "Where to look": elsewhere they go stale. A
  prototype snippet that encodes a decision better than prose (state machine, schema, type shape)
  may be inlined, trimmed, with a note that it came from a prototype.
- To refer to another ticket, write `{{slug}}`; publish replaces it with that ticket's ID. Name only
  tickets yours is blocked by, and describe a later one in words (`verify` and `code-review` bodies
  are exempt). Name a ticket that already exists as `<project:epic>/<ID>`; find the address first.
  Quote a literal as `\{{`.
- Write no acceptance criterion that only a person can do. Report it instead.
- A body for a group of follow-ups needs one `### From <address>` group with at least one `- [ ]`
  item under `## Acceptance criteria` per member, or publish refuses it.

## Test seams

Every `implement` ticket declares its approved public test seams. Verify and research tickets have no
such section. The implementing agent may test only against these, so decide now. For each seam name
the interface and its expected behaviour, not a test name. With no automated seam (docs,
exploration), write `none — <rationale>`: never leave the section silent.

- A seam may name a narrow `gx brief` command (e.g. `gx brief go-test -run 'TestX' ./pkg`) as an
  iteration hint. The end-of-ticket check is always `gx check`. Keep the `-run` pattern narrow: a
  broad one can hit the test-run time cap.
- Name the packages in a test command, never `/...` over a large tree.
- No seam or criterion asks for a whole run of a slow package (named slow in the project's docs, or
  over 2 minutes): name the tests with `-run`. `gx check` is the only package-wide run.
- When the repo guards process spawns in tests, a Go fixture test seam names no CLI invocation as
  the way to drive the system: name the client method. A CLI invocation is a seam only when the CLI
  is what the ticket changes.
- Web commands are `gx brief -C webui vitest <paths>` (paths relative to `webui`) and
  `gx brief -C webui tsc`.
- On a `size limit:` warning, name a file or package with room. A new file cannot fix a full
  directory.
- Skill text: one shared test file per skill area (extend the existing one, e.g.
  `skills/skilltext/mock_rules_test.go`), each phrase asserted once, anchors structural (headings,
  link paths, selector names, numbers), never long prose.
- Bug fix: the regression seam says "the test must fail on the old code" and names the test form. A
  test that reads a new field or calls a new function does not compile there, and a compile error is
  never red: write "must fail on an assertion against a stub". The agent adds the stub (the `no:`
  cases gx accepts are in [gx-tdd](../gx-tdd/SKILL.md)).
- A seam that names `ClaimNext` also names the queue step that feeds it (e.g.
  `h.Client.QueueAdd(...)`).
- A red proof that cannot be shown after a reasonable attempt does not pause the agent: it records
  the seam, what it tried and why it stayed green under `## Spec deviations`.
- Behaviour that must not change: one seam per state or variant of it.

For every seam file, state what the agent cannot guess:

- **Test environment**: read its first lines for `// @vitest-environment node`. A DOM seam
  (`data-state`, roles) in a node file cannot be met; name a DOM file or say to add one.
- **Playwright filters**: give a `-g` pattern that matches the full test title, which starts with
  the project and file, so a `^` anchor finds no tests. Check it with
  `gx brief -C webui playwright <file> <flow numbers>`. With a Playwright file, tell the agent to
  load `gx-playwright-tests` (for gx's own rules, point at the `.ai/index.md` Testing section).
- **Playwright npm package**: when the agent writes its own browser script (not `playwright-cli`),
  run `ls ~/Library/Caches/ms-playwright`. Name the exact version whose Chromium build is cached,
  and say to add it pinned: `pnpm add -D playwright@<version>`, no range. With no matching build,
  say so and name the project's own package script for the one Chromium download. Never write a
  bare `pnpm add -D playwright` or "one-time install" as if the cache were ready.
- **New Playwright flows**: read the spec's `New e2e flows: N` line first. Count the new flows
  across all the epic's tickets (a flow split only for the 45 s limit counts). A ticket asks for
  one only while the count stays within N. When N is 0, the line is missing or the count would pass
  N (a fix ticket with no Design is always N=0), name the existing flow to extend by its describe
  title (never a catch-all flow that starts several fixtures), or move the check to vitest or a Go
  test. Never ask to raise `maxFlows`, and never say a flow's title justifies a raise; only the
  spec's N raises the cap.
- **Generated files**: for "regenerate", name the exact command (e.g. `make web-types`) after
  checking the target exists.
- **Mock path**: give the stored mock's HTML path (`$(gx tickets root)/<map-slug>/mocks/<file>.html`).
  `<map-slug>` is the map's bare epic slug, with no `project:` part. The stored mocks are
  the files directly in `mocks`, never `picks`.
- **Examples against the helper**: when a ticket reuses a predicate and gives examples of what it
  shows or hides, read it and check each one. If they disagree, say which wins.

## Where to look

Every `implement` ticket has this map, or `none — <rationale>`. Give:

- **Entry points**: `file:func` for each change, never "where rows are rendered".
- **Prototype** (UI ticket, only with `testutil/gxfixture`): the prototype branch, commit, files and
  components it copies layout and styling from, and the parts the ticket reuses. See
  [mock-parts.md](mock-parts.md#the-prototype-and-the-stored-mock) for what it must not copy.
- **Reused parts** (a ticket that builds a screen): name the existing shared parts the screen reuses.
  Find them in the project's catalog of shared UI parts and with `gx ui page <route>`; when the
  command cannot read the project, read the code. A project with no catalog skips this line.
- **Fixture only**: a line that only needs a fixture server started names
  `skills/gx-ui-check/FIXTURE.md`, not the whole `gx-ui-check` skill. The overlap check skips
  that line, so keep the path on the label's line.
- **Test helpers**: the existing helper or fake for each seam, with its file ("the helper from 12"
  names neither).
- **Shared contract**: callers, tests and fixtures that depend on a contract the ticket changes, and
  which side of a package split each call site sits on.
- **Regression data**: inline any transcript or fixture the ticket relies on. Never point at another
  ticket for it.
- **Consumers of a changed field or enum** (wire field, JSON tag, `omitempty`, schema field, enum):
  every loader, server and CLI call site, web code and mirroring comment, found with `rg`. Put every
  existing test that mentions it in Test seams.
- **Removed or changed behaviour**: run `rg` for the removed names and changed text across tests,
  e2e flows and fixtures, and read every hit (no `| head`). List each affected test in Test seams
  with a scoped run that covers every hit, not one scoped by the new feature's name. For a hit in a
  flow file, name the e2e flows to run (`gx brief -C webui playwright <file> <flow numbers>`).
- **Caller lists are verified, not recalled**: build them with gopls `go_symbol_references` and
  stamp `verified at {{commit}}`; publish fills in the commit. With no gopls, use `rg`, label the
  list `not verified`, and give the checking command on the same bullet.
- **Doc pointers**: cite only a file and heading you opened. Cite a spec block by its exact heading,
  confirmed with a heading search, as two code spans on one line: `docs/specs/a.md`
  `### Entry list format`. `lint-claims` and publish refuse a heading the file lacks. For an older
  spec with no headings, quote the plain line and say that it is not a heading.
