---
name: gx-to-spec
description: "Turn the current conversation into a spec and write it to docs/specs/<epic-slug>.md: no interview, just synthesis of what you've already discussed."
disable-model-invocation: true
---

This skill takes the current conversation context and codebase understanding and produces a spec. Do NOT interview the user; just synthesize what you already know.

Specs live in the repo, not the issue tracker.

Change files with a file edit (Edit) or file write (Write) only, never `sed -i`, `cat >`, `cat >>` or a heredoc. Write the file first, then use it (for section text, write a file and pipe it with `gx tickets section ... -`). Run one command per call, because a blocked call runs nothing.

## Writer notes (only in a Design, which has a map)

With no map, write no notes. A continued subagent follows the same rules.

- **Read first.** When the map has a `## Writer notes` section, read it before step 1. Do not reread a research file, mock or code file the notes cover, unless the file changed since the recorded commit (`git log <commit>..HEAD -- <file>` for a file in the repo) or a new answer needs a fact the notes lack. Closed map tickets are still read in full, because a decision lives only in its ticket.
- **Save when you return design questions.** Before you return, write the section with `gx tickets section <project:epic> "Writer notes" -`. You still write no spec, no "Code areas" section and no claim list. The notes hold:
  - the commit the code was read at (`git rev-parse --short HEAD`);
  - the code areas found so far (files, entry points, test helpers);
  - the read list: each research file, stored mock and code file you read, with the facts learned from it;
  - your own claims so far, each with its proof, so the claim list can be built from them.

  Write files with their full path from the repo root. Put no `## ` heading in the text, because it would start another section: use `### ` headings or bullets.
- **Another round of questions.** Replace the section with the earlier notes that still hold plus your own. A replace that holds only the new reading loses the earlier work.
- **Spec written.** Save "Code areas" and the claim list (steps 4 and 5), then, only when the map has the section, blank the notes with `gx tickets section --clear <project:epic> "Writer notes"`. Flags go before the address.

## Scope and tooling are design questions

In a Design, only a choice on the [asking list](../gx-design/asking.md#when-to-ask) is a design question. That includes a scope exclusion the spec would add that no map decision or closed ticket made, when it leaves out a part of the request, and a new command or setting. List an extra or a harmless rare case under "Left out" and return no question for it ([the value test](../gx-design/asking.md#the-value-test)). Test tooling (a proof script, a test helper, a fixture) is not a question. For design questions, write no spec: return each as a question with a suggested answer, so the review never runs on work the Person may drop. Return all your questions in one reply: check the whole draft for questions before you return. Decide every other choice yourself, from the first draft, and list it under `## Self-decided design questions` in the spec: the question, the choice and the reason.

## Layout, spacing and focus are checked against the mock

In a Design, a choice that changes layout, spacing, placement, Tab order or focus is not yours or the implementer's to settle unseen. First read the stored mock state that shows the part (when the map has a stored mock) and the renderer code that draws it, and record the choice in Code areas as a claim with file and function. If the mock cannot hold it or the renderer disagrees with the mock, write no spec and return it as a design question with a suggested answer. If the mock shows it and the renderer matches, cite the mock state and do not ask.

## Process

1. Explore the repo to understand the current state of the codebase, if you haven't already. Use the project's domain glossary vocabulary throughout the spec, and respect any ADRs in the area you're touching.

2. Sketch out the seams at which you're going to test the feature. Existing seams should be preferred to new ones. Use the highest seam possible. If new seams are needed, propose them at the highest point you can. The fewer seams across the codebase, the better - the ideal number is one.

Pick the seams yourself and record each one, with its reason, under `## Testing Decisions` in the spec.

3. Write the spec using the template below, then write it to `docs/specs/<epic-slug>.md` at the repo root.

4. **Save the code areas** (only in a Design, which has a map). With no map, write no section. After
   the spec is written, save what you found about the code, so ticket writers do not explore it again:
   `gx tickets section <project:epic> "Code areas" -` on the map, one block per area:

   ```markdown
   ### <area name>

   - Stories: 1, 2, 5
   - Files: `path/to/file.go` (entry point `FuncName`), ...
   - Test helpers: ...
   ```

   When the design changes a name or identifier, add a block named "Readers of the old name": one
   line per reader, as file and function. Each reader the spec relies on goes into the claim list.

   A redraft replaces the section. Name only files that exist, each in backticks with its full path
   from the repo root. The spec file holds no file paths: they live only in this section.

5. **Save the claim list** (only in a Design). A claim is a statement about current code or behaviour
   that the design rests on. Collect the claim lists that end the closed map tickets' Resolutions,
   plus your own claims from reading the code, into
   `gx tickets section <project:epic> "Claim list" -` on the map, one line per claim:

   ```markdown
   - C1 (verified): <the claim>. Proof: <file, command or probe>
   - C2 (not verified): <the claim>. Proof: <file, command or probe, or "needs a real run">
   ```

   `verified` means you opened the proof and it shows the whole claim. Write "needs a real run" when
   only running something can settle it. A redraft replaces the section.

<spec-template>

## Problem Statement

The problem that the user is facing, from the user's perspective.

## Solution

The solution to the problem, from the user's perspective.

## User Stories

A numbered list of user stories. Each user story should be in the format of:

1. As an <actor>, I want a <feature>, so that <benefit>

<user-story-example>
1. As a mobile bank customer, I want to see balance on my accounts, so that I can make better informed decisions about my spending
</user-story-example>

The list covers the whole feature. In a Design, a story stays only when it passes [the value test](../gx-design/asking.md#the-value-test). Behaviour that does not change gets no story: when a story's work touches it, put its check inside that story's `## Verification` entry, because a verify ticket copies entries by story.

Before you write or redraft, check each answer the Person gave in a `spec-round-` ticket against every drafted story and the bounds and rules those stories rest on. Rewrite a story the answer contradicts or makes impossible in the same edit. When the answer itself leaves two readings, return a design question.

Check two kinds of fact before a story relies on them (also when you rewrite or add stories). A measured number (a duration, count, size or cost): re-measure it now, or cite a source made fresh in this session, with its name and date. A number you cannot check is written "not measured", no story or scope line rests on it, and it becomes a design question or a probe. A named Person step or UI action (a button, menu item, CLI verb, TUI key or web page action): find it in today's code, and record its file and function in Code areas as a claim. If it does not exist, the story says it adds that step as new work, or the step is dropped.

A story, a rule and a Verification entry state the rule as it stands. Add no note on what it was or what changed: no "(changed from ...)", "now", "no longer" or "was ..." about the spec. History lives in the closed map tickets.

## Implementation Decisions

A list of implementation decisions that were made. This can include:

- The modules that will be built/modified
- The interfaces of those modules that will be modified
- Technical clarifications from the developer
- Architectural decisions
- Schema changes
- API contracts
- Specific interactions

Give each named block its own `### <name>` heading, so tickets can cite it by a heading search.

When a stored mock holds a `data-mock-sample` element (text another program prints, with no source),
add a `### Sample texts` block. Write one line per text: mock path, state, part, the text, and that
it is a sample and not final. The block says that no product code matches or parses a sample, and
that a fake or test may print it only as arbitrary text, never asserted as the program's real
wording. Never tell the implementer to confirm or check the real wording. A Verification entry does
not expect a sample word for word.

Do NOT include specific file paths or code snippets. They may end up being outdated very quickly.

Exception: if a prototype produced a snippet that encodes a decision more precisely than prose can (state machine, reducer, schema, type shape), inline it within the relevant decision and note briefly that it came from a prototype. Trim to the decision-rich parts, not a working demo, just the important bits.

## Testing Decisions

A list of testing decisions that were made. Include:

- A description of what makes a good test (only test external behavior, not implementation details)
- Which modules will be tested
- The seams you picked, each with the reason for it
- Prior art for the tests (i.e. similar types of tests in the codebase)

## New e2e flows

The first line is fixed: `New e2e flows: N`. N=0 when the spec adds no Playwright flow. The guard
reads N from this line, so spell it exactly.

For each flow, list a title, the scenario, and why vitest or a Go test cannot cover it. In a
Design, you decide this list and it goes on the choice list
([asking rules](../gx-design/asking.md#the-choice-list)). Outside a Design, the Person approves it.
It is never asked in the create-tickets quiz.

## Verification

One entry per user story, by number. Or one block per group of stories, under a heading line
`Heading (stories N to M[, N][, N to M ...])`, optionally ending `, including 36a, 39b)`. Write a lone
story as one number (`stories 31` or `story 31`), not as a range to itself (`31 to 31`). A story
belongs to the group when it falls in any range or equals a single number. A verify ticket runs these against a temporary gx server after
the epic is built. Each entry lists:

- The flow-catalog flows to run for the story.
- The CLI and server verb checks (command, expected output or exit code).
- The new flows or scenarios to write, if the catalog does not cover the story. These become
  implementation tickets.

Each entry stands alone, because a verify part ticket copies only its own stories' entries. Name the
entry's surfaces and write its lists out inside the entry, even when this repeats another story. A
group block is copied whole, so it may rely on its own lines. The one outside reference is a Mock
states line, by its state name.

**First-draft check.** After drafting and before you return, fix the draft in place:

1. Search each entry for phrases that point elsewhere ("above", "below", "as in story N", "the same
   fixture as", "see", "likewise"). Rewrite each hit so the entry names its surface, fixture, flows
   and commands itself.
2. Look up every fixture or gxfixture scenario named in any entry. One that does not exist goes under
   the entry's new flows or scenarios to write, or is replaced by an existing one.
3. Check that each flow-catalog flow number or name an entry cites exists in the catalog.

A check that runs under load (while a test phase or a full check is running) must fit inside that
load window. State the measured duration of one run, the measured duration of the window and the run
count: runs times duration must fit inside the window with a margin. When they do not fit, ask for
fewer runs or spread them over several windows.

When the Design adds a verification helper (a gate, checker or lint that decides whether other work
is right), name one real defect pair before drafting that helper's gate stories. The pair is a real
past defect and its fix, not a hand-built case. State its runnable artifact format in one line (for
example self-contained HTML loaded in the same headless browser, not a "saved snapshot"). State the
expected helper output on each side: the defective side is caught, the fixed side is clean.

If the epic has no user-visible behavior (no web, CLI or server change), write one line saying so.

If the map has a stored mock (`$(gx tickets root)/<map-slug>/mocks/*.html`, where `<map-slug>` is
the map's bare epic slug, with no `project:` part), end `## Verification` with a
**Mock states** list. The stored mocks are the files directly in `mocks`, never `picks`.
The **Mock states** list: one line per approved state in each stored mock. Each line names:

- the mock path, in full: `$(gx tickets root)/<map-slug>/mocks/<NN>-<slug>.html`
- the state name
- the width
- the fixture scenario
- the part names in that state
- how to reach the state: the clicks, and what the fixture must add (for example holding an action
  while it runs)

`gx tickets verify-plan` reads the list in this form only:

- It opens with a line inside `## Verification` that starts, at column 0, with the literal text
  `**Mock states**` (text may follow on that line). A `### Mock states` heading does not count.
- Each state is a bullet starting `- ` at column 0. Indented continuation lines belong to it.
- The state name is its own field of the bullet. Fields split on commas or middle dots, and
  backticks around the name are ignored.

```markdown
**Mock states**

- `<state name>`, <mock path>, <width>, <scenario>, <part names>,
  <how to reach the state>
```

Story entries refer to a Mock states line by its state name. They do not repeat the look check. If a
line's fixture scenario does not exist yet, also list it under the new flows or scenarios to write.
With no stored mock, write no Mock states list.

With a stored mock, compare the finished spec with the mock: every state the spec needs is in the
list. Missing states go to the person as a small mock update before any ticket exists.

## Out of Scope

A description of the things that are out of scope for this spec.

In a Design, end with a `### Left out` heading: one line per item left out, extras first and then
harmless rare cases. Take in every `Left out (extra):` and `Left out (rare case):` line of the map's
`## Out of scope`. A redraft keeps the items the spec already lists.

## Further Notes

Any further notes about the feature.

</spec-template>
