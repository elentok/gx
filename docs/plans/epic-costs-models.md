# Models column on the epic costs page

Each row of the costs table shows the cost split per model, e.g. `opus-4-8 80% · haiku-4-5 20%`.

## Decisions

- Show every model with its share of the row's cost, the biggest share first.
- Storage: a `model -> USD` map. Tickets stamp `model_costs` at merge, next to `actual_cost`.
  `impl_step_stats` and `design_step_stats` steps get `models`.
- Each turn is priced by its own model already (`metrics.TurnCost`, `metrics.CodexCost`); the split
  adds the same cost per model, subagents included.
- Recorded conversations have no model split. Whatever the models do not cover shows as `other`.
- Backfill: named migration steps. They read the transcripts that still exist and never change a
  saved cost. A row with no transcript keeps an empty Models cell.

## Tasks

- [x] Add `ModelCosts` to the ticket schema (`model_costs`) and the loaded `tickets.Ticket`.
- [x] Split cost per model in `ralphloop/metrics` (Claude turns, subagents, Codex requests); stamp
      `model_costs` in `WriteMergedMetrics`.
- [x] Add `Models` to `ImplStepStat` and sum it in `epicstats.SumEpic`.
- [x] Add `Models` to `DesignStepStat` and fill it in `designstats` (Claude and Codex responses).
- [x] Migration `ticket-model-costs`: stamp `model_costs` on done tickets from their transcripts.
- [x] Migration `impl-step-models`: restamp `impl_step_stats` of merged loop epics with the models.
- [x] Migration `design-step-models`: add the measured models to saved Design steps.
- [x] Wire: `models` on `CostStep`, sorted by cost; Retro rows get them too.
- [x] Web: a Models column on the costs table.
- [x] Tests for each part; update the schema snapshot.
