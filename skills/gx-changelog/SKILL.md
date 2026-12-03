---
name: gx-changelog
description:
  Draft a CHANGELOG.md entry for the next version from the epics merged and commits made since the
  last version tag. Use when asked to update the changelog.
---

# gx Changelog

The entry is **highlights** for the project's users: concise, short and interesting.

## Two call shapes

This skill is entered two ways, and its last step differs between them:

- **Invoked directly by a user** (`/gx-changelog`): after drafting and reviewing the entry, write it
  into `CHANGELOG.md` yourself.
- **Invoked as a sub-agent by another skill** (e.g. `gx-bump`): do the same drafting and review, but
  return the drafted entry text to the caller instead of writing it. The caller owns the write and
  commit steps in that case.

Everything before the "write vs. return" step is identical in both cases.

## Workflow

1. **Gather the changes.** Start a cheap subagent (Agent tool) and give it the "Sources" section
   below. It returns the changes grouped by epic, with the commits outside any epic listed apart.
   Done when every merged epic and every commit since the last version tag is accounted for.
2. **Draft the entry** from its report, following "The entry" below.
3. **Write vs. return** (see "Two call shapes" above):
   - Direct invocation: update `CHANGELOG.md` on disk.
   - Sub-agent invocation: return the drafted entry text to the caller; do not touch
     `CHANGELOG.md`.

## Sources

**Epics** merged since the last version tag. Each epic is a folder with a `ticket.md`, under
`gx tickets root` or its `.archive/`. Take the ones whose `merged_at` is later than the tag's
commit date. `range_base..range_tip` in the same file are the epic's commits.

- **Feature epic:** its `## Summary` section decides what the bullets are about. Check its tickets
  for breaking changes, and for anything the summary promises that was not built.
- **Follow-up epic** (`follow-ups*`, a batch of unrelated fixes and small ideas): its summary is too
  general to use. Read its tickets.

**Commits** from the last version tag to `HEAD` that belong to no epic. Read them from git.

Where there are no epics, or an epic has no `## Summary`, use the commits.

## The entry

```md
## v1.2.3 - {date}

### Breaking

- `tool check` now also builds changed packages. Fix build errors before you upgrade.

### Features

- You can now ...

### Changes

- The epic page now ...

### Fixes

- Restarts no longer lose an open question.
- Plus smaller fixes to web chat and agent sessions.
```

Sections, in this order, leaving out the empty ones:

- **Breaking:** every change that can make something fail, or be refused, that worked before. Say
  what to do after the upgrade, when there is something to do. The heading is the only label these
  bullets need.
- **Features:** new things a user would care about. A feature epic gets one or two bullets, which
  include the bugs fixed in it before this release.
- **Changes:** existing behaviour that a user will notice works differently or faster.
- **Fixes:** at most 5 notable bugs, then one line summing up the smaller ones.

Every bullet is one sentence of about 25 words at most, saying what the user can now do or what no
longer breaks. The most interesting bullet comes first in its section. Work that users cannot notice
(tests, refactors, housekeeping) stays out.

Older versions in `CHANGELOG.md` keep their current format.

## Picking the version

- If the invoker names the target version or bump type (e.g. `/gx-changelog patch`, or a
  bump type/version passed in from a caller), use it directly.
- Otherwise, infer from the changelog's own state:
  - If the latest section at the top of `CHANGELOG.md` is already tagged (a matching git tag
    exists), create a new `Unreleased` section above it.
  - If it isn't tagged yet, update that section in place instead of creating a new one.
