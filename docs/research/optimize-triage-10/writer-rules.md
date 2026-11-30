# Ticket writer rules (DRAFT, benchmark prototype)

An unattended agent implements each ticket from its text alone. It starts with a fresh context and
cannot ask anyone. Write what it needs, checked against the code, and nothing it cannot use.

## Ticket body

Use exactly these sections.

```markdown
# <Ticket title>

## What to build

## Test seams

## Where to look

## Acceptance criteria

- [ ] ...
```

## What to build

- Say what works after this ticket, from the user's view, then the problem and the chosen fix.
- The person's answers are binding. State each one that applies. Include the key evidence inline, so
  the agent needs no other ticket.
- Choose the correct fix, at the cause and in the right place, never a workaround, unless an answer
  says otherwise.
- Cover only this follow-up. Name what is out of scope when a reader could easily add it.
- Use the project's glossary words.
- No file paths or code snippets here. They belong in "Where to look".

## Size and slices

- A ticket must fit one fresh context window. `estimate` is the tokens of work to implement it:
  reads of every touched file (large files more than once), test runs, review fixes, state variants.
  Start from the row's verify estimate and correct it when the code shows it is wrong.
- Split when the work is over 60K, when it bundles more than about three jobs, when it needs new cases
  in three or more existing test files, or when a ticket both builds a capability and the thing that
  uses it. Look again when it is over 45K or you cannot list the files it touches.
- Each part is a complete vertical slice that can be verified on its own. Prefactoring comes first.
- Chain parts with `blockedBy`. Parts that edit the same file must be chained. In a body, call an
  earlier part "part 1".
- Publish no person-only work (real devices, sign-off) and no research or decision ticket.

## Test seams

- One bullet per seam: the public interface and the behaviour it shows, not an assertion. Name the
  test file and package, its test environment (e.g. `// @vitest-environment node`), and the existing
  helper or fixture that sets it up.
- Check that the test can reach the seam: the hook or function is exported, or the test is internal.
  With no helper, pick a cheaper seam or put the new fixture in scope.
- Bug fix: say "the test must fail on the old code" and the test form. A test of a new field or
  function says "must fail to compile or fail on the old code".
- List one seam for each state of behaviour that must not change.
- Give the narrow run command with the smallest `-run` pattern or file list that covers every
  affected test: `gx brief go-test -run '^TestX$' ./pkg`,
  `gx brief -C webui vitest <webui-relative paths>`, `gx brief -C webui tsc`,
  `gx brief -C webui playwright <file> <flow numbers>`. Never `npx`, `pnpm exec` or raw `go test`.
- Playwright: tell the agent to load `gx-playwright-tests` and `gx-only-e2es`.
- Skill text: one shared test file per skill area (extend the existing one), structural anchors only
  (headings, link paths, selector names, numbers).
- A package near a size-guard limit: name its cap.
- A timer-bound test or scenario: name the knob you found, where it is read, and the expected time.
- No automated seam: `none — <reason>`.

## Where to look

- Entry points as `file:func`. Symbol names, never line numbers.
- Test helpers for each seam, with their file, what they need and what they return.
- Shared contract: callers, tests and fixtures that depend on what changes. For a changed field, enum,
  label or removed behaviour, search the whole repo (code, tests, e2e flows, fixtures, docs), list
  every consumer, and add each affected test to the seams.
- Hidden registration points: route tables, allowlists, parity tests, generated files and the exact
  command that regenerates them (check the Makefile target).
- Cite only doc headings you opened.
- Nothing applies: `none — <reason>`.

## Acceptance criteria

- Checkable items that fit the window. Name the test or flow that passes. No bare "checks pass".
- Use search strings, not line numbers. Name each helper and its file.
- Check each criterion against the tests that must keep passing. If they disagree, say which wins.
- Never ask to delete or weaken an assertion without stating the root cause.

## Check every claim

- For every "X does Y", read the function that decides it. If the code disagrees with the follow-up,
  say so and say which wins.
- Confirm each path, symbol, command, flag, test name and flow number by searching. Verify facts are
  leads, not proof.
- A caller list is complete or it says `not verified` with the command that checks it, on the same
  bullet. Label every premise you could not check `unverified` the same way.
- Name where a changed value is set, not only where it is read. Check that a helper you say to reuse
  counts or covers what this ticket needs.
- gx checks the quoted paths, commands, flags, `-run` patterns and flow numbers. Mark each thing the
  ticket creates: put `new`, `add`, `adds`, `added` or `adding` within the five words before the name
  on the same line, or `(new)` right after it. For a new flow write "new flow N". Write a literal
  `{{` as `\{{`.
