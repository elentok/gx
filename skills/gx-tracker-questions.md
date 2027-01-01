# gx tracker: the question block

Part of the [gx local ticket tracker](gx-local-tracker.md). Read it before you write a `gx-question`
block, in `gx tickets ask` or in chat.

## Naming the Person and the Agent

In a question, call the one who answers "the Person" and the one who asks "the Agent". Never write
"I" or "you". This covers the title, the body, the recommendation, every `label`, `consequence`,
`yes` and `no` value, and a free-text question with no block.

- Write "The Agent renames the helper.", not "I rename the helper."
- Write "The Person merges the branch.", not "You merge the branch."

## Mock questions

For a web mock, gx refuses a question about a single difference: differences wait for the mock
review. Never ask about a part the mock cannot show (it lacks it, hides it or shows it twice).

While building, ask a mock question only about:

- removing an approved part (`unit:` key);
- a mock file that is missing or has no content;
- a whole screen that is not in the mock;
- a terminal difference.

A finish that rests on a rejected premise also still asks. A tool failure you cannot get past is not
a mock question and keeps its own rule.

A chain of follow-on tickets is not a question. Before you create the second follow-on in a row that
checked none of the states it inherited, run
`gx tickets mock hand-over <addr> mock-review --note "<text>"`.

## Gate cards

A gate ticket stays paused on purpose, so that the work it blocks (tickets or epics) does not start
until the Person answers. This rule covers every card of the gate, re-asks included. The card body
states:

1. What is held and why the gate holds, in terms of what the Person will see.
2. For each choice, what the Person does next and what happens to the held work. For "no", it also
   says what has to be fixed, who does it (the Person or the Agent) and what brings the question back.
3. Every step still left before release, in order, including merge, build, install and restart where
   they apply. A later card lists the steps left at that time and does not rely on an earlier card.

A gate card carries a `gx-question` block, and each choice consequence (`yes:` and `no:`, or
`consequence:` per option) names the Person's action.

Example:

> The billing epic is held because the export button downloads an empty file. The Person would ship
> that to every user. The fix is merged. Steps left before release: build, install, restart gx, then
> try the export.

```gx-question
type: yes-no
yes: "The Person has built, installed, restarted and tried the export. The billing epic starts."
no: "The Person writes what is still wrong in a note. The Agent fixes it and asks again."
```

## The question block

An optional fenced block in the `## Question` text, marked ` ```gx-question `, holds YAML. This is
the one definition of the format. No block means a free-text question.

```gx-question
type: options          # yes-no | options | text | multi-select (chat cards only)
recommended: b         # optional: an option id, yes on yes-no, a list of ids on multi-select
options:               # options and multi-select: 2 to 6 entries
  - id: a
    label: Keep the old route
    consequence: The Agent leaves the handler as it is.   # optional
  - id: b
    label: Replace it
links:                 # optional, any type: buttons on the card
  - label: Open the mock
    url: https://example.com/mock.html
```

- The block holds no key for the question text. `question:`, `prompt:` and `title:` make it fail to
  parse. The text goes in the card above the block (the `❓ **Qn**` line, or the `## Question`
  summary for `gx tickets ask`).
- `text` takes only `type` and optional `links`, because it has no options:

  ```gx-question
  type: text
  ```
- `yes-no` has fixed labels "Yes" and "No". It takes optional one-line `yes:` and `no:` consequences.
  Each is a flat string. A nested map (`yes:` with a `consequence:` key under it) is not accepted:

  ```gx-question
  type: yes-no
  recommended: yes
  yes: "The Agent renames the helper."
  no: "The Agent leaves it as it is."
  ```
- `options` takes `id`, `label` and an optional `consequence` per entry. Ids are unique.
- `multi-select` lets the person pick any number of the options. It is for chat cards only:
  `gx tickets ask` refuses it. Its `options` follow the same rules, and `recommended` is a list of
  option ids (`recommended: [a, c]`). Each gets the badge.
- `recommended` names one value on the other types. The UI shows a "Recommended" badge and preselects nothing.
  On `yes-no`, write `recommended: yes` or leave it out: `recommended: no` is refused. To recommend
  No, reword the question so Yes is the recommended answer, or use `type: options` with two labelled
  options and name the recommended option's id.
- Wrap every `label`, `consequence`, `yes` and `no` value in double quotes. A bare value breaks the
  YAML when it holds `: `, ` #`, a backtick or a leading quote (`label: "Write `done: true`"`).
- `links` takes a `label` and an `http://` or `https://` `url` per entry. Use it for a resource the
  question depends on that words cannot carry, such as a mock's URL. The web card shows each as a button.
- Every type allows a free-text note from the person.
- `ask` fails with the reason on bad YAML, an unknown type, duplicate ids, or a `recommended` outside
  the options.
