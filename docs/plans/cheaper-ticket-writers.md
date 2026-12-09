# Cheaper ticket writers

Goal: cut gx-writer code exploration by instruction changes only. Model the cap on
`docs/specs/usage-cost-watch-evolve-cost.md` (digest-only rule, cap, closing `Not read:`).

The plan YAML refuses unknown keys, so pointers travel in the writer prompt, not the plan file.

- [x] Read skill text, tests that pin it (size limits in `skills/skilltext/to_tickets_split_test.go`)
- [x] SKILL.md: main session records pointers while exploring and hands them to each writer
- [x] publishing.md: writer prompt carries pointers, its user stories, and the call cap
- [x] writer.md: start from pointers, read-once rule, `rg -n` and ranged reads, call cap, `Not read:`
- [x] skills/claudeagents/gx-writer.md: same rules in the agent text
- [x] Raise the size limits the new text needs, run `skilltext` and agents tests
