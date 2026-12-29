# Writing a ticket body

An unattended agent builds each ticket from its text alone, in a fresh context. It cannot ask
anyone. Write what it needs, checked against the code, and nothing it cannot use.

## Sections

```markdown
# <Ticket title>

## What to build

## Test seams

## Where to look

## Acceptance criteria

- [ ] ...
```

## What to build

Say what works after this ticket, from the user's view. For a fix, add the problem and the chosen
fix, with the key evidence inline. Use the project's glossary words. Keep file paths out of this
section, except a name the ticket creates (see "Claim marks"). Paths go stale, and "Where to look"
exists to name them.

## Test seams

Write one bullet per seam: the public interface, the behaviour it shows, the test file and package,
and the helper or fixture that sets it up. Check that the test can reach the seam. For a bug fix say
"the test must fail on the old code". List the behaviour that must not change. When no automated seam
fits, write `none — <reason>`.

Give the narrow test command for each seam. In a project that uses `gx brief`:

- `gx brief go-test -run '^TestX$' ./pkg`
- `gx brief -C webui vitest <paths>`, with paths relative to `webui`
- `gx brief -C webui tsc`
- `gx brief -C webui playwright <file> <flow numbers>`

Name the packages in a test command, never `/...` over a large tree.

No test seam or acceptance criterion asks for a whole run of a slow package: name the tests with
`-run`. A package is slow when the project's docs say so or one run of it takes more than 2 minutes.
The end-of-ticket `gx check` stays the only package-wide run.

Never write `npx`, `pnpm exec` or a raw `go test`. For a Playwright seam, tell the agent to load the
`gx-playwright-tests` skill and the project's own end-to-end rules. For a package or file near a size
limit, name its cap.

## Where to look

Name entry points as `file:func`. Name symbols, never line numbers. List the callers, tests and
fixtures that depend on what changes. For a changed field, label or removed behaviour, search the
whole repo, or write `not verified` with the command that checks it. Name hidden registration points
and the command that regenerates generated files. Point only at a doc section you opened. When no map
applies, write `none — <reason>`.

## Acceptance criteria

Write checkable items that name the test or flow that passes. No bare "checks pass". The items must
agree with the tests that have to keep passing.

## Check every claim

A ticket that contradicts the code costs the agent extra runs.

- For every "X does Y", read the function that decides it. If the code disagrees with your source,
  say so in the ticket and state which one wins.
- When the ticket reuses a helper, read it and check that it covers what the ticket needs.
- Run a seam's command, or its list form when the test does not exist yet. Label a fact you did not
  run `unverified`.

## Claim marks

gx lints the paths, commands, flags, `-run` patterns and flow numbers that a ticket quotes. A name
that does not exist is a miss. Mark each thing the ticket creates, in "What to build" or "Acceptance
criteria":

- put one of the whole words `new`, `add`, `adds`, `added` or `adding` on the same line, within the
  five words before the name, or `(new)` directly after it
- mark a function name or a `-run` pattern itself
- for an unknown flag, mark the flag, or its command on a line with the flag
- for a flow, write "new flow N"

One mark covers later mentions. A name that a blocker marks as created is also fine. Write a literal
double opening brace as `\{{`.

Word a placeholder as prose (for example "the new test file of the package"), not as a code span.
Mark every test and file the ticket creates.

## No person-only work

Publish no ticket or acceptance criterion that only a person can do, such as a check on real
hardware, a check by eye that no tool can drive, or a human sign-off.
