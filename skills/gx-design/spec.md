# Spec step (steps 4 and 4a)

Part of [gx-design](SKILL.md). SKILL.md's detection list sends you here; its rules (the
worktree rule, "Asking questions", "After every run") still apply. Pass a `gx agent model`
output to a subagent as [Skill conventions](../gx-local-tracker.md#skill-conventions) says.

## Step 4: draft the spec

First list the unrun behaviours: each behaviour a decision rests
on that has no source, as [Sourced facts](../gx-grilling/SKILL.md#sourced-facts) says. Each
failure case of an outside tool or service (offline, expired, revoked), and of the operating system
and file locks, is unrun until a source shows it. Print the list, or "none". When it has entries,
file their probe tickets and end the run with the run-end line, so the next run matches step 3.

**Spec-ready pass.** Then, before the spec writer starts, list:

- each state, rename and output shape the stories need;
- for each failure: where the error shows, how long it stays, how the Person recovers, and what a
  server restart in the middle does;
- the session states against the screens, with images, concurrency, click, empty, live and keyboard
  states.

The pass says what to check, not what to build: each open item gets the existing or simplest
behaviour. Decide or ask each open item under the [asking rules](asking.md). Each item you must ask
joins the known-questions round below, so the pass adds no round kind of its own. Give the spec writer the
decided items, to list under `## Self-decided design questions`.

Then list the known questions: the design questions you can already see in the map, meaning
`## Not yet specified` items, an item in the Destination that no `## Out of scope` line or closed
ticket settles, runner coverage the map never states, and the items the spec-ready pass
must ask. Print the list, or "none".
When it has entries that are on the [asking list](asking.md#when-to-ask), grill those in this same session (`gx-grilling`) and record the round as a
closed `spec-round-` ticket, as the rules below say, before you dispatch. This round counts toward
the 2-round cap. The writer decides the other entries. With "none" or nothing on the list, dispatch at once. Otherwise, or after the round, dispatch a subagent (model from `gx agent model worker`) to read [gx-to-spec](../gx-to-spec/SKILL.md) and follow it. Seed it with
the map body (Destination, Decisions so far), the map epic and the address of every closed map
ticket. List the addresses with `gx tickets show <project:epic> --brief`; do not paste ticket
bodies into the brief. Paste the short block of [gx-shell-rules.md](../gx-shell-rules.md) into it
as is.
Also seed it with the list of stored mocks under `<root>/<map-slug>/mocks/`. `<map-slug>` is the
map's bare epic slug, with no `project:` part: `<root>` already ends in the project folder.
The stored mocks are the files directly in `mocks`, never `picks`.
Name its commands in the brief: `gx tickets show <project:epic>` for the map,
`gx tickets show <project:epic/NN>` for a ticket and `gx tickets root` for `<root>`. Tell it to
read every closed map ticket in full, because a decision lives only in its ticket. When a
Resolution points to a linked research file, it reads that file too. For a file on a
`research/<name>` branch it runs `git show <branch>:<path> > <scratchpad file>` in one call,
without a checkout, then opens that file with Read (to read one section, find the heading's
line in the saved file and Read from there). When `<branch>` does not resolve, use
`origin/<branch>`. Never print the file to the shell. This redirect
only copies a committed file, so the edit-only rule allows it. Tell it to
read large files one at a time with Read, not a shell command.
Also tell it about the map's `## Writer notes` section: when the map has one, it reads that
first and follows [gx-to-spec](../gx-to-spec/SKILL.md) for what it may skip. Closed map tickets
are still read in full.
The spec is where the map's gaps first show, so tell the subagent to sort
every fact the map never decided:
- **Implementer's choice** (a name, a config key, an internal marker only, never a layout,
  spacing, placement, Tab order or focus choice): the spec says the implementer picks it, and
  moves on.
- **Design question**: only a choice on the [asking list](asking.md#when-to-ask). That includes each
  scope exclusion the spec would add that no map decision or closed ticket made, when it leaves out
  a part of the request. An extra or a harmless rare case goes under "Left out" with no question
  ([the value test](asking.md#the-value-test)). A new command or
  setting is a question; test tooling is not (a proof script, a test helper, a fixture). The subagent
  writes no spec and returns the questions, each with a suggested answer.
- **Every other choice** (how an agreed feature behaves in detail, test tooling, the new e2e flow
  list): From the first draft, the subagent decides every other choice and lists it in a
  `## Self-decided design questions` section of the spec: the question, the choice and the reason.
- **Fact that needs a real run, a probe, a prototype or a proof of concept** (how a tool or
  process behaves): a design question, never an implementer's choice. The spec never says the
  implementer confirms, checks or verifies it; the impl epic starts with no open question.
- **Sample text** (the wording of a `data-mock-sample` element in a stored mock): not a design
  question. The wording is a sample and not final. A behaviour that depends on the exact wording
  is still a fact that needs a real run, as the bullet above says.

Also tell it:
- After spec-round answers, follow gx-to-spec's answer check and its no-change-history rule before it redrafts.
- When the design changes a name scheme or identifier, search the whole repo for every reader of
  the old name (code, skills, tests, fixtures, docs) and list each as a file and function.
- When a command or verb starts to refuse an input, list its callers (skills, server, verbs) and
  say what each does with the refusal.
- When the spec adds a refuse or allow list over names, grep the launch code for every strip or read
  of that name class and list each hit.
- Save the result in Code areas as a block named "Readers of the old name"; each reader the spec
  relies on is a claim in the Claim list.
- When the design adds a view (a tab, a mode, a switch) or hides a part of a page, give each of
  these a rule in the spec: Escape in each view and with each layer open (card, sheet, dialog);
  where focus goes when a view opens, closes or switches, never into a hidden part; each count
  shown in more than one place, naming the one existing rule it reuses (for example `isAnswered`);
  what tells the Person why each button that can be disabled is off (a phone with the keyboard
  open too). An item the map never decided is sorted by the bullets above.
- When the design adds a control or replaces a control (picker, menu, switch, stepper, form): for a
  replaced one, list the old control's behaviour as read from the code (file and function), each item
  marked kept, changed or dropped. Give a rule for where focus returns after it closes or applies,
  what tells the Person why it or an option is disabled, which keys it takes and which clash with a
  focused input or a control around it, and what it shows when empty, unknown or at the default. A
  change, drop or state the map never decided is a design question with a suggested answer.
- A choice that changes layout, spacing, placement, Tab order or focus is a check, decided by no
  bullet above. Before writing it, read the stored mock state that shows the part and the renderer
  code that draws it (with no stored mock, the renderer only), and record it in Code areas as a
  claim with file and function. When the mock cannot hold the choice (another gap, no such element,
  another focus order) or the renderer disagrees with the mock, the subagent writes no spec and
  returns it as a design question with a suggested answer. When the mock already shows it and the
  renderer matches, it cites the mock state and does not ask.
- Each measured number a story or scope line relies on is re-measured now, or cited from a source
  made fresh in this session (name and date). Otherwise it is "not measured", and no story or scope
  decision rests on it.
- Each named Person step or UI action (button, menu item, CLI verb, TUI key, web page action) exists
  in today's code, recorded in Code areas as a claim with file and function. Otherwise a story adds
  it as new work, or the step is dropped.
- After a scope change, update the earlier ticket Resolutions and the mock scenario names that the
  change touches, so they agree.

After it writes the spec, the subagent also saves the map's "Code areas" section and claim list,
as gx-to-spec's "Save the code areas" and "Save the claim list" steps say. A redraft replaces
both. A subagent that returns design questions writes neither the spec nor those sections; the one
thing it does write is the `Writer notes` section, as gx-to-spec says. It
plans no ticket list and no sizes, and writes no ticket plan file and no `blocked_by`.

**Move the Left out lines.** You, not the spec subagent, do this once the spec file holds the items
under `### Left out`. When the map's `## Out of scope` has `Left out (extra):` or
`Left out (rare case):` lines, read it with `gx tickets section <project:epic> "Out of scope"` and
write it back with `gx tickets section <project:epic> "Out of scope" -`, without those lines and
with every other line word for word. With no other line, use
`gx tickets section --clear <project:epic> "Out of scope"`. This is the one allowed replace of that
section.

**Choice check.** You, not the spec subagent, run this after every draft the writer writes,
redrafts included, before you give the Person the spec link and before you set the design step to
`spec`. Compare each entry in the spec's `## Self-decided design questions` section, and each choice
the writer reported in its reply, with the "When to ask" list of the
[asking rules](asking.md#when-to-ask). Judge each one yourself, whatever the writer marked: an
unmarked entry that matches is asked. Not asked: a choice a closed map ticket already answers, words
an approved mock already shows, the wording of a `data-mock-sample` element, and a choice marked
"normally asked" under the third-draft rule below (that rule's three kinds are still asked, in a
further round even past the cap). Handle every other match as a design question the writer returned:
grill the Person in this same session, with the drafted choice as the suggested answer, and record
the round as a closed `spec-round-` ticket, which counts toward the 2-round cap. When an answer
differs from the drafted choice, dispatch the writer again under the redraft rules below, the
context-window check included. When every answer confirms the draft, keep the draft, mark each asked
entry as answered by that ticket, and go on.

You, not the spec subagent, hand the spec to the person: give its path as a `gx files url <path>` link, and never start an HTTP server.

If it returns design questions with suggested answers, grill the person in this same session
(`gx-grilling`), then dispatch the subagent again with the answers. Continuing the same subagent
is fine where the harness allows it. The returned questions are raw input: rewrite each under the
[self-contained card rule](../gx-grilling/SKILL.md) before you print it.
- **One round = one closed ticket.** Record each grilling round as one closed `grilling` map
  ticket with the slug prefix `spec-round-` (Question is the questions, Resolution is the
  answers) plus a Decisions so far line, appended as the Close operation in
  [gx-tracker-maps.md](../gx-tracker-maps.md) says. The next dispatch names these tickets
  with the other closed ones, so the writer reads the answers there. The `spec-round-` prefix is
  only for a round on design questions the spec writer returned, or on writer choices the Choice
  check asks. A grilling round on anything else, `## Not yet specified` questions included, never
  uses it.
- **2-round cap.** Count the `spec-round-` tickets, so the count survives `/clear`,
  auto-advance and detours. A detour never resets it. A question too big for one round becomes
  the next round.
- **A question in a note waits for the reply.** If a card's note asks a question instead of
  picking an option, answer it in this same session. The answer ends the turn with a new round
  or a confirm card, never with a `Next:` line: auto-advance would start the next session before
  the person reads the reply. This holds in the last round too. Only a reply that settles every
  open question may end the run.
- **Before each redraft**, run `gx agent context-window --fits spec-redraft`. On a stop, end the run
  with the run-end line.
- **From the third draft on**, the subagent also decides the open questions on the asking list and
  lists each under `## Self-decided design questions`, marked "normally asked". Three kinds are
  still always asked, in a further round if needed: scope and new things; spending money or usage
  limit; deleting or rewriting data or published work.
- **Research or prototype.** Only a question that needs research or a prototype becomes an open
  probe map ticket, never a `grilling` one. Choose `research` or `prototype` by gx-wayfinder
  [Ticket Types](../gx-wayfinder/SKILL.md#ticket-types), for both `--type` and the
  `wayfinder:<type>` label. File it after the rest of its batch is grilled and recorded, then stop
  without a redraft: the next run matches step 3 and resumes the map. The held question follows
  [Sourced facts](../gx-grilling/SKILL.md#sourced-facts).
- A spec never carries open design questions to the review.
- Set `--design-step spec` only after the draft is written and the Choice check is done.
- After the spec is written, add its choices and the ones the subagent reported to the
  [choice list](asking.md#the-choice-list).
- In a map with `initiative:`, after the spec is written follow [Item states](SKILL.md#item-states). The
  spec-round questions use [Scope answers](SKILL.md#scope-answers).

## Step 4a: claim check, pass 1

This is still the
spec step: report it as `spec` and leave `design_step` at `spec`. Run pass 1 as [claims.md](claims.md)
says. A fix on the [asking list](asking.md#when-to-ask) is asked of the person now, before the
review: a grilling round with the [claim cards](claims.md#claim-cards) of those fixes, recorded as
one closed `grilling` map ticket with the slug prefix `claim-round-` plus a Decisions so far line, as
the Close operation says. Check off each box in the step that takes its reply, as
[claim cards](claims.md#claim-cards) say. A fix off the list is already applied and checked, so with
no listed fix there is no round.
