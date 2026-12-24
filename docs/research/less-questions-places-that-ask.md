# Places where a design session asks or stops

Research for `gx:less-questions/02`. Read at `0e2862bd3`. Paths are repo-relative.

## Answer

- A design session reads ask/wait rules in `gx-design`, `gx-grilling`, `gx-wayfinder`, `gx-to-spec`, `gx-to-tickets` and `gx-prototype`.
- **Smallest way to change only design sessions:** put one new section in `gx-design` that replaces the named `gx-grilling` rules, and add a one-line carve-out in `gx-grilling`. The `gx-grilling` phrases that tests pin then stay.
- **No web code reads a card title.** Two Go readers depend on card text: the "Shared understanding" title and the "Decided unless you object" heading. Both can stay as they are.
- **Full list:** recommended at `<root>/<map-slug>/choices.md` in the ticket store (`<root>` is `gx tickets root`). `gx files url` accepts that folder once the file exists.

## Things the spec must settle

1. **A direct conflict.** `skills/gx-wayfinder/SKILL.md:79` says a grilling agent that answers its own questions "has broken this". The design rule must override it, or decided grilling tickets break it.
2. **Defaulted findings would stall.** `skills/gx-grilling/SKILL.md:96` and `skills/gx-design/review.md:27-28` check a defaulted finding only after the Person's next reply. With no card there is no reply, so detection step 6 matches again.
3. **The "Not verified" list loses its carrier.** `skills/gx-design/claims.md:73-84` attaches it to the first card of a claim or findings round. It could move to the final review's full list.
4. **Where the final review sits.** The split card comes after `draft` and before any writer (`skills/gx-to-tickets/splitting.md:71-72`), and no ticket exists until `publish`. Putting the final review there covers the split, the plan and the step 7 mock compare.
5. **Questions that can still follow the final review:** a mock difference or a lost approved part at step 7 (`skills/gx-design/SKILL.md:84-87`), and merging a needed epic at step 8 (`skills/gx-design/slices.md:26-31`). Step 7 should run the mock compare before the review.
6. **The review needs a "done" mark**, or a fresh run asks again. `tickets/schema/flow.go:25` has no step for it. A checkbox in the list file, or reuse of `create-tickets` plus a mark, avoids a schema change.
7. **Test trap.** `skills/skilltext/split_limit_test.go:76` bans the words "quiz" and "trigger" in step 7 of `slices.md`.
8. **Size caps** for added text: `gx-to-tickets/SKILL.md` 17000 bytes and `publishing.md` 12500 bytes (`skills/skilltext/to_tickets_split_test.go:13`).

## Rules in gx-design

"Change" for a card means: ask only when it is on the Person's list, else decide and record.

### SKILL.md

| Lines | Trigger | Verdict |
| --- | --- | --- |
| 56-64 | Which grillings run, including the create-tickets quiz | change: drop the quiz, point at the new rule |
| 66-69 | Never `gx tickets ask`; questions are printed rounds | keep |
| 71-74 | Every question to the Person is a card | keep |
| 72-73 | A mock is linked from the card | change: the Agent opens each link first |
| 75 | A checklist ticket ends the turn with a "work done?" card | change: the Agent does what it can, then one checklist |
| 81 | Ask about a mock only after its states cover the list | keep (looks) |
| 84-87 | Unexplained mock difference or lost part at step 7 | keep (looks) |
| 101-108 | Denied research probe: card, run ends | keep (only the Person can run it) |
| 112-114, 134-136 | Report a note; stop on a name clash | keep |
| 129-133 | Stop: design is past Branch | keep |
| 150-151 | Permission prompt for edits outside the start folder | keep |
| 164-167 | Stop on a broken Initiative link | keep |
| 185-186 | Charting ends the run | keep |
| 187-191 | Seeded candidates are grilled | change: ask only scope |
| 192-229 | "Too big" card: Promote, Narrow, Keep | keep (scope) |
| 230, 286-303 | Scope questions with In, Later, Out | keep (scope) |
| 237-238 | No idea given: ask for it | keep |
| 242-245 | Unconfirmed Destination is grilled | keep (scope), without the closing card |
| 248-251 | Stop: ticket done or blocked | keep |
| 254 | Turn open questions into tickets before asking | keep; add "scope and new concepts first" |
| 284 | Step 9: report Slices and stop | keep |
| 324-330, 342-360 | Run end and chaining | keep |

### ticket.md and spec.md

| Place | Trigger | Verdict |
| --- | --- | --- |
| `ticket.md:17-19`, `26-27` | Ticket waiting for the Person, denied probe | keep |
| `ticket.md:28-32` | Grilling ticket: round of cards, checklist | change: may close with no card |
| `ticket.md:33-35` | Prototype ticket | keep (looks) |
| `spec.md:9-12` | Unrun behaviours become probe tickets, run ends | keep |
| `spec.md:14-20` | Known questions are grilled before the spec writer | change |
| `spec.md:41-44` | "Design question" includes parity, runners, new tooling | change: scope stays asked, tooling and test choices are decided |
| `spec.md:45-47` | A fact that needs a real run | keep, as a probe, not a card |
| `spec.md:85-88` | Returned design questions are grilled | change: the Agent answers the rest itself |
| `spec.md:89-95` | One round = one `spec-round-` ticket | keep for asked rounds |
| `spec.md:96-98` | 2-round cap | keep |
| `spec.md:99-105` | A question in a card note waits for the reply | keep |
| `spec.md:106-108` | From the third draft the writer decides alone | change: from the first draft, for anything off the list |
| `spec.md:109-115` | Question that needs research or a prototype | keep |
| `spec.md:124-127` | Claim fix that changes a design decision: claim cards | change: card only when scope changes |

### review.md, claims.md, slices.md, review-rubric.md

| Place | Trigger | Verdict |
| --- | --- | --- |
| `review.md:20-32` | Step 6 grills every unchecked finding and claim box | change: apply fixes, ask only list items, check boxes |
| `review.md:38-49` | A finding changes a stored mock: prototype ticket | keep (looks) |
| `review.md:65-72` | Step 6b grills re-review findings | change, as step 6 |
| `review.md:74-79` | Wrong claims from pass 2 force one more round | change: fix and check off, no card |
| `claims.md:54` | A box stays unchecked until the Person accepts | change |
| `claims.md:63-71` | One yes/no card per wrong claim | remove |
| `claims.md:73-84` | "Not verified" list on the first card | change: move to the full list |
| `slices.md:26-28` | Ask to merge a needed epic | keep (only the Person merges) |
| `slices.md:30-31` | Ask which branch to start from | keep (my judgement: a wrong base is costly) |
| `review-rubric.md:44-45` | Self-decided question that changes scope is a finding | keep; also check the choice list |

`claim-check.md` and `amend-spec.md` hold no ask rule.

## Rules in gx-grilling

All of `skills/gx-grilling/SKILL.md` is shared. "Override" means: keep the text, and replace it for design sessions only.

| Lines | Rule | Verdict |
| --- | --- | --- |
| 6-8 | Interview relentlessly, ask the whole frontier | override |
| 41-51 | Card format and pre-send checks | keep |
| 53-62 | Low-risk test; a default that sets a rule is asked | override |
| 64 | "When in doubt, ask", naming map tickets, spec questions and findings | override (carve-out here) |
| 66-93 | Defaults list and the "Accept these defaults?" card | override: no card; the choice is recorded |
| 94-95 | Objected default asked again; "Decided by default" | keep the record |
| 96 | Defaulted finding waits for a reply | override |
| 134-142, 144 | Pre-send checklist items 1 to 5 and 7 | keep |
| 143 | Item 6: fact fix goes to the defaults list | override: apply it |
| 145 | Item 8: closing card still due | override |
| 146-153 | Item 9, build summary, and the walk-through on the first card | keep |
| 157-159 | Decisions are the user's; done when the frontier is empty | override |
| 161-171 | Sourced facts, probe tickets | keep |
| 173-177 | Offer every option the ticket names | keep for asked cards |
| 179-195 | Money or usage limit card | keep (money) |
| 197-236 | "Shared understanding" card | override: removed |
| 223 | Always ask for the Destination grilling | override |
| 238-243 | Skip summary, later corrections | keep |

### Who else uses these rules

| Skill | Use |
| --- | --- |
| `gx-initiative/SKILL.md:15-17`, `gx-small-task/SKILL.md:27` | Full grilling rules |
| `gx-start-design/SKILL.md:17,30`, `gx-promote-to-design/SKILL.md:16,24`, `gx-fork/SKILL.md:18,45` | Card format only |
| `gx-investigate/SKILL.md:199` | Round format |
| `gx-wayfinder`, `gx-prototype`, `gx-to-tickets` | Used by design sessions, and each can also run alone |

`gx-small-task` already narrows grilling from its own file (`gx-small-task/SKILL.md:27`), so a caller override has a precedent.

### Smallest change

- Add the rule to `gx-design` (a section under "Asking questions", or `asking.md` next to it). It lists the replaced rules above and the Person's list.
- Add one sentence in `gx-grilling` at lines 64 and 197: a design session follows the `gx-design` rule instead. Without it, an agent reads line 64 as applying to design tickets and findings.
- In `gx-wayfinder`, `gx-prototype`, `gx-to-spec` and `gx-to-tickets`, write changes as "in a Design". Those skills can run outside a design session.
- A new file goes in the list at `skills/bundle_test.go:109-118`.

## Rules in the other skills

| Place | Trigger | Verdict |
| --- | --- | --- |
| `gx-wayfinder/SKILL.md:79` | HITL tickets resolve only with a human | override in a Design |
| `gx-wayfinder/SKILL.md:83` | Manual-work checklist, wait for "done" | change: the Agent first runs what it can |
| `gx-wayfinder/SKILL.md:135-136` | Grill when in doubt; check facts | keep |
| `gx-wayfinder/SKILL.md:146-152` | Denied probe | keep |
| `gx-wayfinder/CHART.md:6` | Grill the Destination | keep (scope) |
| `gx-wayfinder/CHART.md:7` | Grill the frontier breadth-first | change: ask scope and new concepts, ticket the rest |
| `gx-wayfinder/CHART.md:7` | No fog: stop and ask how to proceed | keep |
| `gx-wayfinder/CHART.md:17` | Closing round after charting | remove in a Design |
| `gx-tracker-maps.md:19-22` | Confirm a seeded Destination | keep |
| `gx-domain-modeling/SKILL.md:44-58` | Challenge terms and contradictions with the Person | change: ask only for a new concept |
| `gx-prototype/SKILL.md:12` | Ask which prototype branch fits | change: the Agent picks |
| `gx-prototype/SKILL.md:26` | Mock link on the card | change: add "open it first" |
| `gx-prototype/UI.md:104-106` | Hand over, then a pick card | keep (looks) |
| `gx-prototype/LOGIC.md:54-56` | Logic demo ends with a question card | change: card only for a behaviour on the list |
| `gx-to-spec/SKILL.md:30` | Scope exclusion or new tooling is a question | change: keep scope, drop tooling |
| `gx-to-spec/SKILL.md:95` | An answer with two readings returns a question | keep for asked answers |
| `gx-to-spec/SKILL.md:97` | Unmeasured number becomes a question or probe | change: probe or decide |
| `gx-to-spec/SKILL.md:140-141` | Person approves the new e2e flow list | change (testing) |
| `gx-to-spec/SKILL.md:198` | Missing mock states go to the Person | keep (looks) |
| `gx-to-tickets/publishing.md:20-21`, `splitting.md:66-108` | Split card, waits, even unattended | change: the Agent confirms, and the split goes on the final review |
| `gx-to-tickets/publishing.md:64-82` | Create-tickets quiz on four triggers | remove in a Design (how work is split) |
| `gx-to-tickets/quiz-format.md:21-35` | Quiz questions, iterate until approval | remove in a Design |
| `gx-to-tickets/retry-and-resume.md:3-5,43,50` | The split card is the one pause | change with the split card |
| `gx-to-tickets/prefactor-tickets.md:10-12` | Ask while authoring about an export limit | change: the Agent decides |
| `gx-to-tickets/mock-parts.md:23-27` | Unexplained mock difference is a question | keep (looks) |
| `gx-ui-check/SKILL.md:24-26` | `gx tickets ask` when the browser fails to open | keep; it already conflicts with `gx-design/SKILL.md:66` |
| `gx-research/SKILL.md:60-80` | Denied probe request | keep |
| `gx-follow-up/SKILL.md:33,48-49` | Asks only when attended and unsure | keep |

`gx tickets draft confirm-split` only records the split (`cmd/ticketsdraft/splitcard.go:17`). Its help text says "the Person confirmed", which would be wrong if the Agent runs it.

## Tests that pin these rules

The overrides above need no change to a `gx-grilling` pin. A removed or reworded rule breaks these.

| Test (file:line) | Pins |
| --- | --- |
| `skills/skilltext/gx_design_rules_test.go:142` | `spec.md` note-question rule; `SKILL.md` run ends, no `ask` |
| `:235` | `gx-grilling` names gx-design steps 1 and 2 |
| `:257` | `spec.md` grills in place, 2-round cap, third-draft rule, self-decided section |
| `:388` | Step 6 mock rule and prototype ticket |
| `:427` | `spec-round-` scope |
| `:445` | `gx-grilling` low-risk text, "When in doubt, ask", defaults card; step 6 `"(default)"` |
| `:469`, `:501`, `:511` | `gx-grilling` "Shared understanding" rule |
| `:555` | Unrun behaviours listed before the spec writer |
| `:574`, `:590`, `:604` | `gx-grilling` card wording rules |
| `:615` | Prototype pick asked as a card |
| `:771` | Charting waits for research, then "Ask the closing round once" |
| `:834` | Claim cards and the "Not verified" list |
| `:940` | Money card |
| `skills/skilltext/gx_grilling_card_rules_test.go:11` | Low-risk rule-setting default, 5-line cap |
| `:24` | Pre-send checklist items, including 6 and 8 |
| `:50` | `spec.md` known questions, new tooling, scope exclusions |
| `skills/skilltext/gx_design_initiative_rules_test.go:25` | "Too big" card and scope answers |
| `skills/skilltext/split_limit_test.go:63` | Quiz heading and `quiz skipped: no trigger fired` |
| `:76` | Step 7 holds no "quiz" or "trigger" |
| `skills/skilltext/to_tickets_split_test.go:50` | Split card heading, answers, `confirm-split` |
| `skills/skilltext/mock_guidance_test.go:54` | Mock differences are questions; missing states go to the Person |
| `skills/skilltext/mock_rules_test.go:32` | Mock approval text in several skills |
| `server/sessions/prompt/design_detector_contract_internal_test.go` (`TestGxGrillingAllDefaultedTemplate_IsGrilling`) | Reads the "Accept these defaults?" template from `gx-grilling` |

In `skills/*_test.go`, only the file lists (`bundle_test.go`, `duplicates_test.go`) touch these skills. I found no rule wording pinned there.

## Server and web code that reads this text

| Place | Reads | Effect of the change |
| --- | --- | --- |
| `grillround/grillround.go:77-113` | Heading "decided unless you object": cuts a card there, counts the list's words | None if kept. The final review card must not use that heading or a `---` line above its block |
| `grillround/count.go:98-117`, `conversations/conversations.go:80-82` | Card title "shared understanding" marks the close round | No new marks in designs; other grillings still use it |
| `cmd/evolve/evolve_map.go:118,150` | Close rounds are left out of the many-rounds flag | The final review round counts as a normal round |
| `cmd/evolve/evolve_map.go:40` | `spec-round-` slug, round cap | Unchanged |
| `designstats/faults.go:85`, `:150` | Findings sections; `spec-round-` and `claim-round-` slugs | No new `claim-round-` tickets. A new ticket prefix for the final review would count as a ticket window |
| `server/epics/mapprogress.go:75`, `:121-132` | Checked and total findings, shown as "N of M" | Unchanged if findings stay a checklist |
| `server/sessions/chat/roundparse/round.go:36` | Card header, body and block; no title is special | None |
| `server/stats/statsgrilling.go:19` | Question and word counts per day | Shows the drop, as the map notes |

- Web: the only hits are test fixtures (`webui/src/design/ChatLog.test.tsx:1348-1380`). No product code in `webui/src` matched the titles or headings.
- Test fakes print the old format (`testutil/agentfake/design.go:70-75`, `testutil/gxfixture/catalog/claimcards.go:22`). They keep working, but they no longer model a design session.

## Where choices are recorded today

| Place | Holds | Source |
| --- | --- | --- |
| Map ticket Resolution, and map "Decisions so far" | Grilled and researched decisions | `gx-tracker-maps.md:58-73` |
| "Decided by default" inside a Resolution | Accepted defaults | `gx-grilling/SKILL.md:95` |
| One-line finding resolution tagged "(default)" | Defaulted findings | `gx-grilling/SKILL.md:96` |
| Spec `## Self-decided design questions` | Third-draft choices only | `gx-design/spec.md:106-108` |
| Spec `## Testing Decisions`, `## Implementation Decisions` | Seams and build choices | `gx-to-spec/SKILL.md:38,101-126` |
| Claim box `Fix:` line | Fact fixes | `gx-design/claims.md:47-61` |
| Draft manifest `no_split_reason`, `slices:` | Split choice | `gx-to-tickets/splitting.md:45-46` |

None of these holds every choice.

### Recommended: one file, `<root>/<map-slug>/choices.md`

- It sits beside `mocks/` and `claim-check/` in the map's ticket-store folder.
- The link opens the list alone, and it works from the first map ticket, before a spec exists.
- It outlives the design worktree, which the server can remove.
- Cost: it is written with Edit or Write, with no lock. Decisions are written by the main session, so this should be safe.
- Other choice: a map section written with `gx tickets section --append`. It has safe writes, but its link opens the whole map, from the initial prompt down.
- The spec is a weaker home: it does not exist during the first map tickets.

`gx files url` results: it accepted a map's `ticket.md`, a claim pass file, a stored mock and a spec in a worktree. It refused `choices.md` while that file did not exist (`path-not-allowed`), so the file must be written before the card is built. The store is a built-in root (`server/hostedfiles/hostedfiles.go:82-85`).

## Coverage

Searches, from the repo root:

```sh
rg -n 'gx-grilling' skills --glob '*.md'
rg -n -i '\b(ask|asks|asked|asking|stop|stops|wait|waits|confirm|approve|approv\w*|the [Pp]erson|the user|human|card|round)\b' skills/gx-domain-modeling skills/gx-ui-check skills/gx-follow-up skills/gx-resolving-merge-conflicts skills/gx-unslop skills/gx-shell-rules.md skills/gx-local-tracker.md skills/gx-ticket-sizing.md skills/gx-ticket-writing.md skills/gx-tracker-{epics,frontmatter,forking,repair,follow-ups}.md
rg -n -i 'ask|person|stop|wait|card' skills/gx-to-tickets/writer.md skills/gx-to-tickets/writer-checks.md
rg -n -i 'shared understanding|decided unless|decided by default|self-decided|accept these defaults|spec-round|claim-round' --glob '*.{go,ts,tsx}' .
rg -n -i 'decided by default|self-decided|accept these' --glob '*.md' skills
rg -ln -i 'grill' --glob '!*_test.*' --glob '*.{go,ts,tsx}' .
rg -n '\.Shared\b|Shared:' --glob '*.go' .
rg -n '^func (Test|grillingSkip)' skills/skilltext
```

- Read in full: the `gx-design` step files and rubric, `gx-grilling/SKILL.md`, `gx-wayfinder/SKILL.md` and `CHART.md`, `gx-tracker-maps.md`, `gx-to-spec/SKILL.md`, `gx-to-tickets` (`SKILL.md`, `publishing.md`, `quiz-format.md`, `splitting.md` and the short side files), and `gx-prototype` (`SKILL.md`, `UI.md`, `LOGIC.md`, `MOCK.md`).
- `gx-to-tickets/writer.md`, `writer-checks.md` and `fix-tickets.md` were searched or read for asks. Writers never ask the Person.
- The server list comes from text search. It does not prove that no code reads another section a later design adds or renames.
- No test was run: this is a docs-only change.

## Probe commands

```sh
R=$(gx tickets root)
gx files url "$R/less-questions/ticket.md"                        # accepted
gx files url "$R/less-questions/choices.md"                       # refused: the file did not exist
gx files url "$(fd -a pass-1.md "$R" | head -1)"                  # accepted
gx files url "$(fd -a -e html . "$R" | head -1)"                  # accepted
gx files url "docs/specs/$(ls docs/specs | head -1)"              # accepted
```
