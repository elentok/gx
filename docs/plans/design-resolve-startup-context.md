# Smaller start for a Design run that resolves one map ticket

A fresh `/gx-design` session that resolves one map ticket read about 100 KB of skills and tickets
before it claimed the ticket (context grew from 45k to 120k tokens). Cut the reads the resolve path
does not need, and keep the other Design steps working.

## Startup reads and what they are for

| Read | Size | Needed to resolve one ticket? |
| --- | --- | --- |
| `gx tickets show <map>` | 7-26 KB | Yes: Destination, Notes, Decisions so far, ticket list |
| `gx tickets show <map> --brief` | 1 KB | No: the map print already ends with the ticket list |
| `gx tickets epics --maps` | small | No: only when the map print fails |
| `gx tickets show <initiative>` | 18 KB | Partly: only Destination, Milestones, Assumptions, Deferred (6 KB) |
| `gx-local-tracker.md` | 30 KB | No: gx-design names every command it uses |
| `gx-wayfinder/SKILL.md` | 19 KB | Partly: "Chart the map" (5 KB) is chart-only |
| `gx-tracker-maps.md` | 6 KB | Yes, at close time (Close, Amend) |
| `gx tickets show <map> --section Resolution` | 23 KB | No: read only the Resolutions the ticket rests on |
| `gx-grilling/SKILL.md` | 15 KB | Yes, for a grilling ticket |
| `gx-domain-modeling/SKILL.md` | 3 KB | Only when a term or an ADR is in play |
| gx-design "Design-review rubric" | 3.5 KB | No: only the review subagent uses it |

## Tasks

- [x] Initiative check reads the four sections it needs with `gx tickets section`
- [x] gx-design: read `gx-local-tracker.md` only as a lookup, `gx-tracker-maps.md` before the first
      map write
- [x] gx-design step 3: name the startup reads (map print, the chosen ticket, the Resolutions it
      rests on with `--tickets`), and drop `--brief` and the epic-wide Resolution gather
- [x] gx-wayfinder: move "Chart the map" into `gx-wayfinder/CHART.md`; point gx-design step 1 there
- [x] gx-wayfinder "Work through the map": read only the Resolutions this ticket rests on
- [x] Load gx-domain-modeling for a map ticket only when a term or an ADR is in play; keep it for
      the Destination and charting grilling
- [x] Move the design-review rubric into `gx-design/review-rubric.md`; the review briefs name it
- [x] Update `skills/skilltext` tests for the moved text
- [x] Run gx-verify in working-changes mode (format, lint, typecheck pass; `go test ./skills/...`
      passes; `gx check` still fails on two things outside this change: a `time.Sleep` in the
      committed `cmd/ticketsdraft/draft_context_lsp_test.go`, and the untracked `Trace-*.json.gz` files)

## Split gx-design steps 4 to 8 out of SKILL.md

- [x] Move steps 4 and 4a into `gx-design/spec.md`, steps 5 to 6c and the review file rule into
      `gx-design/review.md`, steps 7 and 8 into `gx-design/slices.md`
- [x] Move "Claim check" and "Claim cards" into `gx-design/claims.md`, and "Amending the spec" into
      `gx-design/amend-spec.md`
- [x] SKILL.md keeps each step's detection condition plus a pointer to its file; step 9 stays inline
- [x] Point the skilltext tests at the new files, keeping every assertion
- [x] Run gx-verify in working-changes mode and `go test ./skills/...` (only the known sleepguard
      and Trace-file failures remain)

## Not done here

- Hide `design_step_stats`, `design_faults` and `design_writer_stats` from the text output of
  `gx tickets show <map>`. They are a few KB late in a Design and no agent step reads them.
