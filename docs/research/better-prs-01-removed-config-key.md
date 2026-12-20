# Removed config key: what happens to `skills.pr-text`

Question: gx:better-prs/01. All paths are repo-relative, read at commit 2d8a5e464 (branch `better-prs-design`). Source reading only.

## Answer in short

- A removed key in the global `config.json` is silently ignored. Nothing to do.
- A removed key in a project's `project.json` makes the whole file fail to load, unless the key stays in the project whitelist. That would break every read of that project's `project.json` (about 50 call sites).
- There is no migration step, deprecated-keys list or warning for config keys. The precedent is: delete the field, the registry entry and the label, and add a test that an old key is ignored.
- `skills.pr-text` can be set in both global and project files, so the spec must say what happens to a project file that still has it.

## Load behavior

- Global file: `Parse` calls plain `json.Unmarshal` into `rawConfig` (`config/config.go:236-241`). There is no `DisallowUnknownFields`, so an unknown key is dropped without a warning or an error. The key is read only if its field exists (`config/rawconfig.go:60` has `PRText *string \`json:"pr-text"\``; `config/config.go:369-370` copies it).
- Project file: `ParseProjectFile` runs `checkProjectKeys` first (`config/ticket_store.go:151-155`). That function rejects any key outside a whitelist with `key not allowed in project.json: skills.pr-text` (`config/project_overrides.go:47-77`). The error comes from `ReadProjectFile` (`config/ticket_store.go:134-146`).
- The whitelist is derived from the registry: entries that apply to a project, plus exclusions marked `Project: true` (`config/project_overrides.go:18-43`). Removing the registry entry for `skills.pr-text` removes it from the whitelist, so an old project file would then fail.
- `ReadProjectFile` has about 50 non-test callers (for example `server/projects/projects.go:149`, `server/merge/merger.go:72`, `tickets/validate.go:15`, `cmd/check/check.go:280`, `server/prwatch.go:89`). Many treat an error as "project unreadable"; some ignore the error and use a zero `ProjectFile` (`tickets/archive.go:72`, `server/judges/ready.go:60`). I did not trace each one, so the exact symptom per caller is not confirmed.
- The settings read and apply paths also call `ParseProjectFile` (`server/settingsapi/read.go:231`, `server/settingsapi/apply.go:204`).
- Doc comment on the loader says "key whitelist and types only" and that unknown enum values load (`config/ticket_store.go:148-150`). Unknown keys are the one thing it does reject.

## Existing mechanisms for retired keys

- Config migrations only move files: `config/migrate.go` has `MigrateDir` and `MigrateStateFiles`, and `docs/specs/server-lifecycle-safety.md:61` says "The repo has no mechanism that migrates a changed config default (config migrations only move files)". `migrations/steps.go` migrates tickets, not config keys.
- No deprecated-keys list exists. `config/registry/exclusions.go` is not one: it lists keys that are valid but deliberately not on the web page, and the guard test fails when an exclusion names a key that no longer exists (`config/settingsguard_test.go:186-192`, message "is for a key no longer in ... Remove it"). It also fails when a registry entry names a missing key (`config/settingsguard_test.go:169-175`). So when the field goes, the entry and any exclusion must go too.
- Alias precedent (kept, not removed): `agents.resume-on-start` was renamed to `agents.restore-sessions-on-start`. The old key stays as a hidden field `OldResumeOnStart` (`config/rawconfig.go:73-75`, `config/config.go:406-411`) and as an exclusion "legacy alias" (`config/registry/exclusions.go:13`). It was meant to live "for one release" (`docs/specs/pause-terminology.md:80`). The exclusion has no `Project: true`, so the alias is global only.
- Removal precedent 1, `server.tcp-listen` (commit `bbeaa12c4`, "remove-tcp-impl/04"). It touched `config/config.go`, `config/rawconfig.go`, `config/registry/entries_core.go`, `config/registry/entries_core_test.go`, `config/registry/labels.go`, `config/server_test.go`, `docs/config-schema.json`, `server/settings/startuponly_test.go`, and added `TestStart_RemovedTCPListenKeyIsIgnored` (`server/lifecycle/configreload_test.go:180-210`): the server starts with the old key, with no warning and no pending restart. `CHANGELOG.md:767` says "An old `tcp-listen` key in a config file is ignored." That key was global only, so the project-file problem did not come up.
- Removal precedent 2: `orchestrator` config key removed (`CHANGELOG.md:1709`), and the old agent-cap key aliases removed (`CHANGELOG.md:1774`, marked Breaking). I did not read their diffs.
- Ticket-side contrast: for ticket frontmatter, an unknown `children` field is rejected by the loader and `gx tickets migrate` drops it (`CHANGELOG.md:1954-1956`). Config has nothing like it.

## Every place that reads `skills.pr-text`

Code:

- `config/skills.go:23-24` field `SkillsConfig.PRText`.
- `config/rawconfig.go:60` raw field, `config/config.go:369-370` copy into config.
- `config/project_overrides.go:115` project overlay (`firstNonEmpty`). The project type is `ProjectFile.Skills *SkillsConfig` (`config/ticket_store.go:63`), so the same struct serves both files.
- `config/registry/entries_agents.go:88-89` registry entry (section Pull requests, Skills; `ProjectOverridable: true`). This also drives the web Settings page and the project whitelist.
- `config/registry/labels.go:49` label "PR text skill".
- `config/registry/live_keys_test.go:44` live-key list.
- `server/settings/settings.go:115-116` and `:262` (`Settings.PRTextSkill`).
- `server/projects/projects.go:379-393` (`skillsConfig`, `Registry.PRTextSkill`).
- `server/prflow/open.go:74-75` interface method, `:125` passes `Skill: h.PRTextSkill(root.Project)` into `TextJob`.
- `server/prflow/pretext.go:30-47` `TextJob.Skill`; the ticket body gets a `Skill: <value>` line; `jobFromBody` reads it back (`:49-62`), which is how a retry keeps the skill (`:149`).
- `skills/gx-pr-text/SKILL.md:17-18` tells the agent to read the named skill's `SKILL.md` by path.
- `docs/config-schema.json:1049-1051`.

Tests:

- `config/skills_test.go:69-80`, `config/project_overrides_test.go:368-385`, `config/registry/registry_test.go:284` (pins the section's keys), `config/registry/entries_agents_test.go:31`, `config/registry/live_keys_test.go:44`.
- `server/prflow/pretext_test.go:66,104,147` (`Skill: my-skill`).
- `skills/skilltext/pr_flow_rules_test.go:23` requires the anchor `` `skills.pr-text` `` in `gx-pr-text/SKILL.md`.

Docs and specs that name it: `docs/specs/pr-flow.md:36,43,149,333,382`, `docs/specs/settings-page.md:326,590`, `docs/specs/settings-cleanup.md:111`. These are old specs and need no edit.

Not found: no web UI source file mentions `skills.pr-text`. The web Settings page is built from the registry, so removing the entry removes the row. `rg "pr-text" webui/src` finds only the `writing-pr-text` and `pr-text-failed` epic states, which are unrelated to the key.

Not touched by the key (named so the spec does not confuse them): the `pr-text` ticket type, its states, `GroupQueuePRText`, `gx-pr-text` launch (`ralphloop/agent/agentskill/agentskill.go:29`, `server/sched/launch.go:123`), and `prTextMode` (`server/merge/iterationmode.go:81-99`). They stay unless the spec removes the pr-text ticket as well.

## Why the key may seem not to work

These are findings from reading code, not from running it.

- Only a name is handed over. `PRTextSkill` returns the raw config string and the ticket body gets `Skill: my-skill` (`server/prflow/pretext.go:43-45`). `SKILL.md` then says "read that skill's `SKILL.md` by path" (`skills/gx-pr-text/SKILL.md:17-18`). No code resolves a skill name to a path: `rg` over `server/prflow`, `server/sched`, `ralphloop/agent/agentskill` finds no lookup. The agent has to find the file itself.
- The agent works in the epic's feature worktree, read only (`server/merge/iterationmode.go:95-99`: `ScratchDir` is `<WorktreeDir>/<epic>`). A skill that lives in the person's `~/.claude/skills` or another repo is outside it. A skill in the project repo would be inside it only if it was committed on the feature branch.
- The setting text says "The skill that writes the pull request title and body" and nothing about a path (`config/registry/entries_agents.go:88-89`), so a person has no hint that a name may not resolve.
- The launch is a fixed command, `/gx-pr-text <addr>`, and the skill has `disable-model-invocation: true` (`skills/gx-pr-text/SKILL.md:6`). A custom skill is never launched as a command (`docs/specs/pr-flow.md:149` says "not run as a command").
- `skills.ci-fix` is different: it is a list of skills that `ci-fix` tickets run in order, so it does not have the same "read by path" step.
- The `launchNote` for `pr-text` is empty on purpose (`server/sched/launch.go:123-124`), so the launch gives the agent no extra path hint.
- Not confirmed: whether a person's skill name actually failed in a real run. That needs a live probe or a person's report; no log was read.

## Options for the spec (not decided here)

- Remove the field, entry, label, schema and tests, and keep the old key in global files as ignored (matches the `tcp-listen` precedent, no change needed for `config.json`).
- For `project.json`, either keep `skills.pr-text` in the whitelist as an accepted-and-ignored key (an `Exclusion{Key: skills.pr-text, Project: true, Reason: reasonIgnored}` in `config/registry/exclusions.go`, like the `agents.*` keys at `:18-20`), or let old project files fail. The second option is a breaking change for any project that still sets it and has no migration to fix it. The first is the least risky. The guard then still wants the struct field to exist (`config/settingsguard_test.go:186-192` fails on an exclusion with no field), so the project struct would keep a hidden `pr-text` field, or the guard would need a new "retired" category.
- Add a one-line `CHANGELOG.md` note ("An old `skills.pr-text` key is ignored").

## Probe commands

No live probes ran. Searches used:

```sh
REPO=/Users/david/dev/gx/better-prs-design
rg -n "skills\.pr-text|Skills\.PRText|PRText\b|\"pr-text\"" $REPO --glob '!node_modules' --glob '!docs/**' --glob '!CHANGELOG.md' --glob '!GLOSSARY.md' --glob '!*.json'
rg -n "checkProjectKeys|ParseProjectFile" $REPO --glob '*.go'
rg -n "tcp-listen|TCPListen" $REPO --glob '*.go'
git -C $REPO show bbeaa12c4 --stat
```
