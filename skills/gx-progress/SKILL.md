---
name: gx-progress
description: Writing or editing a skill that should show its steps in gx.
---

# Step list in gx

A skill shows its steps by running these commands at its own step changes:

- `gx agent progress start <step>... [--replace]`: declare the list.
- `gx agent progress step <step> [--detail <text>]`: start a step.
- `gx agent progress skip <step>`: pass over one step.
- `gx agent progress stop <reason>`: end early.
- `gx agent progress finish`: end the list.

All take `--json`.

`start --small-task merge|pr` also records the run for Small task stats. Only `gx-small-task` passes it.

## Limits

- A list has 1-12 steps.
- A name has 1-40 characters. Names are unique and matched exactly.
- A detail or reason is one line of at most 120 characters. A reason is not empty.
- `start` over a running list (neither finished nor stopped) needs `--replace`.

## Notes and refusals

The commands are safe to run unconditionally: outside a Chat session, with no server, or with no
list, they print a note and exit 0. So does `stop` on a finished list. An Exited session is refused.

## Step rules

- `step` marks earlier steps that are not skipped as done, and later ones as to do.
- `skip` skips one step.
- `stop` marks the current step, else the first to-do step, else the last.
- `finish` ticks every step that is not skipped.
- A `step` after `stop` or `finish` resumes the list.

## Links

A skill shows a link by printing it. A markdown link gives the label.

## A skill outside gx

It holds the commands in its own text and needs no link to this skill.
