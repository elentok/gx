# gx-wayfinder

Vendored from [mattpocock/skills](https://github.com/mattpocock/skills), path
`skills/engineering/wayfinder`. Author: [Matt Pocock](https://github.com/mattpocock). Licensed under
MIT, see `LICENSE`.

gx changed this skill: it is renamed to `gx-wayfinder`, it uses the "Map epics" section of
`gx-tracker-maps.md` for every ticket operation instead of upstream's setup step, and its
ticket-type calls link the `gx-` skills by path. In a map with `initiative:`, the "Out of scope"
operation asks the three-value Initiative scope question and records "later" through
`gx initiatives deferred add`. A research ticket that picks how to get data from a tool also asks for
its non-interactive interfaces, documented interfaces and terms. A research ticket whose probe was
denied stays open with a `Waiting for the Person` section until the Person sends the output.

gx removed upstream's Task ticket type. Manual work that the agent can do alone is now a `research`
ticket. Manual work that the person must do is a `grilling` ticket that hands them a checklist.

gx moved the "Chart the map" steps into `CHART.md`, so a session that resolves one ticket does not
load them.
