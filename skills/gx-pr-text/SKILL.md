---
name: gx-pr-text
description: >-
  Write the title and body of an epic's pull request. Launched for tickets with `type: pr-text`.
disable-model-invocation: true
---

# gx PR Text

Write the pull request text for one epic. See [gx-local-tracker.md](../gx-local-tracker.md).

Run `gx tickets validate <addr>` on the ticket first. If it fails, stop and fix its frontmatter.

## Rules

- The title is the epic title.
- The body is a short summary, then a link to the spec when one exists (otherwise the epic
  description), then a checklist of the closed tickets.

Read the spec, the ticket titles and the diff yourself before writing.

## Notes from the person

When the ticket has a `## Notes from the Person` section, read its lines without the 4-space prefix
and follow them. Where a note conflicts with a default rule above, the note wins. Default rules the
notes do not touch still apply. The Resolution shape below (a `Title:` line and a `Body:` section) is
fixed whatever the notes say.

## Resolution

Write it with `gx tickets section <addr> Resolution -`:

- `Title:` one non-empty line.
- `Body:` a non-empty section; it runs to the end of the Resolution.

Then finish with `gx tickets set <addr> --iteration-status finished --commitless true`.
