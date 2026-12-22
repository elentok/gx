# How a stored mock can be re-saved

Research for `gx:better-mocks2/02`, 2026-12-22. Code at `main` `eb867451f`. Each statement is
marked **confirmed** (file:line, command output or ticket address) or **inferred**.

## Short answers

1. **What the file keeps:** per state its name, width, height and the captured page. One stamp for
   the whole file (commit, `webui/src` tree id, time). No URL, clicks, scenario, branch or setup
   steps. There is no command that replaces one state. It is possible by design, because each state
   is self-contained.
2. **Repair today:** an Agent edits the captured CSS and HTML by hand. All 13 states of the model
   picker mock were edited that way, with one `<style>` override. Nothing records the edit.
3. **Rebase:** yes. 3 commits rebased on `main` with no conflict, and the radius and width gap is
   gone. But the Agent needed facts that the mock does not hold (URLs, clicks, a hand-made draft).
4. **Save from the built page:** it works and gives the fixture's own data, but the state list must
   be rewritten, and with the wrong scenario it silently drops approved parts.
5. **Scenario:** the prototype step has no rule for it, the plan holds one for all tickets, and each
   check picks its own. The stored mock, per state, is the one place all three already read.
6. **What goes stale:** every result of every state, because the hash is of the whole file.
   Approvals do not go stale at all.

One finding changes the picture: **part of the mock's sample data is not fixture data.** The
prototype hard-codes it. No scenario can reproduce it (see "Sample data" below).

## What `gx mock save` keeps

Confirmed:

- The input is a state list with `name`, `width`, `height`, `url` and `clicks`
  (`mockcapture/save.go:57-64`). Unknown keys are refused (`save.go:148`).
- The output keeps, per state, `data-mock-state`, `data-mock-width`, `data-mock-height` and the
  captured document in an iframe `srcdoc` (`save.go:223-230`). The file head holds one stamp and
  the "Sample text, not final" note (`save.go:101-106`).
- The stamp is `commit`, `web-src` and `saved` (`mockcapture/stamp.go:36-37`). It has no branch, and
  nothing about the fixture. `commit` is `HEAD`, so uncommitted changes show only in `web-src`.
- The stale-build refusal compares `webui/dist` with the source of the same worktree
  (`stamp.go:32`). It does not compare with `main` (also in the map's retro).
- `gx mock` has `save`, `shot` and `look` only (`cmd/mock/mock.go`). `save` writes the whole file
  from the whole list. It has no `--state` flag (`cmd/mock/save.go`).
- The stored model picker mock has 13 states, 3.9 MB and no stamp (it is older than `51b964cb1`).

**Can one state be replaced?** Not with a command. Mechanically it is easy (**inferred**): each
section carries its own styles, so a new section can take the old one's place. Two things are
shared: the one stamp and the sample note. A per-state replace therefore needs a per-state stamp.

**What a re-save needs and the file does not keep:**

| Needed | Today | Evidence |
| --- | --- | --- |
| URL per state | a fixture port and a random session id, for example `https://127.0.0.1:52653/#/agents/c69b83?proto=D` | state list left in a session scratchpad |
| Clicks per state | only in that state list | same |
| Fixture scenario | free text in a ticket Resolution | `gx:model-select/08` |
| Branch and prototype flag | free text in the same Resolution | same |
| Setup steps | a chat draft made by hand; `fork-source` seeds none | `testutil/gxfixture/spec/fork.go`; the stored `new-session-desktop` has `row-demo-untitled-chat`, a fresh fixture does not |

The state list survived only because a scratchpad was not cleaned up. It is not in the ticket
store (**confirmed**: `fd` and `rg` over `model-select/` found none). The design session had to fix
a selector in it and re-run the save several times (**confirmed**, its command log).

A list that can be replayed needs page names instead of URLs (the fixture already prints
`session_1`, `chat_draft_1`), and setup that the scenario does itself.

## How an Agent repairs a mock today

Confirmed from chat `1da272` and from a diff of the file the design session saved against the
stored file:

- The mock is outside any repo, so an edit has no commit and no history. The only copies are
  backups in session scratchpads (chat: "The mock edit lives outside any repo").
- Three edit passes: composer and header width and the popover position; then "all 13 states";
  then the two New session states again.
- All 13 states differ from the saved file, in 8 to 13 places each. Examples: radius 16px and 15px
  to 12px, `data-card-radius` 16 to 12 (11 states), `max-width: 760px` removed, popover `--x` 401px
  to 297px and `--y` 8px to 430px, row labels and the model chip text changed, a
  `data-mock-part="composer"` attribute added in `session-confirm-desktop`.
- `session-confirm-desktop` got `<style>.css-19bzn1d { ... !important }</style>`, a rule on a
  generated class name, "because a normal edit could not reach the rule".

What broke, or nearly did:

- **Frozen positions.** A popover's place is saved as inline numbers (`--x`, `--y`,
  `--reference-width`), so a width change on the page does not move it. Each had to be computed.
- **A wrong diagnosis almost became an edit.** The `box-y` gap turned out to be a measuring time
  problem. The edit was not needed, after 8 approvals had already been asked for it.
- **It was out of date again at once.** The re-check after the edit failed with 10 desktop rows,
  because the build moved (`41f` dropped a height cap).
- **Much was never compared.** The Codex dialog states could not be compared, and the confirm
  states were checked against Codex data.

So a hand edit can make the listed rows pass while the file is no longer what any app renders
(**inferred**).

## Rebase and re-save trial

Setup: a new branch from `prototype/model-select-picker`, `git rebase main`, fixture
`fork-source`, `gx mock save` of `session-desktop` and `new-session-desktop` to a scratch file.

Confirmed:

- **No conflicts.** 3 commits rebased on `main` (48 commits ahead of the merge base `4ab7d9408`).
  The build and the save worked with no code change. The whole trial took about 5 minutes.
- The new file has a stamp (`commit=44653fbe7`).
- Sizes, read from each file's own state document:

| `session-desktop` | first save | stored (hand-edited) | re-saved after rebase |
| --- | --- | --- | --- |
| composer card | 760px wide, radius 16 | 968px, radius 12 | 968px, radius 12 |
| session header | 758px, radius 15 | 966px, radius 12 | 966px, radius 12 |

- `gx mock look` against the rebased build, parts `composer`, `session-header`, `model-picker`:
  the first save gives **52 ok, 22 diff**; the stored mock gives **60 ok, 0 diff**.

So the radius and width gap goes away, and a re-save does in one command what the hand edits did.

One thing went the other way. In `new-session-desktop` the re-saved picker sits **above** the
model button (y=28), and the stored mock has it **below** (y=431). The stored value copies a fix
made during the build (chat: commit `41f`), which the prototype branch never got. A re-save from a
prototype undoes every look change that was decided during the build (**inferred** from this case).

Limits of the trial:

- Only 2 of 13 states were saved. The draft states need a chat draft that no step creates.
- "An Agent alone" holds for the rebase and the save. The URLs, clicks and the `?proto=D` flag came
  from the leftover state list. Without it an Agent would rebuild them from the prototype code.
- A clean rebase here does not promise one later: the prototype adds two new files and touches
  `ChatDraftSettings.tsx`, `ModelName.tsx` and `routes.tsx`. `main` changed little there so far.
  The build branch rewrites the same area, so a rebase after the merge would likely conflict
  (**inferred**, not tried).

## Sample data

Confirmed: `PrototypeModelPicker.tsx` on the prototype branch hard-codes the model list
(`CLAUDE_ROWS`, `CODEX_ROWS`, lines 32 and 57), the tier model (line 63), and
`SESSION_MODEL = "claude-opus-4-8"` and `SESSION_EFFORT = "high"` (lines 67-68). The pages around
the picker use fixture data.

So the mock shows a chat on Opus 4.8 at High effort, with an "Opus 5.5 is out" banner. The
`fork-source` chat is on the alias `fable`. The built page on `fork-source` shows "Fable", no
banner and no effort row. `gx mock look` of the stored mock against it, parts `composer`,
`model-picker`, `latest-model`, `effort`: **35 ok, 29 diff, 3 missing**. The diffs are the data and
what the data moves. No build change can fix them.

## Saving from the built page

Trial: the same two states saved from `model-select-impl` at `aabcc7574` (a detached worktree),
fixture `fork-source`.

Confirmed:

- The prototype's state list does not replay. `role=button[name="Chat settings"]` is gone; the
  build names the button "Open model picker: <model>". There is no `?proto=D`.
- After that one change both states saved.
- `session-desktop` saved from the build has **no `latest-model` part and no `effort` part**,
  because this scenario's chat has no newer model. Both are approved parts of the old state. The
  save succeeded and said nothing about them.

| | Re-save from a rebased prototype | Save from the built page |
| --- | --- | --- |
| Matches the current app's frame | yes (after the rebase) | yes |
| Sample data equals the check's | no, the prototype's constants | yes, if the same scenario |
| Keeps look decisions made in the build | no | yes |
| Build error becomes the approved look | no | **yes**: a later check of the same build passes by construction |
| State list | the original one | must be rewritten for the build's selectors |
| After the prototype code is gone | not possible | possible |

**Inferred:** saving from the build is the more accurate way only for data and for decided
changes, and it cannot judge the build. It needs a guard from outside: a proof per changed row (the
charting decision on Mock repair), a part list that must not shrink, and before and after pictures.

## The fixture scenario

How it is chosen today:

| Step | How | Evidence |
| --- | --- | --- |
| Prototype | no rule. The Agent picks one and may write it in the Resolution | `skills/gx-prototype/UI.md` names no scenario; `gx:model-select/08` |
| Spec | each Mock states line names "the fixture scenario" | `skills/gx-to-spec/SKILL.md:185-194` |
| Ticket plan | **one** top-level `scenario:` rendered into every `## Mock check` | `skills/gx-to-tickets/SKILL.md:216`; `tickets/ticketspec/draft.go:29-30` |
| Verify plan | per story, "the one an implement ticket of the Slice built" | `skills/gx-to-tickets/verify-planning.md:5-7` |
| Check | the Agent reads it from the ticket or line and starts it | `skills/gx-ui-check/MOCK-CHECK.md:57` |
| Record | `gx tickets mock add` takes and stores no scenario | `tickets/mockresults/add.go`, `record.go` |

Result in `gx:model-select-impl` (confirmed): the spec names `fork-source` for all 13 states. The
tickets checked the same states on other scenarios: `session-desktop` on `fork-source`,
`model-switch` and `model-picker`; `draft-phone` on `fork-source` and `design-model-tiers`;
`codex-dialog-*` on `fork-source` and `codex-v1`. Some verify parts check a mock state on the
scenario of their stories (`draft-more-models-desktop` on `chat-draft`).

**Where to store one name:** in the stored mock, one per state, for example
`data-mock-scenario` on the section, written by `gx mock save` from the state list (**inferred**
proposal). All three steps already take the mock path and the state name. The spec line and the
ticket line can then copy it, or drop it. Per state, because one mock may need more than one
scenario. Needed with it:

- `gx mock save` takes `scenario` and a page name per state, and refuses an unknown one.
- `gx tickets mock add` refuses, or at least records, a different scenario. It cannot see today
  which fixture ran.
- The scenario must exist and hold the mock's data **when the prototype is saved**. Here
  `model-picker` was written later, during the build. So the prototype step must add the seed data
  and drop its hard-coded constants.

## What goes stale when a mock file changes

| Record | Bound to | After an edit of one state |
| --- | --- | --- |
| `## Mock results` lines | tree id and SHA-256 of the **whole file** (`tickets/mockresults/record.go:59-95`) | every state and part, in every ticket that names the file |
| Open ticket's finish check | fresh results (`tickets/mockresults/unsettled.go:137`) | unfinished until each listed part is recorded again |
| Slice verify gate | fresh results (`ralphloop/mockgate/gate.go:88-118`) | all rows reopen, "stale result" |
| `## Mock approvals` | mock path, state, part, property (`mockapprovals/mockapprovals.go:36`) | **stay valid**. No hash and no values |
| Verify ticket's `## Results` and `## Verified` | written at record time (`tickets/mockresults/verifyrow.go`) | stay as written; only the gate looks at freshness |
| Spec and ticket lines | path, state and part names | break on a new path or a renamed state or part |

All confirmed from code, except these two, which are **inferred**:

- An approval covers any later value of the same property, so it can hide a new difference.
- A done ticket is not checked again after its mock changes.

Chat `1da272` said a mock edit would make 6 approvals stale. The code disagrees: the results go
stale, and the approval lines still match once the parts are recorded again. I did not test the
ask flow itself, which may still ask again.

A new path does orphan approvals. `gx:model-select/08` replaced `01-picker-look.html` with a new
file name and had to amend the earlier Resolution and the spec.

**Per state:** nothing is per state today. It needs a hash of the state's own section (plus the file
head) in the result line instead of the file hash (**inferred**; the sections are separate, so it
is possible).

## What gx needs for a re-save

In order (**inferred**, for the map to decide):

1. Keep the re-save recipe with the mock: per state the scenario, page name, clicks, and the source
   (branch and commit).
2. Make the sample data part of the scenario, not of the prototype code.
3. Replace one state, with its own stamp, and keep the others byte for byte.
4. Refuse a re-save that loses a part, unless the loss is named.
5. Hash results per state.
6. Keep the old state for the before and after picture and for undo.

## Open points

- Whether a rebase still has no conflicts after the build merges to `main` (not tried).
- The other 11 states, above all the three drafts and three Codex dialogs.
- Whether the ask flow asks again for an approved difference after a mock edit (code read only).

## Probe commands

Set these first. `S` is any empty scratch folder. `P1` and `P2` are two new worktrees.

```sh
S=<scratch folder>
P1=$S/wt-mock-rebase
P2=$S/wt-mock-built
BARE=<gx bare repo>
MOCK="$(gx tickets root)/model-select/mocks/08-picker-mock-review-update.html"
ORIG=<the file the design session saved, before the hand edits>
```

The `ORIG` file existed only in a session scratchpad. Without it, skip the "first save" column.

Rebase trial:

```sh
git -C $BARE worktree add $P1 -b probe/better-mocks2-02-rebase prototype/model-select-picker
git -C $P1 rebase main
pnpm --dir $P1/webui install --frozen-lockfile
cd $P1
go run ./testutil/gxfixture --web-build --hold fork-source > $S/rb-fx.json   # background call
go run ./testutil/gxfixture open fork-source
gx mock save $S/states.json --out $S/rebased.html --shots $S/shots -s wt-mock-rebase
```

`$S/states.json` (put the fixture's port and `session_1` id from `rb-fx.json` in place of `PORT`
and `ID`):

```json
[
  {"name": "session-desktop", "width": 1280, "height": 800, "url": "https://127.0.0.1:PORT/#/agents/ID?proto=D", "clicks": ["[data-testid=model-name-button]"]},
  {"name": "new-session-desktop", "width": 1280, "height": 800, "url": "https://127.0.0.1:PORT/#/epics?proto=D", "clicks": ["text=+ New", "text=\"New chat\"", "role=button[name=\"Chat settings\"]"]}
]
```

Look check: open the session page, click the model button, then run `gx mock look` for each mock.

```sh
playwright-cli -s=wt-mock-rebase run-code "async page => { await page.setViewportSize({width:1280,height:800}); await page.goto('about:blank'); await page.goto('https://127.0.0.1:PORT/#/agents/ID?proto=D'); await page.waitForTimeout(1500); await page.locator('[data-testid=model-name-button]').click(); await page.waitForTimeout(1500) }"
gx mock look $ORIG --out $S/look-original -s wt-mock-rebase --state session-desktop --part composer --part session-header --part model-picker
gx mock look $MOCK --out $S/look-stored -s wt-mock-rebase --state session-desktop --part composer --part session-header --part model-picker
```

Sizes from each file. `extract.py` (run as `python3 -I extract.py <mock> $S/docs <prefix> session-desktop new-session-desktop`,
with prefix `original`, `stored`, `rebased` or `built`):

```python
import html
import os
import re
import sys

mock, out, prefix, states = sys.argv[1], sys.argv[2], sys.argv[3], sys.argv[4:]
with open(mock, encoding="utf-8") as f:
    src = f.read()
docs = dict(re.findall(r'<section data-mock-state="([^"]+)"[^>]*>\s*<iframe [^>]*?srcdoc=\'([^\']*)\'', src))
os.makedirs(out, exist_ok=True)
for state in states:
    with open(os.path.join(out, f"{prefix}-{state}.html"), "w", encoding="utf-8") as f:
        f.write(html.unescape(docs[state]))
```

`measure.js` (run with `playwright-cli -s=wt-mock-rebase run-code --filename=<path>`; put the full
path of `$S/docs` in `dir`):

```js
async page => {
  const dir = '<full path of $S/docs>';
  const out = {};
  await page.setViewportSize({ width: 1280, height: 800 });
  for (const prefix of ['original', 'stored', 'rebased']) {
    for (const state of ['session-desktop', 'new-session-desktop']) {
      const url = `https://sandbox.invalid/${prefix}-${state}.html`;
      await page.route(url, route => route.fulfill({ path: `${dir}/${prefix}-${state}.html`, contentType: 'text/html' }));
      await page.goto(url);
      out[`${prefix} ${state}`] = await page.evaluate(() => {
        const read = sel => {
          const el = document.querySelector(sel);
          if (!el) return null;
          const b = el.getBoundingClientRect();
          return `x=${Math.round(b.x)} y=${Math.round(b.y)} w=${Math.round(b.width)} h=${Math.round(b.height)} r=${getComputedStyle(el).borderTopLeftRadius}`;
        };
        return {
          composerCard: read('[data-composer-card]'),
          sessionHeader: read('[data-mock-part=session-header]'),
          modelPicker: read('[data-mock-part=model-picker]'),
        };
      });
      await page.unroute(url);
    }
  }
  return out;
}
```

Built-page trial. Use the same steps from `$P2`, with these differences:

```sh
git -C $BARE worktree add --detach $P2 model-select-impl   # was aabcc7574
pnpm --dir $P2/webui install --frozen-lockfile
cd $P2
go run ./testutil/gxfixture --web-build --hold fork-source > $S/bt-fx.json   # background call
go run ./testutil/gxfixture open fork-source
gx mock save $S/states-built.json --out $S/built.html --shots $S/shots-built -s wt-mock-built
```

`states-built.json` is the list above without `?proto=D`, and with the last click of
`new-session-desktop` changed to `role=button[name=/^Open model picker/]`. The look check of the
built page used `--part composer --part model-picker --part latest-model --part effort`.

Diff of the hand edits, `diffmocks.py` (run as `python3 -I diffmocks.py $ORIG $MOCK`, or with a
state name as a third argument to print all of its changes):

```python
import difflib
import html
import re
import sys

SECTION = re.compile(
    r'<section data-mock-state="([^"]+)" data-mock-width="(\d+)" data-mock-height="(\d+)">'
    r"\s*<iframe [^>]*?srcdoc='([^']*)'",
    re.S,
)


def load(path):
    with open(path, encoding="utf-8") as f:
        return {m[0]: html.unescape(m[3]) for m in SECTION.findall(f.read())}


def tokens(doc):
    return re.findall(r"<[^>]*>|[{};]|[^<{};]+", doc)


old, new = load(sys.argv[1]), load(sys.argv[2])
for name in new:
    if name not in old:
        print(name, "only in NEW")
        continue
    a, b = tokens(old[name]), tokens(new[name])
    ops = [o for o in difflib.SequenceMatcher(None, a, b, autojunk=False).get_opcodes() if o[0] != "equal"]
    print(f"{name}: {len(ops)} changed spans")
    if len(sys.argv) > 3 and name != sys.argv[3]:
        continue
    for tag, i1, i2, j1, j2 in ops if len(sys.argv) > 3 else ops[:6]:
        print("   ", tag, repr("".join(a[i1:i2])[:110]), "->", repr("".join(b[j1:j2])[:110]))
```

Cleanup:

```sh
playwright-cli -s=wt-mock-rebase close; playwright-cli -s=wt-mock-built close
go run ./testutil/gxfixture stop <pid>          # from each worktree
git -C $BARE worktree remove $P1; git -C $BARE worktree remove $P2
git -C $BARE branch -D probe/better-mocks2-02-rebase
```
