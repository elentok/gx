# Lines that make plans grow

Research for `gx:simple-design/02`. Line numbers were read at `a8802fdf1`. Paths are under `skills/`
unless said otherwise. "less-questions" means `docs/specs/less-questions.md` on branch
`less-questions-design`, and the `gx:less-questions-impl` tickets. Its tickets 01 and 10 were done on
branch `less-questions-impl` (`64ef7083a`) when this was read, so `gx-design/asking.md` exists there
and not on `main`.

## Short answer

- One template asks for growth outright: `gx-to-spec/SKILL.md:85` and `:93`. Nothing pins it.
- The design review only looks for gaps. No line asks whether a story is worth building.
- "A scope exclusion is a design question" would turn every left-out item into a question card. This
  is the one real clash with less-questions and with this design's "leave it out and list it" rule.
- Coding has one line about size (`gx-implement/SKILL.md:13`).
- The "Left out" list fits in `choices.md` as one more section, shown as a block on the Final review
  card, with no new file and no new card.

## Ranked shortlist

1. **Reword** `gx-to-spec/SKILL.md:85` and `:93`.
2. **Reword** the scope-exclusion rule: `gx-to-spec/SKILL.md:30` and `gx-design/spec.md:41-44`.
3. **Reword** `gx-design/review-rubric.md:13` into the value check.
4. **Reword** `gx-design/review-rubric.md:40-41` so a gap is a finding only when it matters.
5. **Reword** the less-questions "decide every other choice" rule (`asking.md`) and its spec-ready
   pass (ticket 06) so each open item gets the least behaviour that works.
6. **Replace** `gx-implement/SKILL.md:13` with a link to the shared checklist, and link it from
   `gx-subagent-build.md:12`.
7. **Keep** "Prefer the correct fix" (`gx-design/SKILL.md:38-46`) and add one sentence: simplicity
   decides what is built, and between two clean solutions the one with less code wins.
8. **Reword** `gx-wayfinder/CHART.md:7` and `gx-to-tickets/SKILL.md:111`.

## Lines that ask for more

### Delete or reword

| File:line | Quote | Verdict and why |
| --- | --- | --- |
| `gx-to-spec/SKILL.md:85` | "A LONG, numbered list of user stories." | Reword: drop "LONG". Came in with the vendored skill (`8ef26fa58`), so no past failure is behind it and nothing is lost. |
| `gx-to-spec/SKILL.md:93` | "This list of user stories should be extremely extensive and cover all aspects of the feature." | Reword to the value check: a story stays only when it traces to the request or the feature fails without it; anything else is one line under `## Out of Scope`. Same origin. What "cover all aspects" may catch today (a missed case that loses data or blocks use) must be named in the new line. |
| `gx-to-spec/SKILL.md:30` | "a scope exclusion the spec would add ... [and a new piece of tooling] are design questions. Write no spec" | Reword: leaving out something the Person did not ask for is not a question. Leaving out part of the request still is. Keep the tooling half. Added by `44029fe4c` (follow-up work: "the writer returns scope and tooling as questions") so that work the Person may drop is not reviewed; the list before tickets now does that job. |
| `gx-design/spec.md:41-44` | "**Design question** (behaviour, scope, parity, which runners or harnesses it covers, each scope exclusion the spec would add ..." | Reword the same way, in the same ticket. "parity" and "runners or harnesses it covers" also invite extra coverage: a runner nobody named is left out and listed. |
| `gx-design/review-rubric.md:40-41` | "What did the spec silently assume that the map never decided?" / "What holes remain, or what question does the spec raise but not answer?" | Reword: a hole is a finding when it stops a story from working, loses data, breaks security or blocks accessibility. A harmless rare case goes on the left-out list and is no finding. Without a bound, each answered hole becomes a new rule or story. |
| `gx-wayfinder/CHART.md:7` | "fan out across the whole space ... surfacing the open decisions" | Reword: "the open decisions the request needs". Vendored text. The same step's "If this surfaces no fog ... stop" stays. |
| `gx-to-tickets/SKILL.md:111` | "Look for opportunities to prefactor the code" | Reword: prefactor only where a ticket needs it. The next sentences (move code to make room, chain shared registry files) stay. |
| `gx-implement/SKILL.md:13` | "Use DRY, KISS & YAGNI principles." | Replace with the link to the checklist. Added by `cd074607d` ("add notes"), no failure behind it. |
| less-questions `asking.md` (branch `less-questions-impl`) | "Decide every other choice alone and record it. This includes how an agreed feature behaves in detail." | Reword: the choice is the least behaviour that works; a harmless rare case gets the simple behaviour and one left-out line. |
| `gx:less-questions-impl/06` (not built) | "each state, rename and output shape ... for each failure: where the error shows, how long it stays, how the Person recovers, and what a server restart in the middle does; and the session states against the screens, with images, concurrency, click, empty, live and keyboard states" | Reword when it lands: the list is what to check, not what to build. An open item takes the existing or native behaviour. This is the largest new source of growth coming. |

### Keep

| File:line | Quote | Why |
| --- | --- | --- |
| `gx-design/review-rubric.md:14-18` | "Is each user story testable?", "Does every user story have an entry in ... `## Verification`?" | Fewer stories makes these cheaper. They add no scope. |
| `gx-design/review-rubric.md:19-36` | load window, verification helper, pointing elsewhere, view checklist, mock rules, sample text | Each was added after a failure (`2b6bda636` moved them; `44029fe4c` added the defect pair, `ef3f6eac5` the view checklist). Most are value checks already. |
| `gx-design/review-rubric.md:28-29` | "does it settle Escape, focus, shared counts ... and why a button is disabled?" | Keep: it applies only to a view the spec adds, and focus and Escape are accessibility. |
| `gx-design/review-rubric.md:48-54` | correct fix, pause kind, migration step | Keep. The pause line is itself a value check. |
| `gx-design/spec.md:45-47`, `:54-61`, `:68-73` | probe facts, readers of a changed name, refusal callers, fact checks | Keep. They stop broken work (`44029fe4c`, `d1ec5c3b2`). |
| `gx-design/spec.md:62-67` | view rules in the spec | Keep. Only the last sentence ("a design question") changes under less-questions. |
| `gx-design/SKILL.md:81` | "List the states from the current app and the decisions so far" | Keep: a missing mock state costs a second approval. |
| `gx-to-spec/SKILL.md:156-159` | "write its lists out inside the entry, even when this repeats another story" | Keep: a verify part reads only its own entries (`f67324854`). It grows the spec text, not the product; fewer stories shrinks it. |
| `gx-to-tickets/SKILL.md` "Variant fan-out", "Test-file fan-out" | split by variant and test file | Keep: they split work, they do not add it. |
| `gx-to-tickets/writer.md:185` | "Behaviour that must not change: one seam per state or variant of it." | Keep: regression tests (`66501398a`). |
| `gx-to-tickets/writer-checks.md` "Fixture rows exercised" | one assertion per seeded row | Keep: it catches a fixture that seeds nothing. |
| `gx-implement/SKILL.md` red run per new test, neighbour tests, mock check | | Keep: verification that catches real defects. |
| `gx-ticket-writing.md:4` | "Write what it needs, checked against the code, and nothing it cannot use." | Keep: already a value check. |
| `gx-wayfinder/SKILL.md:138` | "Add newly-surfaced tickets" | Keep: map tickets are decisions, not code. |

`gx-to-spec` lines 34-38 (fewest seams) and `gx-design/claims.md` push toward less or check facts only.
`gx-grilling/SKILL.md:6` ("relentlessly", every branch of the design tree) is outside the ticket's
file list; in a design session `asking.md` already filters what reaches the Person.

## Best places for a value check

1. `gx-to-spec/SKILL.md:93`, reworded: the writer is where stories are born.
2. `gx-design/review-rubric.md:13`, reworded from "Does every user story trace back to the map's
   Destination and Decisions so far?" to also ask "and does the request or the feature need it?" A
   story that fails is cut to the left-out list. The cut marks the finding `(stories/scope changed)`,
   so the existing second review (step 6a) checks the smaller spec.
3. `asking.md` "When to ask", reworded: the rule for every choice the Agent makes alone.
4. `gx-design/SKILL.md:38-46`: one added sentence next to "Prefer the correct fix".
5. The shared coding checklist, linked from `gx-implement/SKILL.md:13` and
   `gx-subagent-build.md:12`. The second link covers small tasks and chat handoffs.

`gx-design/review-rubric.md:37` ("Does anything creep past the map's `## Out of scope`") already
rejects a left-out item that returns, when the item is also in the spec's `## Out of Scope`.

## Pins and size limits

Text tests in `skills/skilltext/`:

| Line | Pinned by |
| --- | --- |
| `gx-to-spec/SKILL.md:85`, `:93` | nothing |
| `gx-to-spec/SKILL.md:28-30` | `TestGxDesignKnownQuestionsFirst` (`gx_grilling_card_rules_test.go`): "## Scope and tooling are design questions", "return each as a question with a suggested answer" |
| `gx-design/spec.md:41-44` | the same test: "each scope exclusion the spec would add", "each new piece of tooling", "each with a suggested answer" |
| `gx-design/review-rubric.md:13`, `:40-41` | nothing |
| `gx-design/review-rubric.md:28-29` | `TestDesignViewChecklist` (`split_limit_test.go`): "Escape", "focus", "isAnswered", "disabled", in the rubric and `spec.md` |
| `gx-design/SKILL.md:38` | the heading "## Prefer the correct fix" ends a section in `gx_design_rules_test.go:373`, `:412` and `gx_design_slices_test.go:13`. Keep the heading. |
| `gx-implement/SKILL.md:13` | nothing |
| `gx-subagent-build.md` | `check_rules_test.go:410-412`: the shell-rules link and the two callers' links |
| `gx-wayfinder/CHART.md:7`, `gx-to-tickets/SKILL.md:111` | no phrase pin found (`rg` over `skilltext`) |

Size limits:

| File | Now | Limit | Test |
| --- | --- | --- | --- |
| `gx-to-tickets/SKILL.md` | 16997 bytes | 17000 | `TestToTicketsFileSizes`: a reword there may not add more than 3 bytes |
| `gx-to-tickets/publishing.md` | 12391 bytes | 12500 | same; less-questions ticket 07 adds a line here |
| `gx-to-tickets/writer.md` | 13848 bytes | 15500 | same |
| `gx-to-tickets/writer-checks.md` | 6167 bytes | 7000 | same |
| `gx-to-tickets/SKILL.md` | | under 560 lines | `TestToTicketsSkillSize` |
| `skilltext/gx_design_rules_test.go` | 1000 lines | 1000 (sizeguard) | new pins need another file |

No size test was found for `gx-design`, `gx-to-spec`, `gx-implement`, `gx-wayfinder` or
`gx-subagent-build.md`. A new skill file joins the list in `skills/bundle_test.go`.

## Overlap with less-questions

| Line here | What less-questions does | How to avoid a clash |
| --- | --- | --- |
| `gx-to-spec/SKILL.md:30`, `gx-design/spec.md:41-44` | "A scope exclusion is still a question" (ticket 03) | Narrow it to leaving out part of the request. Change after ticket 03. |
| `asking.md` "adds or drops a feature, screen, command or setting" | the asking rule (done, ticket 01) | Say that leaving out what nobody asked for is not "drops a feature": it is listed, not asked. Without this the two designs contradict each other. |
| `gx-design/spec.md` step 4 | spec-ready pass, unrun failure cases (ticket 06) | Bound it as above, after ticket 06. |
| `gx-design/spec.md:106` | the writer decides from the first draft (ticket 03) | No change needed; its choices follow the reworded rule. |
| `gx-wayfinder/CHART.md` | entry-point research ticket in step 4 (ticket 06); charting asks only listed things | Step 2's wording change is separate. |
| `gx-design/review-rubric.md` | a finding for a listed choice that was never asked | Edit the same file after it. |
| `gx-to-spec/SKILL.md:85`, `:93`, `gx-implement/SKILL.md:13`, `gx-to-tickets/SKILL.md:111` | not changed by these entries | No clash. |

Also from less-questions, and worth one look: ticket 05 copies the refusals and limits of the nearest
command or control, and story 43 adds a retry option to some cards. Both can add behaviour. They are
consistency and recovery rules, so keep them.

## Where the Left out list fits

- **Spec:** the writer puts each left-out item in one line under the existing `## Out of Scope`. That
  keeps builders, the design review (`review-rubric.md:37`) and code review from adding it back.
- **Store:** `choices.md` gets a `Left out` section beside its choices, unverified claims, split
  details and review state (less-questions `### Choice list`). Only the main session writes it, and
  subagents report to it, as that spec already says. The build-from list for a design with no
  `choices.md` adds the left-out lines of the spec.
- **Card:** the Final review body gets a `**Left out**` block after its up to 10 choice lines, one
  line per item. It takes none of the 10 lines. It uses no `---` line and no "Decided unless you
  object" heading, because gx's round reader cuts a card there. The claim cards' "Not verified"
  block is the prior art. A count with a link would be shorter, but the map says the Person sees the
  list.
- **No-card rule:** "With no choice, split or fixed mock, there is no card" must also name left-out
  items.
- **Adding one back:** "A note changes what it names" covers it, and a note that adds a story already
  gets the focused re-review.
- **Tests:** ticket 07 plans a card template with 10 example lines and a round-reader test. Add the
  block to that template.

## Probe commands

The findings come from reading sources. The facts below came from commands, run in a checkout of the
repo (`$REPO`):

```sh
wc -c $REPO/skills/gx-to-tickets/SKILL.md $REPO/skills/gx-to-tickets/publishing.md $REPO/skills/gx-to-tickets/writer.md $REPO/skills/gx-to-tickets/writer-checks.md
rg -n 'trace back|testable|silently assume|holes remain|extensive|LONG|breadth|opportunities to prefactor|KISS|less code|scope exclusion|Scope and tooling|## Prefer the correct fix' $REPO/skills/skilltext
git -C $REPO log --date=short -S'extremely extensive' -- skills
git -C $REPO log --date=short -S'Use DRY, KISS' -- skills
git -C $REPO diff --stat main less-questions-impl -- skills
gx tickets show gx:less-questions-impl/06
gx tickets show gx:less-questions-impl/07
```
