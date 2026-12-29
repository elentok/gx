# Asking rules

These rules decide which choices a design session asks the Person. They cover map tickets,
charting, spec questions, review findings and claim fixes.

## When to ask

Ask only when a choice:

- adds or drops a feature, screen, command or setting (leaving out what nobody asked for is not
  such a drop: [The value test](#the-value-test));
- changes or removes how something works today, beyond what the Person already asked for;
- sets how something looks, or the words users will read;
- spends money or usage limit, or can delete or rewrite data or published work;
- needs a fact or file only the Person has.

For example, ask about the words of a new button, title or message, and about whether an action that
deletes data has a confirm.

Decide every other choice alone and record it. This includes how an agreed feature behaves in
detail. Record it where the step records its answers. In a Resolution, list these choices under
their own heading, "Decided by default".

A detail in a card body that the question did not ask about is the Agent's choice, even when the
Person answered that card. Record it under "Decided by default", never as part of the Person's
answer.

- Checks, gates and ticket flow that a project ships are product behaviour, so the list above applies
  to them.
- Test fixtures, proof scripts, test plans and ticket splits are not: the Agent decides them.

A term or contradiction challenge from
[gx-domain-modeling](../gx-domain-modeling/SKILL.md) is asked only for a new concept.

## The value test

The plan holds only what the Person cannot do their request without. Take the part out. Can the
Person still do what they asked for?

- No: it stays.
- Yes: it is left out and listed in one line.

"Asked for" means the first request plus the Person's later answers and notes.

- An extra or a harmless rare case is listed, not asked. A harmless rare case gets the simple
  behaviour.
- Leaving out a part of the request is still a question.
- These always stay: anything that prevents data loss, a security hole, blocked accessibility or
  an unusable feature.
- An internal part (a new package, stored field or setting) stays only when a kept part needs it and
  nothing already in the project does the job.

## Harness parity

These rules apply only when the planned feature runs through, or depends on, a harness.

- Support for every harness gx supports always stays. Never ask whether to include one, and never
  list one as left out.
- When a harness cannot do a feature, ask the Person what to do. A harness fact that needs a real
  run is a probe, as for any such fact.

## The Left out list

In the spec the list is `### Left out` under `## Out of Scope`. Until the spec exists, each item
waits in the map's `## Out of scope`: add one line with
`gx tickets section --append <project:epic> "Out of scope" -`, starting `Left out (extra):` or
`Left out (rare case):`. [The spec step](spec.md#step-4-draft-the-spec) moves these lines into the
spec.

## A smaller version

Offer a smaller version of a part of the request that costs much and brings little. Check both in
the code first, and offer only when both are true:

- the Person's main goal still works without the part;
- the part needs something new that the project does not have, such as a screen, a stored setting or
  a background job.

Offer it in the Destination grilling. When the cost shows only later, offer it in that map ticket or
question round. Offer each part at most once, and keep the Person's pick.

The offer is one card with two answers, **Smaller** (recommended) and **Full**, and no time estimate.
It shows four short lines:

- what the smaller version gives;
- what the full version adds;
- what that addition costs, in plain words;
- what the Person does instead without it.

A request that is too big gets only the "too big" card
([SKILL.md](SKILL.md#detecting-the-next-step)). After **Keep it whole**, make no offer, at the start
or later. After **Narrow this Design**, a part named on that card counts as offered, and a different
part whose cost shows later still gets its one offer. A map with no "too big" card follows the rules
above, including one that already has a Destination and a Design in an Initiative.

On **Smaller**, put the dropped part in the map's `## Out of scope` with the reason "the Person chose
the smaller version". It is not under "Left out" and not on the Final review card. In a Design with
`initiative:` this is an **Out** answer: a seeded deferred item is set as
[Item states](SKILL.md#item-states) says, and any other part is never copied to the Initiative.

## The choice list

The choice list is the file `choices.md` in the map's folder under the ticket store.
[final-review.md](final-review.md#choice-list) says what it holds, its format and the card that
shows it to the Person.

The spec's new e2e flow list goes on it. A choice the list above would have asked is marked
"normally asked" (only the third-draft rule of [spec.md](spec.md) allows one).

The main session adds each choice to `choices.md` in the same step that records it: a Resolution,
the spec's `## Self-decided design questions`, a "(default)" resolution or a claim fix. The brief of
each subagent that can make a choice asks it to report its choices in its reply, and the main
session adds them.

## Before asking about a mock

Before you ask about a mock, open each mock link and check that it loads.
[gx-prototype](../gx-prototype/SKILL.md) says how for a `gx files url` link.

## The mock approval card

A design session asks one approval card per mock. In design sessions only, this card is an exception
to the one decision per card rule of [gx-grilling](../gx-grilling/SKILL.md).
[UI.md](../gx-prototype/UI.md#5-hand-it-over) holds the card's rules.

## Order in a round

Before you send a round, list the open questions. Send every one that depends on no other open
question. A question that depends on an open one waits for a later round.

In each round, scope and new-concept questions come first. A question that depends on one of them
waits.

## Cards about a failure case

- The card holds one concrete example of how it happens.
- When every other option is a refusal, one option lets the thing try again or recover, or the card
  says why no such option can exist.

## Rules of gx-grilling this file replaces

The rest of [gx-grilling](../gx-grilling/SKILL.md) stays in force. A design session has no "Decided
unless you object" list, no "Accept these defaults?" card and no "Shared understanding" card.

- "Low-risk questions: decided unless you object": the whole section. This covers its test for a
  low-risk question, the five-line limit and the sixth-question card, "When in doubt, ask", the
  list after the asked questions, the "Accept these defaults?" card and the objected default. The
  list above decides what is asked.
- "Pre-send checklist: can the Person answer this card?": the item that sends a fact fix to the
  defaults list (the fix goes in the summary), and the item that keeps the "Shared understanding"
  card due.
- "Closing: ask, or skip and summarize": the closing question and everything that triggers it. A
  grilling that closes does not ask. It waits for its subagents, then takes the skip path: print the
  short summary.

The Destination is still grilled for scope, in charting (step 1) and for an unconfirmed Destination
(step 2). Only its closing card goes.

## What stays

These stay as they are:

- a probe for a fact that needs a real run;
- a denied probe;
- the "too big" card;
- the money card;
- an unexplained mock difference;
- the request to merge a needed epic;
- the branch question of a one-Slice Design;
- every existing stop.
