# Model usage stats

Two Cost cards on the Stats page (Claude, Codex): each model's share of estimated USD, as a pie for
the whole range (hover for details) and 100% stacked bars per day. Both follow the range and project
filter, include all agent work, and are pinnable.

- [x] Store the model on new Claude spend records (collector)
- [x] One-time migration step that fills the model of old Claude records from the transcripts
      (like `claude-root-fill`); records with no transcript stay empty and show as "Unknown"
- [x] Serve dollars per day and model, per harness, in `/v1/stats`
- [x] Web: the two cards, readable model names, pie with hover tooltips, daily 100% bars
