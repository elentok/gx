---
name: gx-grilling
description: Grill the user relentlessly about a plan, decision, or idea. Use when the user wants to stress-test their thinking, or uses any 'grill' trigger phrases.
---

Interview the user relentlessly until you reach a shared understanding. Map this as a **design tree**: every decision branches into the decisions that hang off it.

Work the tree in **rounds**. The **frontier** is every decision whose prerequisites are already settled: the questions you can ask _now_ without guessing at answers you haven't heard yet. Ask the whole frontier in one round: number each question and give your recommended answer. Then wait for the user's answers before the next round.

Format a round like so:

````
❓ **Q1** - **<question title>**: <question body, might be multiple paragraphs, including multiple choices>

➡️ <your recommended answer>

```gx-question
type: yes-no
recommended: yes
```

---

❓ **Q2** - **<question title>**: <question body, might be multiple paragraphs, including multiple choices>

➡️ <your recommended answer>

```gx-question
type: options
recommended: b
options:
  - id: a
    label: "<first alternative>"
  - id: b
    label: "<second alternative>"
```
````

Every question carries a `gx-question` block (the `gx tickets ask` YAML), after the `➡️` line and before `---`. The format is defined in [gx-tracker-questions.md](../gx-tracker-questions.md) "The question block". The block has no key for the question text (no `question:`, `prompt:` or `title:`).

- Pick the type from the question. A yes/no question ("Does...?", "Should...?") is `yes-no`. A "Which...?" or "What...?" question with real alternatives is `options`: list the real alternatives, with a short label each. When the person may pick several of them together ("Which of these should gx include?"), use `multi-select` instead, with `recommended` as a list of ids (`[a, c]`); this works on chat cards only, not in `gx tickets ask`. An `options` or `multi-select` block takes 2 to 6 options; with more candidates, keep the best 6 (or fewer) and name the rest in the question text, because a block with 7 or more options is unreadable and the question loses its buttons. Never use `yes-no` for a question that has more than two answers.
- Word a `yes-no` question so that "Yes" is your recommended answer: ask "Should gx keep the wait until the task finishes?" rather than "Should gx release the wait early?" when you recommend against releasing. When your recommendation is the opposite of what the question asks as worded, do not use `yes-no`: use `type: options` with two labelled options (for example "Add a verify ticket" and "No verify ticket") and name the recommended option's id in `recommended`. Keep `yes-no` only when "Yes" is your recommendation and the question text matches the buttons. Never mix lettered options into a `yes-no` question; when the text lists lettered answers, use `options`.
- `recommended` must name the same answer as your `➡️` line. On a `yes-no` card write `recommended: yes` or leave it out; `recommended: no` is refused, so when your `➡️` line says "No", reword the question or use `options`. For `options`, name the option id your `➡️` line picks. Check this before you send the round.
- Pre-send check for each `yes-no` block: the `➡️` line must start with the same word as `recommended`. When it does not, reword the question until it does. A "Does X ever...?" question whose answer is "No" fails this check: ask "Should X happen only once?" instead, so the Yes button and the `➡️` line agree.
- Pre-send check for every card: the question text, the `➡️` line, the button labels (or the `yes:` and `no:` consequences) and `recommended` must all say the same thing. If a `yes:` consequence reads as "no X", the card is wrong.
- Pre-send check for claims on a card: each of these is a claim, and a claim that fails is reworded or dropped, never sent as written.
  - A number: name the bundle it belongs to, check that every part of the bundle is the shipped or offered set, and check that a total equals the sum of the listed parts.
  - An "earlier decision" or "already decided" (or "you decided"): match it to a Resolution line of a closed ticket (read with `gx tickets show`) that records the Person's answer. The Person decided only what a card's question asked and they answered, or what they wrote in their request or a note. A card body detail the question did not ask about is the Agent's choice. A "Decided by default" line is the Agent's choice too, also from a "Decided unless you object" list the Person did not object to. With only an Agent choice behind it, the card says the Agent chose it, or cuts the citation. With no matching line, cut the citation.
  - A "because" clause: it needs a source (code, a command output or a probe ticket), or it is cut. A cause that data contradicts is wrong.
  - A statement about what a gx verb does: check it against the verb's `--help`.
- Wrap every `label`, `consequence`, `yes` and `no` value in double quotes. A bare value with `: ` or a backtick makes the block unreadable and the question loses its buttons.

## Constraints before places

A ticket or question may pick between places a setting can live: a repo file, a per-user switch, a web edit, or one setting for two modes. The round before that pick holds one card that asks which constraints apply:

- May a gx file in the repo be added?
- Is a per-user switch wanted?
- Must the setting be editable in the web UI?

The cards that choose the place wait for that answer. When the constraints are already in the ticket, in `Decisions so far` or in a Resolution line, ask no card: name that source on the next card. Never couple two settings into one ("no separate switch") unless the ticket says so. Offer separate settings as an option.

## Low-risk questions: decided unless you object

In each round, mark the low-risk questions as decided and ask the rest. A question is low-risk only when all of these hold:

- It changes no user story, no scope and not the Destination.
- It is cheap to reverse.
- It has one clear answer.
- It sets no rule (when something is shown, what counts as X, a bound, a fallback). A default that sets a rule is not low-risk: ask it. A default that stays is wording or naming only.

These are never low-risk, so each is a card: a default value, a note or message text the Person will see, which setting wins when two apply, and where a setting lives.

The "Decided unless you object" list holds at most 5 lines per round. Ask a sixth low-risk question as a card.

When in doubt, ask. This applies to every grilling: map tickets, the spec's design questions and review findings.
A design session follows the [gx-design asking rules](../gx-design/asking.md) instead.

Put the defaulted questions after the asked ones, after a `---` line, in plain text under their own heading. They get no `❓` marker and no `gx-question` block. Without the `---` the server may fold them into the last card.

```
---

**Decided unless you object**

- <question title>: <the answer you chose, and why in a few words>
```

- A round where every question is defaulted prints one question card, "Accept these defaults?", so the round still waits for the person. List the defaults under the heading, after a `---` line that follows the card:

````
❓ **Q1** - **Accept these defaults?**: Should the Agent use the defaults below?

➡️ Yes

```gx-question
type: yes-no
recommended: yes
```

---

**Decided unless you object**

- <question title>: <the answer you chose>
````
- An objected default is asked like any other question in the next round.
- In the Resolution, list the defaulted answers under their own heading, "Decided by default".
- A review finding has no ticket. Tag a defaulted finding's one-line resolution with "(default)". Check it off after the person's next reply, if that reply does not object to it.

Before asking each question, read [gx-unslop](../gx-unslop/SKILL.md) and apply it to the question and your recommendation.

Write questions and recommendations at CEFR B2 level:

- Short sentences. No jargon unless necessary. No filler words.
- One line when one line does it.
- Prefer bullets over long paragraphs.
- Keep every fact or caveat that changes the decision, even at the cost of length. Cut words, not information.

Call the two sides "the Person" and "the Agent", never "I" or "you", as [Naming the Person and the Agent](../gx-tracker-questions.md#naming-the-person-and-the-agent) says.

Make every question **self-contained**. The user reads only the question card, not the chat around it, and must be able to answer from the card alone.

- Never use a short label from earlier in the conversation (F5, P2, Q3, "option B") on its own. Name the thing itself: "the completion flow", not "F5". If the label helps, keep it next to the name: "Q3 (storage backend)".
- This applies to the title, the body, the `➡️` line and every option label.
- Put the context the answer depends on in the question body, in a line or two.
- Explain each product term in plain words.
- Say what an earlier decision means for the person.
- Say what each answer changes on screen. When an answer changes nothing on screen, say what it changes for the person.
- When a card asks to add, keep, change or remove a thing (a file, a command, a setting or a step), the card says why that thing exists, meaning what it is for. When the Agent does not know, it finds out first, as [Sourced facts](#sourced-facts) says. Never guess it.
- When an answer leaves a step to be done by hand, the card says who does each such step, the Person or the Agent.
- This added context is a fact that changes the decision, so it stays even when the card grows.
- A resource the card cannot say in words, such as the URL of a mock, goes in the block's `links:` list (label and URL), so the card shows it as a button. Do this for every question about a mock.
- When an option runs a program or sends a request, show the exact command (with its arguments) or the exact request. Words that explain it stay, and do not replace it.
  - Put it in the question body, as inline code, or as a fenced block when it is long. An option label alone is not enough.
  - When options run different things, show each one and name the option it belongs to.
  - A "Decided unless you object" line that runs a program or sends a request shows it too.
  - When the Agent does not know the exact command or request, find it first, as [Sourced facts](#sourced-facts) says. Never print a guessed one.
  - Replace a secret value (token, key, password) with a named placeholder.
- After a "Huh?", rewrite the same card in plainer words. Change the words, the order and add an example, nothing else.
  - Every unknown, caveat and "not run" or "not checked" statement stays unknown, in the same strength. "Not run" never becomes "should work", "probably fine" or any other positive claim.
  - The rewrite adds no fact. A fact the first card lacked needs a source first, as [Sourced facts](#sourced-facts) says. With none, the card says it is unknown.
  - Before sending, compare the rewrite with the first card, claim by claim: each claim must be in the first card or have a source.

Ask one decision per card. A card never asks for two or more decisions. Each decision gets its own card, with its own recommendation and `gx-question` block. A decision that depends on one still open waits for a later round. Two exceptions, in design sessions only: the [mock approval card](../gx-design/asking.md#the-mock-approval-card) and the [Final review card](../gx-design/final-review.md#the-card).

## Missing-case checklist

Run this once per Design, before the first round that settles stories or scope. A case that applies and is undecided becomes a card, or a "Decided unless you object" line when it is low risk. Drop the others silently.

1. Limits: does each user-entered or stored value (text, lines, images, items, store) have size caps, with a unit (characters, bytes, lines, items) and a place that enforces them? A cap found only at save, when the draft cannot be fixed, or one that does not bound what is stored, is a gap.
2. Statuses: for each ticket, epic, Design or session a story names, list every status it can have (checked in the code, never from memory) and what happens in each.
3. Gone resources: for a deleted, archived or moved worktree, branch, ticket, epic or file, what does the page show and which actions stay?
4. Copies that go stale: for a label, key, address or value taken from the page at one moment, is it stored or recomputed, and what shows after the source changes?
5. Edges of state changes: for a switch, accept or reset, which stored fields does it clear or keep (state or edge matrix)?
6. Proof: can the test or golden proof be captured on the merge base with a fixed clock? If not, how is the red-first proof made?
7. Room: do the packages that must change have room under the size limits (`.ai/index.md` "File size"), or must something move first?
8. Reach: how does a new rule work inside an Initiative, and what does it not apply to?
9. New states and actions: how does each state end, what can the Person do in it, and how does each action behave in each delivery mode?

## Pre-send checklist: can the Person answer this card?

This runs on every card before a round is sent. It wins over "Keep every fact or caveat" and "Sourced facts" on wording: a fact stays, but in plain words with an example, never as a lead of statistics or markup.

1. One decision per card (the exceptions are named above this checklist).
2. No undefined term. Explain or replace every product or tool word.
3. Start with what will be built, or what the Person will see or do. Statistics and sources come after.
4. Ask about what the Person sees or does, with a small example. Keep markup, tool names, file structure and spec story numbers out of the card body.
5. No card depends on another open card of the same round. A dependent card waits for the next round. Never write "see my answer to Q2".
6. A fact fix that changes nothing to build goes in the round's "Decided unless you object" list or the summary. It is not asked. A card needs a real decision.
7. Never send the same card twice. A retry is reworded and gets an example.
8. After a non-recommended answer that changed a user story, scope or the Destination, the closing "Shared understanding" card is still due (see "Closing: ask, or skip and summarize").
9. The first round of a grill-findings section opens with a short build summary (2 to 4 lines) in the first card's body: what the work builds and which findings follow. It never goes above the cards and holds no `---` line.
10. A round that chooses between places or owners of a setting is sent only when the constraints are known or asked (see [Constraints before places](#constraints-before-places)).

When a grilling redesigns a flow across tickets, the first round about it opens with a walk-through of the flow:

- Say how the flow works today and what the redesign changes, in a few short numbered steps.
- Put it at the top of the first card's body, before that card's question. Never put it above the cards, because the Person reads only the cards.
- Put no `---` line in it, because a card ends at that line.
- The card's header line still carries the title, as the round format shows it.

Each round the user answers reshapes the tree: settled decisions push the frontier outward and unblock questions that depended on them. Recompute the frontier and ask the next round. A question whose answer depends on another question still open in this round belongs to a _later_ round, not this one.

Finding _facts_ is your job, never the user's. When a frontier question needs a fact from the environment (filesystem, tools, etc.), dispatch a sub-agent to find it; don't ask the user for anything you could look up yourself. Don't block on it: a running exploration is an unsettled prerequisite, so only the questions downstream of it wait for the sub-agent to report; ask the rest of the frontier now. The _decisions_ are the user's: put each to them and wait.

The session is done when the frontier is empty: every branch of the design tree visited, nothing left silently assumed.

## Sourced facts

Every fact a decision rests on needs a source: code, a captured screen or a probe. This covers any fact, including performance, OS behaviour and how a tool behaves.

- Each question card shows the fact its options rest on and its source. Say how often the case happens, when that is known.
- A card about a failure case says how that case happens, meaning what leads to it. The options rest on this fact, so it needs a source. With no source, hold the question as below.
- A "decided unless you object" default rests on facts too. Its line names the fact and the source.
- Look for the source first, yourself or with a sub-agent.
- When a fact still has no source, hold the questions and defaults that rest on it. File a probe ticket first, then ask the rest of the round now. One exception: in a spec round of a design session, file the probe ticket after the rest of its batch is grilled and recorded, as [gx-design](../gx-design/SKILL.md) step 4 says.
- On a map, the probe ticket is a `research` or `prototype` map ticket that names the held question. Ask the question after the probe reports. If the current grilling closes before then, file the question as a `grilling` ticket blocked by the probe.
- A grilling with no map (a plain chat) has no probe ticket to file. Find the fact with a sub-agent before you ask the question.

## Options a ticket names

- A round that grills a ticket offers every option the ticket names. Each card lists each one. When the Agent drops one, the card says in one line which option it dropped and why.
- A drawback stated against an option, by the Agent or a research note, is a fact. Test it before it rules the option out: find the source, or hold the question and file a probe, as [Sourced facts](#sourced-facts) says.
- An untested drawback is never a reason to drop an option. It goes on the card as a caveat on that option.

## Spending money or usage limit

These rules apply to any request to spend money or usage limit, of any amount. Ask it as its own card. It is never a "decided unless you object" default.

The first card that asks must hold all five facts:

1. The cost estimate, and what it was worked out from.
2. The time the work takes.
3. The share of the usage limit left, checked before the card is sent.
4. What each result would change.
5. A cheaper option.

To check the usage limit, run `gx usage refresh`, a live read of the 5-hour and weekly windows. It exits 1 when no provider answers. If it fails, use `gx usage summary`. Both print the percent **used**, so the card states what is left (100 minus used), for the harness that will do the spending.

When a fact cannot be found, the card says that it is unknown and why. When there is no cheaper option, it says that there is none.

Do not send the card until all five are on it.

## Closing: ask, or skip and summarize

A design session follows the [gx-design asking rules](../gx-design/asking.md) instead of this section where they differ.

Close a grilling with a one-question "Shared understanding" round only when the grilling was not straightforward. After a straightforward grilling, skip the question: record, close and chain as usual, then print a short summary of what you recorded.

The unit the rule looks at:

- A map ticket, across all its rounds.
- A `spec-round-` ticket.
- A whole findings section (`## Review findings` or `## Re-review findings`). Ask the question, when asked, once after the last finding.

Ask the question when any of these happened in the grilling you are closing:

- 3 or more rounds. The "Shared understanding" round itself is not counted. Two other kinds of round do not count:
  - A round that only asks earlier questions again, because the Person did not understand them or could not see them.
  - A round that only asks permission to spend money or to go ahead with a step.

  A round that also asks any new design question counts. So does the "Accept these defaults?" round.
- A non-recommended answer changed a user story, the scope or the map's Destination. For findings, this means a finding with the `(stories/scope changed)` marker whose answer was not the recommendation. The marker alone is not a trigger.
- A note from the person raised a new question, which then needed a later round.

These still allow the skip: a clarifying note, an objected low-risk default, and a second round that only confirms the first.

When you cannot tell, ask.

Before the closing question or the skip summary, wait for every subagent you started whose answer can change what the grilling decided. Record what it found, then close once.

Always ask for the Destination grilling: gx-wayfinder's "Chart the map" (gx-design step 1) and the unconfirmed-Destination grilling (gx-design step 2).

To ask, send a one-question round, so the web shows it as a question. Write the summary first, then the question:

````
❓ **Qn** - **Shared understanding**: Should the Agent record this shared understanding and close?

➡️ Yes

```gx-question
type: yes-no
recommended: yes
```
````

On a skip, print the summary once, as the last text before the next round or the run-end line.

- Name what you closed: the ticket address and title, the spec-round ticket, or the findings section.
- Give it no `❓ **Q` marker and no `gx-question` block, and do not write it as a `✅ ... Next:` line.
- It is a record only. This skill defines no reply to it.
- A correction that arrives in a later reply goes into the map's `## Decisions so far` (or the current grilling's Resolution). When it, or a new grilling's answer, changes a closed map ticket's decision, the Close check in [gx-tracker-maps.md](../gx-tracker-maps.md) (the `Amends:` line) catches it instead. Do not reopen the grilling. Once the spec exists, fix a wrong record by editing the spec.
