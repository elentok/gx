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

## Not done here

- Split gx-design steps 4 to 9 (spec, review, claim check, create-tickets, branch) into their own
  files. That is about 25 KB, roughly 7k tokens, loaded on every run. Many skilltext tests pin that
  text in `gx-design/SKILL.md`, so it needs its own change.
- Hide `design_step_stats`, `design_faults` and `design_writer_stats` from the text output of
  `gx tickets show <map>`. They are a few KB late in a Design and no agent step reads them.
