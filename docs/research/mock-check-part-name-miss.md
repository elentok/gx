# Why ticket 4/37d's wrong part name `queued-strip` passed the part-name check

Research for map ticket `gx:mock-check-gate/12`. Code at commit `31d4e03ad` (worktree `mock-check-gate-design`). Ticket data read 2026-12-20 from `$(gx tickets root)` (`/Users/david/.local/share/gx/tickets/gx`). "37d" is `gx:unified-composer-impl-4/37d` (`issues/37d-fix-queued-strip-looks.md`, status `done`, type `implement`, created 2026-12-20T15:42:06Z).

## Answer

- The line form 37d used is the canonical one the writer template gives: `- Mock file:`, `- States:` and `- Parts this ticket builds:` lines. `names.go` parses exactly that form. The form is not the gap.
- The check skipped it because `nameMisses` collects part names from the union of every mock file the section names, with no link between a part and a state. 37d's `## Mock check` names two mock files. The second one, `07-state-changes.html`, has `data-mock-part="queued-strip"` (on `held-queue-not-ready`, among other states), so the part counted as present. In `03-image-review.html`, the file of the state `queued-read-only`, the part is called `queued-message`.
- `gx tickets mock add` does not make the gap moot. `testutil/mockcheck` never opens a mock file, and the verb checks units against the ticket's own text, which already holds the wrong name. A bad part name must be refused when the ticket is written, and the check must be per mock file, state and part.

## 1. The line form 37d used

The exact text of `## Mock check` in `37d-fix-queued-strip-looks.md` lines 54 to 63 (ticket file in the ticket store, not in the repo):

```
## Mock check

- Mock file: `/Users/david/.local/share/gx/tickets/gx/unified-composer/mocks/03-image-review.html`
- States: `queued-read-only` at 370px; also `/Users/david/.local/share/gx/tickets/gx/unified-composer/mocks/07-state-changes.html` `held-queue-not-ready` at 370px
- Parts this ticket builds: `queued-strip`, `image-badge`
- Fixture scenario: `composer-states`

### Styling facts

- queued-strip: neutral dashed border, title "Queued", two-line help text, Edit only, thumbnail 56px with badge.
```

- It is the form of `skills/gx-to-tickets/writer.md:99-104` (`Mock file`, `States`, `Parts this ticket builds`, `Fixture scenario`) and of `skills/gx-to-tickets/fix-tickets.md:54-63`, at 31d4e03ad. A fix ticket from a Slice collect (37d is one) uses the fix-tickets form.
- `names.go` reads the `- States:` line (`names.go:48-51`, state names need the form `` `name` at ``) and the `- Parts this ticket builds:` line (`names.go:52-53`, `partNames` at `names.go:79-94`: backticked spans, else comma-separated plain words). 37d's parts line is two backticked spans, so `partNames` returns `queued-strip` and `image-badge`. Run against the real body (see Probe commands), the parser did read both names.
- The mock: `03-image-review.html` line 1383 is `<section data-mock-state="queued-read-only" ...>` and line 1385 holds `data-mock-part="queued-message"` and `data-mock-part="image-badge"`. The file's part names are `add-image, composer, filmstrip, image-badge, queued-message, remove, viewer`; `queued-strip` is not one of them. 37d's own Spec deviations say the same ("`queued-strip` is not a part name in 03-image-review.html (the mock calls it `queued-message`)", quoted in `docs/research/mock-check-unchecked-causes.md` on branch `research/mock-check-unchecked-causes`, 4/37d row).
- A second line form exists that `names.go` does not read at all: one `<mock file>, <state>, <width>, parts: <parts>` line per state (`tickets/ticketspec/draft.go:38-39`, `skills/gx-to-tickets/SKILL.md:225`). `nameMisses` only cuts lines that start with `States:` or `Parts this ticket builds:` (`names.go:47-54`), so parts on such a line are never checked.

## 2. Why the check skipped it

- `nameMisses(section, files)` (`tickets/mockmisses/names.go:22`) reads every file in `files` and appends all `data-mock-state` and `data-mock-part` values into two flat lists (`names.go:27-39`). The part is looked up in that flat list: `report("part", name, parts)` (`names.go:68-70`, `slices.Contains(have, name)` at `names.go:59`). There is no mock file or state in the lookup.
- `Misses` builds `files` from every mock path on any line of the section (`mockmisses.go:40-53`, `mockRefs` at `mockmisses.go:70-85`: the `Mock file:` value plus every word that has a `/mocks/` directory). 37d's `States:` line holds a second path, `07-state-changes.html`, so both files are in `files`.
- `07-state-changes.html` has `data-mock-part="queued-strip"` on many state lines (for example line 1506 `working-queued`, 1513 `held-queue`, 1514 `held-queue-not-ready`, 1522 `keyboard-open`, 1525 `desktop-working`). So the union contains `queued-strip` and `report` returns without a miss.
- This is on purpose in the tests: `names_test.go:46-49` ("name only in the second mock file") expects no miss when a part is only in the second file. The test pins the union as intended behaviour.
- Even a per-file union would not catch it here: `queued-strip` is a part of the state `held-queue-not-ready` in 07, which 37d does list. Only a (mock file, state, part) check sees that `queued-read-only` in 03 has no such part. The `Parts this ticket builds` line is ticket-wide, so it cannot say which state a part belongs to.
- Where the check runs (all call `mockmisses.Misses`, at 31d4e03ad):
  - ticket creation, `gx tickets add`: `cmd/tickets/tickets_add.go:111` (refuses with "refusing to add the ticket"). 37d was created through this path or an equivalent, and was not refused.
  - plan checks of gx-to-tickets: `tickets/ticketspec/bodycheck.go:115` (`r.Mock`) and `tickets/ticketspec/parts_checks.go:60`.
  - project validation: `tickets/validate.go:140`, only for tickets that are not done or cancelled (`validate.go:124-126`).
- Probe result (real body, `Misses(root, "unified-composer", body)`): no misses. With the `also .../07-state-changes.html held-queue-not-ready at 370px` reference removed from the `States:` line, the same call returns one miss: `## Mock check names a part queued-strip that mock .../03-image-review.html does not have (parts: add-image, composer, filmstrip, image-badge, queued-message, remove, viewer; ...)`. So the 07 reference alone hid the wrong name.

## 3. Does `gx tickets mock add` make the gap moot?

No. Ticket 02's resolution (`gx tickets show mock-check-gate --section Resolution --tickets 02`) decides that the verb reads `## Mock check` with the existing parser in `names.go`, refuses a mock, state, width or part the ticket does not list, and runs `testutil/mockcheck` for a `pass`.

- "Does not list" is checked against the ticket's own text. 37d lists `queued-strip`, so the verb accepts `--part queued-strip`. The wrong name is already in the list it trusts.
- `testutil/mockcheck` never reads a mock file. `compareSelectors` (`testutil/mockcheck/mockcheck.go:140-154`) compares two selector strings: a mock selector with `data-mock-part` needs the same part name in the built selector (`mockcheck.go:142-145`, `lastPart` at `mockcheck.go:157-164`). The only file access in the package is `os.Stat` and `os.Open` of PNGs and `dist/index.html` (`mockcheck.go:22`, `mockcheck.go:167`). An agent that writes `[data-mock-part=queued-strip]` on both sides passes, whether or not the mock has that part. Ticket 02's "matching part names" means mock selector against built selector, not mock HTML.
- The verb also inherits `nameMisses`' flat lookup if it reuses it for a part-name check: it would take `queued-strip` from 07 for a unit in 03.
- Discovery at result time is late. 37d spent a full ticket run (80K tokens, per the earlier research) and only then found the name wrong, by reading the mock by eye. The same wrong name would have shown up in the verb as an `unchecked` the agent writes itself, or as a `pass` of a part the mock does not show.

## Recommendation

Prefer the correct fix: check at the write of the ticket, per mock file, state and part, and give the verb the same check.

1. Change `nameMisses` (`tickets/mockmisses/names.go`) to look names up per mock file and per state, not in the union. Split each mock file into its `data-mock-state` sections (the `<section data-mock-state=...>` blocks; the saved iframe form in `names_test.go:27-32` is still one section) and collect the parts of each section.
2. Make the per-state line the form that carries parts: `<mock file>, <state>, <width>, parts: <parts>` (already in `draft.go:38-39` and `skills/gx-to-tickets/SKILL.md:225`). Parse it in `names.go`, and refuse a part that the section of that file and state does not hold. Update `writer.md:99-104` and `fix-tickets.md:54-63` so the `States:` and `Parts this ticket builds:` lines give way to it. 37d would then read `.../03-image-review.html, queued-read-only, 370px, parts: queued-strip, image-badge`, and the check names the miss before the ticket exists.
3. For the old two-line form (existing tickets and anything not yet migrated), tighten, do not drop: a part must be in the section of at least one listed state, not anywhere in any listed file. This is weaker than the per-state form (37d's `held-queue-not-ready` still holds `queued-strip`), so say so in the miss text or refuse the old form for new tickets.
4. Have `gx tickets mock add` use the same per (file, state, part) lookup and refuse a `--part` that the mock's section for `--state` does not hold, in addition to the ticket-list check. This closes the gap for tickets written before the change. The `pass` check in `testutil/mockcheck` can stay selector-only, because the verb has already refused unknown parts.
5. Change `names_test.go:46-49` ("name only in the second mock file") to expect a miss when the part belongs to a state that is not the one named for that file.

Tradeoff: step 2 changes the ticket form, so the writer skills, `draft.go` and existing tickets need an update. Without it the state-scoped check still cannot tell which state a ticket-wide part belongs to, so steps 1 and 3 alone would not have caught 37d.

Unverified: whether every mock HTML splits cleanly into `<section data-mock-state>` blocks. 03 and 07 do in the lines read, but other mocks, and the `data-mock-state` attribute on non-`section` elements, were not checked.

## Claims

| Claim | Proof | Commit |
| --- | --- | --- |
| 37d used `Mock file` / `States` / `Parts this ticket builds` / `Fixture scenario` lines, parts `queued-strip`, `image-badge` | ticket `37d-fix-queued-strip-looks.md:54-59` | ticket store 2026-12-20 |
| That is the writer template form | `skills/gx-to-tickets/writer.md:99-104`, `skills/gx-to-tickets/fix-tickets.md:54-63` | 31d4e03ad |
| `names.go` parses `States:` and `Parts this ticket builds:` lines only | `tickets/mockmisses/names.go:46-55`, `79-94` | 31d4e03ad |
| A per-state `<mock file>, <state>, <width>, parts:` line exists but is not parsed by `names.go` | `tickets/ticketspec/draft.go:38-39`, `skills/gx-to-tickets/SKILL.md:225`, `names.go:47-54` | 31d4e03ad |
| Part lookup is a flat union over all named files | `names.go:27-43`, `59`, `68-70`; files list built at `mockmisses.go:40-53` | 31d4e03ad |
| The union is pinned by a test | `tickets/mockmisses/names_test.go:46-49` | 31d4e03ad |
| 03 has no `queued-strip`; it has `queued-message` for `queued-read-only` | `mocks/03-image-review.html:1383-1385` (mock file in the ticket store); probe output | mock file as read 2026-12-20 |
| 07 has `queued-strip` on `held-queue-not-ready` (and others) | `mocks/07-state-changes.html:1506-1525` | mock file as read 2026-12-20 |
| `Misses` on the real 37d body returns none; with the 07 reference removed it returns one part miss | Probe commands, test `TestProbe37d` | 31d4e03ad |
| The check runs at `gx tickets add`, in plan checks and in project validation (not for done tickets) | `cmd/tickets/tickets_add.go:111`, `tickets/ticketspec/bodycheck.go:115`, `tickets/ticketspec/parts_checks.go:60`, `tickets/validate.go:124-126,140` | 31d4e03ad |
| `mockcheck` compares selector strings and never reads a mock HTML | `testutil/mockcheck/mockcheck.go:140-164`; only `os.Stat`/`os.Open` at `22`, `167` | 31d4e03ad |
| Ticket 02 decided the verb parses `## Mock check` with the `names.go` parser, refuses unlisted units, runs `mockcheck` | `gx tickets show mock-check-gate --section Resolution --tickets 02`, "Decided by default" | ticket store 2026-12-20 |
| Earlier research counted 4/37d `queued-strip` as `unchecked` by selector, cause "tool or mock mismatch" | `docs/research/mock-check-unchecked-causes.md` (branch `research/mock-check-unchecked-causes`), cause table and 4/37d row | that branch |

## Probe commands

`$SCRATCH` is any scratch directory. `$WT` is a temporary worktree at `31d4e03ad`. The probe is a throwaway test file that is not committed.

```
SCRATCH=<scratch dir>
WT=$SCRATCH/wt
ROOT=$(gx tickets root)
git worktree add --detach $WT 31d4e03ad
sed -n '54,63p' $ROOT/unified-composer-impl-4/issues/37d-fix-queued-strip-looks.md
rg -n 'data-mock-part|data-mock-state' $ROOT/unified-composer/mocks/03-image-review.html
rg -n -o 'data-mock-state="[a-z-]+"|data-mock-part="queued-strip"' $ROOT/unified-composer/mocks/07-state-changes.html
cd $WT && PROBE_ROOT=$ROOT go test ./tickets/mockmisses -run TestProbe37d -v -count=1 -exec "$PWD/scripts/proc-cap"
```

The test file, saved as `$WT/tickets/mockmisses/probe_test.go` before the `go test` line (remove it afterwards):

```go
package mockmisses

import (
	"os"
	"strings"
	"testing"
)

func TestProbe37d(t *testing.T) {
	root := os.Getenv("PROBE_ROOT")
	if root == "" {
		t.Skip("PROBE_ROOT not set")
	}
	data, err := os.ReadFile(root + "/unified-composer-impl-4/issues/37d-fix-queued-strip-looks.md")
	if err != nil {
		t.Fatal(err)
	}
	body := string(data)
	t.Logf("real ticket: %q", Misses(root, "unified-composer", body))

	only03 := strings.Replace(body, "; also `"+root+"/unified-composer/mocks/07-state-changes.html` `held-queue-not-ready` at 370px", "", 1)
	t.Logf("with the 07 reference removed: %q", Misses(root, "unified-composer", only03))
}
```

Output: `real ticket: []`, then `with the 07 reference removed: ["## Mock check names a part queued-strip that mock .../03-image-review.html does not have (parts: add-image, composer, filmstrip, image-badge, queued-message, remove, viewer; states: composer-images, ...)"]`. (The `sed -n` line above only prints a file range for reading; the researcher read the file with the Read tool.)
