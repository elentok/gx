# Writing ticket bodies

How to write a gx ticket body. A ticket writer reads this file and no other part of gx-to-tickets.
Whoever writes a body (a writer subagent, the main session, a code-review fix) follows it.

The implementing agent starts cold and runs unattended. A wrong detail costs it several runs, so
check each claim against the code.

## Writer steps

For each of your tickets:

1. Open its body file. Explore only the code that ticket needs.
2. Replace both `<!-- TODO -->` markers: "What to build" and "Acceptance criteria".
3. Add what the seam and map rules below ask for, under a `### Details` heading at the end of
   `## Test seams` and of `## Where to look`. `gx tickets draft` rewrites every other generated line.
4. Hand it in, from the repo checkout, with the command your prompt gives:
   `gx tickets draft submit <project:epic> <slug>` (a run with no Design adds `--manifest <file>`).
5. Fix each problem it prints and submit again. The ticket is done when submit prints `written`.

Change files with a file edit (Edit) or file write (Write) only, never `sed -i`, `cat >` or a
heredoc. Write the file first, then use it. Run one command per call, because a blocked call runs
nothing.

Slugs, `blocked_by`, windows and generated lines belong to the main session. When a plan fact is
missing or wrong (an edge, entry symbol, test file, mock state, cost the window lacks), report it
in your final answer. Also report any ticket that submit still refuses and why.

## What submit checks

`gx tickets draft submit` checks the `gx` commands and flags, file paths (also a plain `Spec:`
line), packages, `-run` patterns, flow ids, banned commands, `{{slug}}` references and mock paths.
Leave those to it: run no command only to confirm them.

- A name this ticket or a blocker creates (see a "Creates" line) is planned and passes. Mark it in
  "What to build" or "Acceptance criteria": one of the whole words `new`, `add`, `adds`, `added` or `adding` on the
  same line within the five words before the name ("adds `x`"), or `(new` directly after it
  ("`x` (new)"). A bare mention plans nothing. Mark a function name or `-run` pattern itself; for an
  unknown flag mark the flag, or its command on a line with the flag; for a flow write "new flow N".
- `pending:` means an unwritten blocker may create the name. If this ticket knows it does, say so.
- A miss is real until you find a reason. To quote a banned command as evidence, put it in a fenced
  code block.
- A line number draws a warning: name a symbol, not a line.

## Template

```markdown
# <Ticket title>

## What to build

The end-to-end behaviour this ticket makes work, from the user's perspective, not a layer-by-layer
implementation list.

## Test seams

- Seam 1: the public interface and the behavior it should demonstrate.
- Seam 2: ...

(Or, when no automated seam applies: `none — <rationale>`.)

If the implementing agent drops or changes a seam named here, it must log that under `## Spec deviations`, with the reason.
For a ticket that changes gx CLI code, write its Run lines as `go run . <cmd>`: the installed `gx` is stale.

## Where to look

- Entry points: `file:func` ...
- Test helpers: ...
- Shared contract (callers, tests, fixtures): ...

(Or: `none — <rationale>`.)

## Mock check

- Mock file: `<full path>`
- States: `<state name>` at `<width>`, ...
- Parts this ticket builds: ..., each with a line of styling facts: colours, casing, placement, tokens
- Fixture scenario: `<gxfixture scenario>`

(Only on an implement ticket that builds part of a stored mock. A UI ticket that builds no mock
part has no `## Mock check`. A fix ticket for a look or layout finding also gets this section.)

## Acceptance criteria

- [ ] Acceptance criterion 1 (name the flow number or test name; label unrun premises `unverified`, with the checking command)
- [ ] Acceptance criterion 2
```

Name file paths and code only in "Test seams" and "Where to look": elsewhere they go stale. A
prototype snippet that encodes a decision better than prose (state machine, schema, type shape) may
be inlined, trimmed, with a note that it came from a prototype.

- To refer to another ticket, write `{{slug}}`; publish replaces it with that ticket's ID. Name only
  tickets yours is blocked by, and describe a later one in words (`verify` and `code-review` bodies
  are exempt). Name a ticket that already exists as `<project:epic>/<ID>`; find the address first.
  Quote a literal as `\{{`.
- Write no acceptance criterion that only a person can do (real hardware, a check by eye no tool can
  drive, a sign-off). Report it to the main session.
- A ticket for a group of follow-ups needs one `### From <address>` group with at least one `- [ ]`
  item under `## Acceptance criteria` per member.
- A flake or timeout ticket follows [gx-flake-tickets](../gx-flake-tickets.md): the criterion names
  one exact `-run '^TestX$'` and one `-count`.

## Test seams

Every `implement` ticket declares its approved public test seams; verify and research tickets have no
such section. The implementing agent may test only against these, so decide now. For each seam name
the interface and the behaviour it should demonstrate, not a test name. With no automated seam
(pure documentation, exploratory work), write `none — <rationale>`.

- A seam may name a narrow `gx brief` command (e.g. `gx brief go-test -run 'TestX' ./pkg`) as an
  iteration hint. The end-of-ticket check is always `gx check`. Keep the `-run` pattern narrow.
- Web commands are `gx brief -C webui vitest <paths>` (paths relative to `webui`) and
  `gx brief -C webui tsc`.
- For a package near a `sizeguard` limit, name its line cap.
- Skill text: one shared test file per skill area (extend the existing one, e.g.
  `skills/skilltext/mock_rules_test.go`), each phrase asserted once, anchors structural (headings,
  link paths, numbers).
- Bug fix: the regression seam says "the test must fail on the old code" and names the test form. A
  test that reads a new field or calls a new function does not compile there: write "must fail to
  compile or fail on the old code".
- A seam that names `ClaimNext` also names the queue step that feeds it (e.g.
  `h.Client.QueueAdd(...)`).
- A red proof that cannot be shown after a reasonable attempt does not pause the agent: it records
  the seam and what it tried under `## Spec deviations`.
- Behaviour that must not change: one seam per state or variant of it.

For every seam file, state what the agent cannot guess:

- **Test environment**: read its first lines for `// @vitest-environment node`. A DOM seam
  (`data-state`, roles) in a node file cannot be met; name a DOM file or say to add one.
- **Playwright filters**: a `-g` pattern matches the full test title, which starts with the project
  and file, so a `^` anchor finds no tests. Use the pattern the generated line checked; ask the main
  session for another. With a Playwright file, tell the agent to load `gx-playwright-tests` (for
  gx's own rules, point at the `.ai/index.md` Testing section).
- **Generated files**: name the exact command (e.g. `make web-types`).
- **Mock path**: give the stored mock's HTML path (`$(gx tickets root)/<map>/mocks/<file>.html`).
- **Examples against the helper**: when a ticket reuses a predicate and gives examples of what it
  shows or hides, read it and check each one. If they disagree, say which wins.

## Where to look

Every `implement` ticket has this map, or `none — <rationale>`. Give:

- **Entry points**: `file:func` for each change, never "where rows are rendered".
- **Test helpers**: the existing helper or fake for each seam, with its file.
- **Shared contract**: callers, tests and fixtures that depend on a contract the ticket changes, and
  which side of a package split each call site sits on.
- **Regression data**: inline any transcript or fixture the ticket relies on.
- **Consumers of a changed field or enum** (wire field, schema field, enum): every loader, server and
  CLI call site, web code and mirroring comment, found with `rg`. Put every existing test that
  mentions it in Test seams.
- **Removed or changed behaviour**: run `rg` for the removed names and changed text across tests,
  e2e flows and fixtures, and read every hit (no `| head`). List each affected test in Test seams
  with a scoped run that covers every hit, not one scoped by the new feature's name. For a hit in a
  flow file, name the e2e flows to run (`gx brief -C webui playwright <file> <flow numbers>`).
- **Caller lists**: build them with gopls `go_symbol_references`, never from memory, and stamp
  `verified at {{commit}}`; publish fills in the commit. With no gopls, use `rg`, label the list
  `not verified`, and give the checking command on the same bullet.
- **Doc pointers**: cite only a file and heading you opened.

## Check each claim

Cite `file:func` next to each claim. A body may list **Verified facts** under "Where to look": a
checker verified them against the code, so do not check them again. Explore what they leave open.

- **Current behaviour** ("X shows / allows / hides / does Y"): read the function that decides it, not
  the label. If the code or an e2e flow disagrees with the spec, say so and say which wins.
- **Where a value is set**: name the function that sets a changed value, not only its readers.
- **Signature fallout**: for "do it as `other.ts` does", check the pattern fits. Say if a shared
  function must change.
- **Wire shapes**: inline the field path (e.g. `message.usage.input_tokens`).
- **Helper prerequisites**: name what each cited helper needs and returns (e.g. `StartWithStore`
  needs a seeded project; `CreateEpic` returns the epic dir). Name the helper and its file.
- **Names a seam or hint relies on**: run the `rg` the implementing agent would run. A seam that
  finds nothing is not a seam.
- **Seam reach**: the test must be able to use the seam. Name its file and package, internal or
  external (`package x` or `package x_test`). Each hook and fixture it relies on is exported or the
  test is internal; else say what the ticket exports. Setup needs an existing helper; with none, pick
  a cheaper seam, or put the new fixture in scope and report the added `expected_context_window`.
- **Reused helpers fit**: for "reuse X", read X and check it covers this need (a counter keyed by
  session ids cannot see other agents). If not, name the change.
- **Criteria vs must-keep-passing tests**: for a fix, read each test that must keep passing and
  check every criterion against it. If they conflict, say which wins.
- **Wiring**: name hidden registration points (route tables, allowlists, parity tests, the
  query-and-prop path of a page). For a new server route, point at `.ai/index.md` "Adding a server
  route".
- **Literal commands**: write the exact regenerate or test command (e.g. `go test ./schema -run
  TestSchema -update`), found by reading the real target.
- **Migration numbers**: use the highest one in use, from the generated line or the code.

### Premises

State no fact nobody ran:

- **Named flows and tests**: before you write that a flow or test passes, find it. Run it on the base
  and see it pass.
- **Reused setups run**: for a reused test setup or fixture, run it once for the behaviour the ticket
  needs (e.g. the spend is really recorded). Only when running is impractical, write
  `seam not verified: <why>; check: <command>` on that bullet. `lint-claims` warns on that label.
- **`unverified` label**: label a premise you could not run. Every `unverified` or `not verified`
  label is followed, on the same bullet, by the exact command that checks the claim.
- **Removing an assertion**: only after you found the root cause. State what it probes and why it
  fails on the base. "Fails on HEAD" is not a cause; with none, the ticket finds it and removes
  nothing.
- **Search strings, not line numbers**: give `rg 'Symbol'`.
- **Shared file ordering**: when two parallel tickets append to one file, report the missing
  `blocked_by`, or name which part each one owns.
- **Shipped scripts run**: a ticket that ships a runnable script has a criterion to run it once.
- **Timing-bound scenarios** (a grace, retry window, countdown, poll interval, fixture start): give
  the exact knob, checked with `rg` where it is read and in the scenario catalog (in gx, start at the
  [timing-knob table](../../.ai/fixture-knobs.md#8-timing-knobs)); the estimated duration against the
  slow-test limit (`.gx/checks.json`, `test.limits.slow`); over the limit, a planned split saying
  which steps go in which test. A knob that does not exist is new work of the ticket.
