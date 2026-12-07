## Planning the verify tickets

Write a plan file (YAML). Per story with user-visible behaviour it lists
the story number, its scenario group, its items by kind (web flow, CLI check, Go test run, skill
quote) and its mock states by name, plus the fixture scenario. gx does the estimating and packing.

`gx tickets verify-plan` reads the Design's spec at `docs/specs/<design>.md`, copies each story's
Verification entry and Mock states line word for word, packs the parts, and appends the verify entries
and their body files to the publish manifest. A part is packed to at most 45K tokens, not the 60K of
an implement ticket.

**On a split** it runs once per Slice, before publish too: it takes the planned epic names from the
draft manifest. It refuses a story of another Slice. A rerun replaces only that Slice's entries.

gx gives one lone `verify` entry when every story fits one part. Otherwise it gives top-level
`verify-part-N` entries and one `verify-collect` entry blocked by every part. The body formats
follow [gx-verify-epic](../gx-verify-epic/SKILL.md) ("The verify part body"). Every entry sets
`expected_context_window`. Do not restate the formats here.

**No gx fixture.** When `[ -d testutil/gxfixture ]` fails from the repo root, list no `scenario` and
no `mock_states`. `gx tickets verify-plan` drops any you list and prints a note.

**Human-only stories.** A story that needs hardware or a person is still listed. Mark it in the plan
file with `needs_human: true`. The verify ticket lists every story under `## What to verify`, marked
ones included, so the section is never empty. The verify agent marks them `unchecked, needs human`,
does not ask and opens no ticket. It lists them in the epic's `## Person-only checks` section (see
[gx-verify-epic](../gx-verify-epic/SKILL.md)).
