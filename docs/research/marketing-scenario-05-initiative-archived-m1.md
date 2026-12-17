# marketing-scenario/05: Initiative page with an archived Milestone 1 Design

Read at `17714adce`, 2026-12-17. All pages seen in a real browser at 1440 x 900 against throwaway fixture variants of `initiative-m1-gated`.

## Answers

1. **Archived Design and impl epic: yes, the page is fine.** Milestone 1 still reads `gated` (green chip), with `Design: sync-core` and `Impl epic: sync-core-impl` links. The links go to `#/archive/demo:sync-core` and `#/archive/demo:sync-core-impl`. Both archive pages render ("Done" / "Merged", "ARCHIVED DEC 17, 2026", an "Unarchive" button, "Open implementation epic" / "Open design" cross links). There is no error state or problems strip. The sidebar then shows only one row: `sync-retry · Not started`.
2. **Live Design and impl epic: one extra sidebar row.** The Design and its `-impl` epic collapse into one row, `sync-core · Merged · demo`, above `sync-retry · Not started · demo`. The Initiative epic itself and the impl epic get no row of their own. The Initiative page looks identical to the archived case (same chip, same links; the Design link points at `#/d/...` instead of `#/archive/...`).
3. **Merged impl epic, no gate note: chip `merged`, gate text "No gate yet. The gate runs when every Slice is merged."** With a gate note (a `### core` heading in Gate notes): chip `gated`, and the note shows "core · outcome continue", "Taught: ...". The page has no "Gate waiting for the Person" wording at all, and there is no seed with that text (`rg` finds none in product code). The nearest state is the no-gate-note case, so the `merged` chip plus "No gate yet" text. Existing scenario `initiative-gate-ready` seeds it (`testutil/gxfixture/spec/initiative/initiative_states.go:188-192`). The seed table's "Gate waiting for the Person" should be reworded to "gated" (gate note present) for Milestone 1.

## Evidence

- State comes only from the gate note, not from the epics. `gateInfo` marks a Milestone gated when a heading line names its slug (`tickets/initiative/read.go:373-391`). `Read` sets `MilestoneGated` at `read.go:164-167`, after the Design-based states, so it wins.
- An archived Design counts as existing: `findEpic(name, live, archived)` (`read.go:152`); `DesignArchived = !designLive` (`read.go:158-159`). An archived impl epic sets `ImplExists`/`ImplArchived` (`read.go:216-218`) and the Milestone state becomes `merged` when every stored Slice has `merged_at` (`read.go:221-226`).
- Links: `DesignLinks` uses `archiveHref` for an archived Design and `sliceHref` for the impl epic (`webui/src/initiatives/InitiativePage.tsx:164-184`). Chip text is the raw state word (`InitiativePage.tsx:215-217`). Empty gate text: `InitiativePage.tsx:424`.
- Sidebar words: a live pair shows as one card with `Merged` (impl epic merged); a not-yet-planned Design shows `Not started`.
- Screens (scratchpad PNGs, not committed): archived page, archived Design link page, archived impl link page, live page, no-gate page.

## Things the spec should know

- The Initiative page shows no times at all. "Finished 6 hours ago" and "Design started 1 hour ago" appear nowhere on it. The archive pages show only "ARCHIVED <date>", and the impl epic header shows "Merged · $0.00 · 0s agent time". A seeded `merged_at` = now - 6h therefore has no visible effect here. It only decides Throughput and ordering, so list it among the times the UI does not show.
- The gate note's empty Placements writes a bare "Placements:" label (seen when the note has "Taught" but no placement line). Give the marketing gate note a placement line (and Assumptions with Evidence) so the Gate notes block looks complete. My variant seeded no Assumptions, so it showed "No Assumptions yet."; the marketing seed should keep the `initiative-m1-gated` Assumptions and Deferred items.
- An archived impl epic with a done ticket renders "Merged · $0.00 · 0s agent time" (no cost stamps seeded). Add `elapsed_time`/cost to the archived ticket if that looks bare.
- Archived Design: for the page to read correctly it needs `kind: map`, `initiative:`, `milestone:`, `design_step: done`, the `ImplSlicesMeta` slice list and `archived_at`. The impl epic needs `merged_at`, `completed_at`, `archived_at` and done tickets (`archived tickets need full frontmatter`, ticket 02).

## Recommendation for the held spec question

Archive Milestone 1's Design and impl epic. The Initiative page renders the same either way, the archive links work, and the sidebar then shows only the seed-table rows. Keeping them live adds a `sync-core · Merged` row that the seed table does not list. Tradeoff: Milestone 1 needs `archived_at` and archived done tickets in the scenario, but the `Archived` field already supports that (`spec.ArchivedEpic`, as `mappage.go:54-62` does for a Design plus its impl epic).

## Probe commands

```sh
SCRATCH=<scratchpad dir>
git -C <design worktree> worktree add $SCRATCH/wt05 -b research/marketing-scenario-05
# Probe code (not committed): testutil/gxfixture/spec/initiative/probe05.go
```

`probe05.go` (package `initiativespec`):

```go
package initiativespec

import (
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/initiative"
	sliceslist "github.com/elentok/gx/tickets/slices"
)

func Probe05(archive, gate bool) scenario {
	ago := time.Now().UTC().Add(-6 * time.Hour)
	merged := "status: open\ncompleted_at: " + ago.Add(-time.Hour).Format(time.RFC3339) + "\nmerged_at: " + ago.Format(time.RFC3339) + "\n"
	s := initiativeSectionsBase()
	s.milestones[1].Design = InitiativeDesign2
	if gate {
		s.gate = []initiative.GateLine{
			{Kind: initiative.GateHeading, Slug: "core"},
			{Kind: initiative.GateOutcome, Outcome: initiative.OutcomeContinue},
			{Kind: initiative.GateTaught, Text: "A resumed push needs the remote to keep partial data"},
		}
	}
	sc := initiativeScenario(InitiativeSlug, s)
	impl := sliceslist.FirstEpic(InitiativeDesign1)
	built := []ticket{{ID: "01", Slug: "build", Opts: servertest.TicketOpts{Status: "done", DoneAt: ago.Format(time.RFC3339)}}}
	if archive {
		sc.Archived = []spec.ArchivedEpic{
			{Project: project, Name: InitiativeDesign1, Meta: designMeta(InitiativeSlug, "core") + "design_step: done\n" + spec.ImplSlicesMeta(InitiativeDesign1) + "archived_at: " + ago.Format(time.RFC3339) + "\n"},
			{Project: project, Name: impl, Meta: merged + "archived_at: " + ago.Format(time.RFC3339) + "\n", Tickets: built},
		}
	} else {
		d := project + ":" + InitiativeDesign1
		sc.Epics = append(sc.Epics, initiativeEpic(InitiativeDesign1), epic{Project: project, Name: impl, Tickets: built})
		sc.EpicMeta[d] = designMeta(InitiativeSlug, "core") + spec.ImplSlicesMeta(InitiativeDesign1)
		sc.EpicMeta[project+":"+impl] = merged
		sc.DesignSteps = map[string]string{d: string(tickets.StepDone)}
	}
	addDesign(&sc, InitiativeDesign2, "retry", string(tickets.StepChart), "")
	return sc
}
```

Registered in `testutil/gxfixture/catalog/scenarios.go` next to `initiative-broken-links`:

```go
"probe05-archived":        initiativespec.Probe05(true, true),
"probe05-live":            initiativespec.Probe05(false, true),
"probe05-nogate":          initiativespec.Probe05(false, false),
"probe05-nogate-archived": initiativespec.Probe05(true, false),
```

Run (each fixture as its own background call; `--web-build` only on the first):

```sh
cd $SCRATCH/wt05
go run ./testutil/gxfixture --web-build --hold probe05-archived > $SCRATCH/fx-arch.json
go run ./testutil/gxfixture --hold probe05-live > $SCRATCH/fx-live.json
go run ./testutil/gxfixture --hold probe05-nogate > $SCRATCH/fx-nogate.json
go run ./testutil/gxfixture open probe05-archived
playwright-cli -s=wt05 resize 1440 900
playwright-cli -s=wt05 run-code "async page => { await page.goto(page.url().split('#')[0] + '#/initiatives/demo:ship-sync'); await page.getByRole('heading', {name: /ship-sync/}).first().waitFor() }"
playwright-cli -s=wt05 screenshot --filename=$SCRATCH/shots/archived.png --full-page
playwright-cli -s=wt05 snapshot
playwright-cli -s=wt05 run-code "async page => { await page.getByRole('link',{name:'Design: sync-core'}).click() }"
go run ./testutil/gxfixture stop probe05-archived   # likewise probe05-live, probe05-nogate
```
