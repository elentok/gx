---
name: gx-presentation
description: Create or change a gx presentation (slides shown in gx web). Use when the person asks for a presentation, slides or a slide deck, and does not ask for a .pptx or a standalone HTML file or name another slide skill.
---

# gx presentation

A presentation is one JSON file. gx decides how it looks. The Agent writes only the content.

## When to use

- Use it when the person asks for a presentation, slides or a slide deck.
- Do not use it when the person asks for a .pptx or a standalone HTML file, or names another slide
  skill.
- When it applies, load no second slide skill.

## Before writing

1. Ask only about what is missing or unclear, such as the topic, the audience or the talk length. Ask
   nothing when nothing is missing. One round is usual. A second round is only for a new gap.
2. Show the outline inside the OK card: one line per slide, with its title and what is on it. Then
   wait. Write no slides before the OK.
3. After requested changes, show the outline in a new OK card and wait again.

"Just make it", or words that mean the same, skips the questions and the outline. Say what was picked
(topic, audience, length).

When nobody can answer in the chat, follow that session's rules for questions.

## Project and name

- The project is the one the person names, else the project of the chat's folder.
- Outside any project, or for a topic that is not about a repo, the project is `scratch`.
- The name is short: lowercase letters, digits and `-`. It never starts with a dot.
- When `create` says the name is used, pick another name. Never replace that presentation.

## Write and save

1. Write the JSON to a file in a temporary folder.
2. Run `gx presentations create <project:name> <file>`.
3. Fix every error and every warning, and save again. After `create` has succeeded, save as in
   "Change a presentation". Cut or split a slide to fix a warning.
4. Reply with the page link, the title, the number of slides and any warning left.

The command prints the page link. Send that link as it is, not a link to the file. When it prints only
the address `<project>:<name>` (no server, or the web UI is off), send the address. Do not look at the
drawn slides.

## Change a presentation

Apply the requested change directly, with no new outline. Ask only when the request is unclear.

1. Find the address. From a pasted page link, take the part after `#/presentations/`, drop a `?n=`
   query (the slide number), then percent-decode all of it to get `<project>:<name>` (the link holds
   `:` or `%3A`). Else run `gx presentations list`. Ask when more than one fits.
2. Run `gx presentations show <project:name>`. It prints the JSON, and the revision on stderr.
3. Edit that JSON and keep every `id`.
4. Run `gx presentations save <project:name> <file> --base <revision>`. When it refuses because the
   presentation changed, run `show` again and redo the change.

Quote an address that holds spaces or shell characters.

## Images

An image needs a presentation that exists:

1. `create` the presentation without the image.
2. Run `gx presentations add-image <project:name> <image>`. It prints a file name.
3. `show`, then `save` the slide with an `image` component whose `src` is that name.

## Slide format

```json
{
  "version": 1,
  "title": "Name of the presentation",
  "slides": [
    { "layout": "opening", "title": "Main title", "subtitle": "Optional" },
    { "layout": "content", "title": "Slide title",
      "columns": [
        [ { "type": "list", "items": ["One **bold** point", "Run `gx check`"] } ],
        [ { "type": "diagram", "source": "flowchart TD\n  A --> B" } ]
      ] }
  ]
}
```

- A presentation has at least 1 slide. The project is not a field.
- `opening`: `title`, optional `subtitle`. It also works as a section divider, anywhere.
- `content`: `title` and `columns`: 1 or 2 columns, each with 1 or more components, top to bottom.
  The slide title is not a component.

| type | fields | limits |
| --- | --- | --- |
| `text` | `text`, optional `lead` (larger first paragraph) | one paragraph each |
| `list` | `items`, optional `ordered` | at least 1 item, no nested lists |
| `cards` | `cards`: objects with `title` and `text` | 1 to 3 cards, one-column slides |
| `table` | `head`, `rows` | 2 to 5 columns, at least 1 row, each row as long as `head`, one-column slides |
| `diagram` | `source` (Mermaid) | must be drawable |
| `image` | `src`, `alt`, optional `caption` | `alt` is required |

- `**bold**`, `` `code` `` and `[label](https://...)` work in `text`, `lead`, list items, card text
  and table cells. A backslash escapes a marker. Every other string is plain, and other Markdown
  shows as written. Links are `http` or `https` only.
- Unknown fields and types, and missing or empty required fields, are refused.
- `id` is optional on slides and components, and gx fills it: 1 to 40 characters of `a-z`, `0-9` and
  `-`, unique in the presentation. List items, cards and rows have none.
- `image.src` is only a name that `add-image` printed: no web address, `data:` value or path. Images
  are PNG, JPEG, GIF or WebP, up to 20 MB.
- A warning comes for a slide with more than 100 words (title, subtitle, text, lead, list items,
  cards, table cells and captions), and for cards or a table in a two-column slide.

## Good slides

1. Write the deck's main answer in one sentence.
2. Reserve time for questions. Start with one content slide per speaking minute.
3. Use the opening layout for the main question and why it matters.
4. Give each body slide one point. Split independent claims.
5. Write each body title as a short sentence stating the point.
6. Read the titles in order. Fill gaps and cut repeats.
7. Keep only evidence that supports the title.
8. Use one column for a wide table, diagram or image. A diagram with many steps gets its own
   one-column slide.
9. Use two columns for a related pair. Put explanations beside visuals.
10. Use short text for a definition or a single explanation. `lead` is only an opening line above
    other content.
11. Use bullets for equal items and numbers for ordered steps.
12. Use 1 to 3 cards for independent items with a heading and detail each.
13. Use a table for shared measures. Label headers and units.
14. Use a diagram for branches, loops or links. Label each choice.
15. Use an image only when a visible detail supports the point. Generate a picture only when the
    person asks.
16. Count all visible words across both columns. Aim for 20 to 40 to start.
17. Review slides over 60 words. Cut or split before 90.
18. End with the answer and the next step.

Write no notes file unless the person asks.

## Question cards

Every question, and the OK, is a question card. Number the questions, give a recommended answer for
each, send one round at a time and wait. In a card, call the one who answers "the Person" and the one
who asks "the Agent", never "I" or "you".

Each card is the question, the recommendation, then a `gx-question` block. Cards are split by `---`.

````
❓ **Q1** - **Audience**: Who is the presentation for?

➡️ The Agent suggests new team members.

```gx-question
type: options
recommended: a
options:
  - id: a
    label: "New team members"
  - id: b
    label: "The whole team"
```

---

❓ **Q2** - **Outline**: Should the Agent write these slides?

1. How gx builds an epic: opening.
2. An idea becomes tickets first: diagram of the steps.

➡️ Yes.

```gx-question
type: yes-no
recommended: yes
yes: "The Agent writes the slides."
no: "The Person says what to change."
```
````

- `type` is `yes-no`, `options` (2 to 6 entries, each with `id` and `label`) or `text` (no other
  fields but `links`). The block holds no question text.
- `recommended` is `yes` or an option id, and agrees with the `➡️` line. On a `yes-no` card, word the
  question so that "Yes" is the recommendation.
- Wrap every `label`, `yes` and `no` value in double quotes.
