# Writing ticket bodies

A ticket writer reads this file and no other part of gx-to-tickets. Whoever writes a body (a writer
subagent, the main session) follows it. Code-review fix tickets have their own file.

The implementing agent starts cold and runs unattended. Check each claim against the code.

## Writer steps

For each of your tickets:

1. Run the pack command from your prompt once and read its output first. Read its body file once,
   for the facts, and never edit it. Add what its body's `## Area pointers` name, if present.
   Open raw files only for what the pack lacks (its `Not read:` list, a cut-off caller list), then verify each
   claim (below). Your prompt holds the user
   stories, so read no more of the spec.
2. Write `draft-parts-<slug>.md` next to it, in one go, with these template parts only:
   `## What to build`, `## Acceptance criteria`, `### Details` under `## Test seams` and under
   `## Where to look` (what the rules below ask for) and, with a Mock check, `### Styling facts`
   under `## Mock check`, one line per part.
3. Hand it in from the repo checkout: `gx tickets draft submit <project:epic> <slug>` (a run with no
   Design adds `--manifest <file>`).
4. Fix each problem it prints in that file and submit again, until it prints `written`.

- Change files with a file edit (Edit) or file write (Write) only, never `sed -i`, `cat >` or a
  heredoc. Write the file first, then use it. Run one command per call: a blocked call runs nothing.
- A writer never edits slugs or `blocked_by`, or windows.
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
- No `cd`: pass `-C <dir>`.
- `go test` runs only under `proc-cap`; `gx brief go-test` adds it.

A ticket body never tells its agent to run `pnpm exec`, `npx` or a raw `go test`. Run lines come
from the facts `gx tickets draft` printed (`gx brief ...`).

## What submit checks

`gx tickets draft submit` checks the `gx` commands and flags, file paths (also a plain `Spec:`
line), packages, `-run` patterns, flow ids, banned commands, `{{slug}}` references and mock paths.

- A miss is real until you find a reason, often a name an unwritten blocker creates. A bare mention
  plans nothing: mark each created name as the "Claim marks" section of the
  [ticket writing rules](../gx-ticket-writing.md) says.
- Quote a banned command as evidence only in a fenced code block.
- Name a symbol, not a line number (a warning).

## Template

<ticket-template>

```markdown
# <Ticket title>

## What to build

The end-to-end behaviour this ticket makes work, from the user's view, not a layer-by-layer list.

## Test seams

- Seam 1: the public interface and the behavior it should demonstrate.
- Seam 2: ...

A Run line or acceptance criterion never acts on the live server (restart, stop, start, queue or any
other server write). Name a fixture server, or leave the step out: tests cover it.

## Where to look

- Entry points: `file:func` ...
- Test helpers: ...
- Shared contract (callers, tests, fixtures): ...

## Mock check

- Mock file: `<full path>`
- States: `<state name>` at `<width>`, ...
- Parts this ticket builds: ...
- Fixture scenario: `<gxfixture scenario>`

### Styling facts

- `<part>`, or a state with no parts: colours, casing, placement, tokens from the mock HTML

A part with a `data-mock-sample` element says its text is a sample, not final, never matched or asserted.

(Only on an implement or look-fix ticket that builds part of a stored mock.)

## Acceptance criteria

- [ ] Acceptance criterion 1 (name the flow number or test name; label unrun premises `unverified`, with the checking command)
- [ ] Acceptance criterion 2
```

</ticket-template>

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
- Web commands are `gx brief -C webui vitest <paths>` (paths relative to `webui`) and
  `gx brief -C webui tsc`.
- On a `size limit:` warning, name a file or package with room. A new file cannot fix a full
  directory.
- Skill text: one shared test file per skill area (extend the existing one, e.g.
  `skills/skilltext/mock_rules_test.go`), each phrase asserted once, anchors structural (headings,
  link paths, selector names, numbers), never long prose.
- Bug fix: the regression seam says "the test must fail on the old code" and names the test form. A
  test that reads a new field or calls a new function does not compile there, and a compile error is
  never red: write "must fail on an assertion against a stub". The agent adds the stub, else records
  `Red-first: no: <reason>`.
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
- **Generated files**: for "regenerate", name the exact command (e.g. `make web-types`) after
  checking the target exists.
- **Mock path**: give the stored mock's HTML path (`$(gx tickets root)/<map-slug>/mocks/<file>.html`).
  `<map-slug>` is the map's bare epic slug, with no `project:` part.
- **Examples against the helper**: when a ticket reuses a predicate and gives examples of what it
  shows or hides, read it and check each one. If they disagree, say which wins.

## Where to look

Every `implement` ticket has this map, or `none — <rationale>`. Give:

- **Entry points**: `file:func` for each change, never "where rows are rendered".
- **Fixture only**: a line that only needs a fixture server started names
  `skills/gx-ui-check/FIXTURE.md`, not the whole `gx-ui-check` skill.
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

## Check each claim

Cite `file:func` next to each claim.

- **Current behaviour** ("X shows / allows / hides / does Y"): read the function that decides it
  (e.g. an `isMergeable` predicate), not the label. If the code or an e2e flow disagrees with the
  spec, say so and say which wins.
- **Where a value is set**: name the function that sets a changed value, not only its readers.
- **Signature fallout**: for "do it as `other.ts` does", check the pattern fits. Say if a shared
  function must change.
- **Wire shapes**: inline the field path (e.g. `message.usage.input_tokens`).
- **Helper prerequisites**: name what each cited helper needs and returns (e.g. `StartWithStore`
  needs a seeded project via `servertest.WriteTicket`; `CreateEpic` returns the epic dir).
- **Names a seam or hint relies on**: for a fake, helper or generated type, run the `rg` the
  implementing agent would run. A seam that finds nothing is not a seam.
- **Seam reach**: the test must be able to use the seam. Name its file and package, internal or
  external (`package x` or `package x_test`). Each hook and fixture it relies on is exported or the
  test is internal; else say what the ticket exports. Setup needs an existing helper; with none, pick
  a cheaper seam, or put the new fixture in scope and report the added `expected_context_window`.
- **Literal commands**: write the exact regenerate or test command (e.g. `go test ./schema -run
  TestSchema -update`), found by reading the real target, never "check the Makefile".
- **Seam commands are dry-run**: run each seam's command once (its compile or `-run -list` form when
  the test does not exist yet) and confirm it resolves. Your own run follows "Your shell calls".
- **Reused helpers fit**: for "reuse X", read X and check it covers this need (a counter keyed by
  session ids cannot see other agents). If not, name the change.
- **Criteria vs must-keep-passing tests**: for a fix, read each test that must keep passing and
  check every criterion against it. If they conflict, say which wins.
- **Wiring**: name hidden registration points (route tables, allowlists, parity tests, the
  query-and-prop path of a page). For a new server route, point at `.ai/index.md` "Adding a server
  route".
- **Migration numbers**: use the highest one in use, from the generated line or the code.

### Premises

State no fact nobody ran:

- **Named flows and tests**: for a criterion that says a flow or test passes, name the flow number or
  test name. Run it on the base and see it pass.
- **Reused setups run**: for a reused test setup or fixture, run it once for the behaviour the ticket
  needs (e.g. the spend is really recorded). Reading it is not enough. Only when running is
  impractical, write `seam not verified: <why>; check: <command>` on that bullet. `lint-claims`
  warns on that label.
- **`unverified` label**: label a premise you could not run. Every `unverified` or `not verified`
  label is followed, on the same bullet, by the exact command that checks the claim.
- **Removing an assertion**: propose it only after you found the root cause. State what it probes and
  why it fails on the base. "Fails on HEAD" is not a cause; with none, the ticket finds it and
  removes nothing.
- **Search strings, not line numbers**: give `rg 'Symbol'`.
- **Shared file ordering**: when two parallel tickets append to one file, report the missing
  `blocked_by`, or name which part each one owns.
- **Shipped scripts run**: a ticket that ships a runnable script has a criterion to run it once.
- **Timing-bound scenarios** (a grace, retry window, countdown, poll interval, fixture start): give
  - the exact knob, checked with `rg` where it is read, on the code path under test, and in the
    scenario catalog (in gx, start at the
    [timing-knob list](../../.ai/fixture-knobs.md#8-timing-knobs));
  - the estimated duration against the slow-test limit (`.gx/config.json`, under `checks`: `test.limits.slow`);
  - over the limit (count each fixture start), a planned split saying which steps go in which test.

  A knob that does not exist is new work of the ticket.
