## Planning the verify tickets (step 6)

Write a plan file (YAML). Per story with user-visible behaviour it lists
the story number, its scenario group, its items by kind (web flow, CLI check, Go test run, skill
quote) and its mock states by name, plus the fixture scenario. gx does the estimating and packing.

`gx tickets verify-plan` reads the spec at `docs/specs/<name>.md`, copies each story's Verification
entry and Mock states line word for word, packs the parts, and appends the verify entries and their
body files to the publish manifest.

gx gives one lone `verify` entry when every story fits one part. Otherwise it gives top-level
`verify-part-N` entries and one `verify-collect` entry blocked by every part. The body formats
follow [gx-verify-epic](../gx-verify-epic/SKILL.md) ("The verify part body"). Every entry sets
`expected_context_window`. Do not restate the formats here.

A Design's stored plan holds this file's content under its `verify` key. `verify-plan --plan` takes the
stored plan as it is.

**Human-only stories.** A story that needs hardware or a person is still listed. Mark it in the plan
file with `needs_human: true`. The verify ticket lists every story under `## What to verify`, marked
ones included, so the section is never empty. The verify agent marks them `unchecked, needs human`,
does not ask and opens no ticket. It lists them in the epic's `## Person-only checks` section (see
[gx-verify-epic](../gx-verify-epic/SKILL.md)).
