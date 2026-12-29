## Planning the verify tickets

Write a plan file (YAML). Per story with user-visible behaviour it lists
the story number, its scenario group, its items by kind (web flow, CLI check, Go test run, skill
quote) and its mock states by name, plus the fixture scenario. Set `scenarios` on each story from the
scenario its Verification block names (the one an implement ticket of the Slice built). The top-level
`scenario` is only the default for stories that share one. gx does the estimating and packing.

Every line of the spec's Mock states list must be named in the `mock_states` of at least one story,
including a state that no story's Verification entry mentions. `verify-plan` refuses a plan that
leaves a line out. On a split, the Slices' plans count together.

`gx tickets verify-plan` reads the Design's spec at `docs/specs/<design>.md`, copies each story's
Verification entry and Mock states line word for word, packs the parts, and appends the verify entries
and their body files to the publish manifest. A part is packed to at most 45K tokens, not the 60K of
an implement ticket.

**On a split** it runs once per Slice, before publish too: it takes the planned epic names from the
draft manifest. It refuses a story of another Slice. A rerun replaces only that Slice's entries.

With `--manifest`, gx also saves the normalized round-one plan at
`$(gx tickets root)/<design>/verify-plans/<slice-epic>.yaml`. Replanning replaces that Slice's
saved plan. Collect and lone tickets use `gx tickets verify-parts --selection` to read it later.

gx gives one lone `verify` entry when every story fits one part. Otherwise it gives top-level
`verify-part-N` entries and one `verify-collect` entry blocked by every part. The body formats
follow [The verify part body](../gx-verify-epic/part-body.md#the-verify-part-body). Every entry sets
`expected_context_window`. Do not restate the formats here.

**No gx fixture.** When `[ -d testutil/gxfixture ]` fails from the repo root, list no `scenario` and
no `mock_states`. `gx tickets verify-plan` drops any you list and prints a note.

**Human-only stories.** A story that needs hardware or a person is still listed. Mark it in the plan
file with `needs_human: true`. The verify ticket lists every story under `## What to verify`, marked
ones included, so the section is never empty. The verify agent marks them `unchecked, needs human`,
does not ask and opens no ticket. It lists them in the epic's `## Person-only checks` section (see
[gx-verify-epic](../gx-verify-epic/SKILL.md)).
