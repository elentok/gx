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

## The question block

An optional fenced block in the `## Question` text, marked ` ```gx-question `, holds YAML. This is
the one definition of the format. No block means a free-text question.

```gx-question
type: options          # yes-no | options | text
recommended: b         # optional: an option id, or yes / no
options:               # options only: 2 to 6 entries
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
- `recommended` names one value. The UI shows a "Recommended" badge and preselects nothing.
- Wrap every `label`, `consequence`, `yes` and `no` value in double quotes. A bare value breaks the
  YAML when it holds `: `, ` #`, a backtick or a leading quote (`label: "Write `done: true`"`).
- `links` takes a `label` and an `http://` or `https://` `url` per entry. Use it for a resource the
  question depends on that words cannot carry, such as a mock's URL. The web card shows each as a button.
- Every type allows a free-text note from the person.
- `ask` fails with the reason on bad YAML, an unknown type, duplicate ids, or a `recommended` outside
  the options.
