# Judge pace

## Problem Statement

gx starts a Judge as soon as a follow-up is filed, and runs up to two at once. Follow-ups arrive in
bursts. One hour saw 103 Judges start. A burst like that uses a large share of the 5-hour usage
window and some of the weekly window, and ticket work then has less to run on. The only usage stop
today is at 98%, which is too late to protect ticket work.

## Solution

gx paces Judge starts with the **Judge pace** from the glossary. It starts at most a set number of
Judges in the last 60 minutes (default 6). It also starts no new Judge while a usage window is at
or above its stop mark (default 70% for the 5-hour window, 80% for the weekly window).

A waiting Judge keeps its ticket and starts by itself when the pace allows it. The Follow-ups page
says why it waits and when it can start next. The three values are on the web Settings page, next to
the Judge limit. A Judge that the Person's own action starts (Retry, an answer, Reopen) skips the
pace.

## User Stories

1. As the Person, I want at most a set number of Judges to start in any 60 minutes, so that a burst of
   follow-ups does not use up the usage window at once.
2. As the Person, I want the default to be 6 Judge starts in 60 minutes, so that the pace works before
   I change anything.
3. As the Person, I want one count of Judge starts across all projects, so that a busy project does not
   multiply the limit.
4. As the Person, I want the count of Judge starts to survive a server restart, so that a restart does
   not give a burst a fresh allowance.
5. As the Person, I want every start of a Judge to count, including gx's automatic second attempt and
   a Judge that skipped the pace, so that the count matches the usage Judges really take.
6. As the Person, I want no new Judge while the 5-hour window is at or above its stop mark (default 70%), so
   that ticket work keeps the rest of the window.
7. As the Person, I want no new Judge while the weekly window is at or above its stop mark (default 80%), so
   that ticket work keeps the end of the week.
8. As the Person, I want Codex Judges to follow the same three settings against Codex's own windows, so
   that the pace works for both harnesses without more settings.
9. As the Person, I want a window with no current reading to hold nothing, so that missing data does
   not stop Judges for good.
10. As the Person, I want waiting Judges to start oldest first, by themselves, once the pace allows, so
    that I do nothing to restart them.
11. As the Person, I want extra usage and the lifting of the 98% usage stop to leave the stop marks in
    force, so that the marks only move when I move them.
12. As the Person, I want ticket work and other agents to be untouched by the pace, so that only Judges
    wait.
13. As the Person, I want a Retry of a failed Judge to skip the pace, so that my request runs now.
14. As the Person, I want my answer to a Judge's question to skip the pace for the Judge it starts, so
    that my request runs now.
15. As the Person, I want Reopen to skip the pace for the Judge it starts, so that my request runs now.
16. As the Person, I want a Judge that skips the pace to still obey the 98% stop, the rate-limit hold
    and the agent limits, so that skipping the pace is not skipping safety.
17. As the Person, I want the second line of each waiting row on the Follow-ups page to show why the
    pace holds it and the next start time, so that I know nothing is broken.
18. As the Person, I want the follow-up's detail card to show the same reason and time, so that I see
    it where I read the follow-up.
19. As the Person, I want the next start time to be the window's reset time when a stop mark holds, and
    the next free start when only the hourly limit holds, so that the time is true to the cause.
20. As the Person, I want a follow-up that waits for a source epic to keep its "waits for" text and
    show no pace text, so that the real cause stays visible.
21. As the Person, I want the Follow-ups page to update when the pace starts or stops holding, so that I
    do not reload to see the truth.
22. As the Person, I want `gx server tickets explain` on a held Judge to name the pace, its cause and
    the next start time, so that I can diagnose a wait from the same answer the scheduler uses.
23. As the Person, I want to set the hourly limit, the 5-hour stop mark and the weekly stop mark on the
    web Settings page next to the Judge limit, so that I tune the pace without editing files.
24. As the Person, I want Settings to refuse an hourly limit below 1 and a stop mark outside 1 to 98,
    so that I cannot save a value that has no meaning.
25. As the Person, I want a changed pace setting to apply without a restart, so that raising a mark
    starts waiting Judges at once.
26. As the Person, I want the pace to need no pause, no button and no off switch, so that it never asks
    for my attention.
27. As the Person, I want the sidebar's Judge rows to stay as they are, so that the pace adds no noise
    there.
28. As the Person upgrading gx, I want my ticket store to migrate for the new ticket field without
    manual work, so that no project is blocked.

## Implementation Decisions

### Where the pace holds a Judge

gx writes and queues the Judge ticket as it does today. The pace is a claim hold. It sits next to the
rate-limit and 98% usage holds, in the one function that both the claim pass and the explain verdict
ask. It applies to Judge tickets only. The rate-limit hold and the 98% usage gate are asked first, so
their reason wins in the explain verdict. The pace is asked last.

A held Judge stays open and does not hold up the next one, as today. The pace is not a pause and adds
no pause kind. Judges keep their oldest-first order and the `max-judges` limit (default 2).

### The pace module

One module owns the whole rule. It takes the settings, the record of Judge starts, the harness's
usage windows and the current time. It answers whether the pace holds a Judge of that harness, why,
and the next start time. The claim hold and the Follow-ups list both ask it, so they cannot disagree.
Its clock is injectable. The 98% usage stop's own rules do not change.

### Hourly limit

The pace holds when the number of Judge starts in the last 60 minutes is at or above the limit. The
count is one number across all projects and both harnesses. The next free start is the time at which
enough old starts leave the 60 minutes for the count to drop below the limit. This also holds after
the Person lowers the limit under the current count.

### What counts as a start

A start is a claim of a Judge ticket that goes on to launch. gx records it in the same step as the
claim, so one claim pass cannot pass the limit by claiming several Judges. These count:

- the first start of a Judge;
- gx's automatic second attempt, and a claim again after a budget stop or a lost agent;
- a Judge that skips the pace;
- a claim whose launch then fails.

A claim that pauses instead of launching does not count. A relaunch inside one claim (a hung or dead
holder) does not count again. Adopting a live Judge after a server restart does not count.

The record of starts is kept in the state directory and survives a restart. Entries older than 60
minutes may be dropped. A missing or unreadable record reads as no starts, so starts made before the
upgrade do not count. The implementer picks the file's name and format.

### Stop marks

The stop marks read two sources for the Judge's harness:

- the usage sample that the 98% usage gate reads. That is the newest usage record that gx's scan
  finds for the harness, from its ticket agents, Judges included, and for Codex also from
  interactive sessions. It gets old when no gx agent of the harness runs;
- the stored timed `/usage` readings (every 30 minutes, or every 15 while a stored window is above
  85%). A reading that a Person asks for (the web refresh icon, `gx usage refresh`) is stored the
  same way and counts too. They cover the whole account, including use outside gx.

For each window, the pace uses the source that saw that window most recently. It compares the
sample's seen time with the reading's received time. A source that lacks the window does not count
for it. The 98% usage gate still reads only the sample.

- A mark holds while the window's used percentage is at or above the mark and its reset is still ahead.
- A window that neither source has, or whose newest number has a reset in the past, holds nothing.
  The hourly limit still applies.
- The 5-hour mark applies to the short window and the weekly mark to the long one. For Codex the
  sample uses the same split as the 98% gate, and the reason names the window as the gate does. A
  window from a timed reading is named by its slot, 5-hour or weekly.
- Extra usage changes nothing. The override that lifts the 98% stop does not lift a stop mark.

When a stop mark holds, the next start time is that window's reset time. When several causes hold at
once (both marks, or a mark and the hourly limit), the pace reports the cause that ends last, with
its time.

### Skipping the pace

Every Judge that a Person's action starts skips the pace. These are Retry, an answer that starts a new
Judge, and Reopen. This holds for the web and for the matching CLI verbs, which run the same code. An
answer that publishes the drafted tickets starts no Judge. A Judge that the follow-up scan starts is
paced, including the one that starts after the Person releases a claimed follow-up.

No other verb sets the skip. Retry is the only verb that restarts a paused Judge, and the other write
verbs refuse a paused one. Cancel works on any Judge and starts nothing. A Judge that is not paused
does not get that refusal. If another write makes a Judge ticket claimable again, the ticket keeps
the skip field it had, so a Judge without it is paced.

The skip is a new optional boolean field on the Judge ticket. Absent means false. gx writes it when it
creates the Judge, before the ticket can be claimed. It stays on the ticket, so gx's automatic second
attempt of that Judge also skips the pace. A skipping Judge still obeys every other hold and limit,
and its start counts.

The ticket schema change needs a new named migration step, which rewrites nothing, and an update of
the schema snapshot. The implementer picks the field name and the step name.

### Explain verdict

A pace hold has its own verdict, built like the usage verdicts. It starts with `Judge pace: `, names
the cause (hourly limit, 5-hour mark or weekly mark, with the harness's window name) and gives the
next start time in UTC RFC 3339 form. Every place that shows a claim verdict today shows this one. It
offers no override button. The implementer picks the rest of the wording.

### Follow-ups list and page

A waiting row of the Follow-ups list gains two optional fields: the pace cause and the next start
time. They are set when the row has an unclaimed Judge that the pace holds. They are not set for a row
that waits for a source epic, a row with no Judge yet, or a Judge that skips the pace. All paced rows
of one harness carry the same time. There is no estimate per row.

The fields describe the pace's own hold. A row shows them while the pace holds, even if another hold
also applies. A row that only another hold or limit keeps waiting looks as it does today.

On the page, the second line of a paced row follows the shape of the source-epic wait: the project,
then the cause and the next start time, in place of "filed ... ago". The detail card shows the same
cause and time on its own line, where it shows "Waits for" today. The time names the day when it is
not today. The implementer picks the wording and the time format, in line with the page's other
texts.

The server publishes an event when the pace's answer changes (a hold starts or ends, or the next start
time moves), so an open page refetches. The sidebar's Judge rows do not change.

### Settings

Three new keys in the execution queue config, beside `max-judges`:

| Setting | Default | Allowed |
| --- | --- | --- |
| Judge starts per hour | 6 | whole number, 1 or more |
| 5-hour stop mark (percent) | 70 | whole number, 1 to 98 |
| Weekly stop mark (percent) | 80 | whole number, 1 to 98 |

All three are global, with no project override. They are in the settings registry, in the same group
as the Judge limit, so they show on the web Settings page and in the generated config schema. A change
applies without a restart and wakes the claim loop.

A registry number entry has a minimum but no maximum today. Add a maximum to the registry entry and
honor it everywhere the minimum is honored: the schema, the write check and the web input. Config
loading clamps a hand-edited value into the allowed range, as it does for `max-judges`.

There is no off switch. A high hourly limit with both marks at 98 turns the pace off in effect. There
is no "start anyway" button. The Person raises a value in Settings.

The description of each stop mark setting reads: "When the usage window is at or above this mark, no
new Judge starts". The implementer picks the key names and labels.

## Testing Decisions

A good test states what gx does from outside: which Judges it claims, what explain and the Follow-ups
list answer, and what the page shows. It does not read the pace module's internals.

Seams:

- **The server, through its claim pass and its reads.** This is the main seam. The existing server
  rigs already drive Judges, seed usage samples and read explain. It is the highest point that shows
  the hold, the skip, the restart and the list fields together. Tests seed the start record, the
  usage sample and the timed readings, and inject the clock. They never wait for real time.
- **The Follow-ups page component.** The row and card texts are render logic, so a component test with
  a stubbed list covers them. Prior art is the existing test of the "waits for" line.
- **The settings registry and config loading.** The existing guard and registry tests cover the new
  keys, the maximum and the clamp.
- **The migrations schema snapshot** covers the new ticket field.

Prior art: the Judge scheduling tests, the usage-gate claim hold tests, the Judge retry tests and the
Follow-ups list tests.

Existing tests, fixtures and e2e flows that start more than 6 Judges in an hour set a high hourly
limit in their config. The product default stays 6.

No new Playwright flow. Extend an existing Judge flow with one pace pass.

## Verification

Hourly limit (stories 1 to 5, 10 to 10)

- Surfaces: `gx server settings`, `gx server settings-set --set`, `gx server tickets explain`,
  `gx server follow-ups --json`. Temporary fixture server, scenario `judge`, shape `run`.
- "Held" means explain on the Judge prints a line that starts with `Judge pace: ` and the follow-ups
  list shows the row as waiting with a pace cause and a next start time.
- `gx server settings --json` on a fresh fixture reads 6 for the hourly limit (the text output prints `not set` for an unset key).
- Set the limit to 1. File one follow-up in project `demo`, then one in project `side`. The first
  Judge runs and closes its follow-up. The second is held with the hourly-limit cause, and its time is
  about 60 minutes after the first start.
- Restart the fixture server. The second Judge is still held with the same time.
- Set the limit to 2. The held Judge starts with no further action.
- Set the limit to 3 with two starts recorded, then file three follow-ups: only the oldest starts and
  the other two are held with one shared time.
- On a fresh fixture, set the limit to 2 and hook the first follow-up with `fail`: its first attempt
  and gx's automatic second attempt use both starts. A second follow-up is then held.

Stop marks (stories 6 to 9, 11 to 12, 19 to 19)

- Surfaces: `gx server tickets explain`, `gx server follow-ups --json`, `gx server settings-set --set`,
  `gx usage override`, `gx server queue add`. Temporary fixture server, scenario `judge`, shape `run`.
- New scenario work: a `judge` fixture option that seeds the Claude and the Codex usage sample and
  timed readings with chosen 5-hour and weekly percentages, reset times and observation times. Fake
  Judges and timed readings do not overwrite them.
- "Held" means explain on the Judge prints a line that starts with `Judge pace: `.
- Claude 5-hour at 75% with a reset ahead: a new follow-up's Judge is held with the 5-hour cause, and
  the time equals the seeded reset. Set the 5-hour mark to 80: the Judge starts.
- Claude weekly at 85% with a reset ahead: held with the weekly cause and the weekly reset. Set the
  weekly mark to 90: it starts.
- Claude 5-hour at exactly 70%: the Judge is held. At 69%: the Judge starts.
- Both Claude windows at or above their marks: explain and the list give the later reset.
- Claude 5-hour at 75% with a reset in the past: the Judge starts. No usage sample and no
  timed reading: the Judge starts.
- Claude 5-hour at 40% in the sample and at 75% in a newer timed reading: held with the 5-hour
  cause. At 75% in an older timed reading and 40% in a newer sample: the Judge starts.
- A timed reading with the Claude 5-hour window at 75% and no usage sample: held.
- A timed reading at 99% that is newer than a sample at 40%: the Judge is held with a `Judge pace: `
  line, because the 98% stop reads only the sample.
- Queue the follow-up's project with extra usage on and the Claude 5-hour window at 75%: the Judge
  stays held with the 5-hour cause.
- Claude 5-hour at 99%, then `gx usage override claude`: the Judge stays held with the 5-hour cause.
- With Claude windows at or above the marks, `gx server queue add` an ordinary `demo` ticket: it starts.
- Codex: set `demo`'s default harness to `codex` (fixture started with `--fakecodex`, with a Codex
  login file in the fixture home), seed the Codex weekly window at 85% and no Claude sample. The
  `demo` Judge is held with the weekly cause, while a Claude Judge in `side` starts.
- Codex: an older sample with the weekly window at 26% and a newer timed reading at 85%: the `demo`
  Judge is held with the weekly cause.

Skipping the pace (stories 13 to 16)

- Surfaces: the web Follow-ups page, `gx server judges retry`, `gx server judges answer`,
  `gx server judges reopen`, `gx server tickets explain`, `gx tickets validate`. Temporary fixture
  server, scenario `judge`, shape `run`.
- New scenario work: a `judge` fixture option that seeds usage samples and timed readings.
- Prepare a failed follow-up (judge hook `fail`), a follow-up that asks a question and a result closed
  as fixed. Then set the hourly limit to 1 and seed the Claude 5-hour window at 75%, so every scan
  Judge is held.
- `gx server judges retry <follow-up>` starts a Judge at once. On a second failed follow-up, the web
  "Retry" button does the same.
- Answering the question with an option that is not recommended starts a new Judge at once.
- "Reopen" on the fixed result starts a Judge at once.
- A follow-up filed at the same time is still held.
- Seed the Claude 5-hour window at 99%, then retry a failed follow-up: the new Judge does not start,
  and explain names the usage stop, not the pace.
- `gx tickets validate <retried judge address>` passes.
- With the hourly limit at 2, no stop mark reached and one start recorded, retry a failed follow-up,
  then file a follow-up: the new scan Judge is held with the hourly-limit cause.
- With `max-judges` at 1 and a first Judge hooked with `hold`, a retried Judge does not start until
  the slot is free.
- With a seeded rate-limit hold, a retried Judge is held and explain names the rate limit.

What the web shows (stories 17 to 18, 20 to 21, 27 to 27)

- Surfaces: the web Follow-ups page, the sidebar's judge rows, the flows `judge.e2e.ts` 234 and
  `judge-board.e2e.ts` 238. Temporary fixture server, scenario `judge`.
- New scenario work: a `judge` fixture option that seeds usage samples and timed readings.
- New flow work: a pace pass added to an existing flow of `judge.e2e.ts` (shape `run`): hourly limit
  1, two filed follow-ups, the second row and its detail card show the hourly-limit cause and a time,
  then raising the limit on the Settings page gets it a result.
- A paced waiting row's second line shows the project, the cause and the next start time, and no
  "filed ... ago". Its detail card shows the same cause and time.
- With the page open, raise the limit so that the hold ends: the row moves on with no reload. With a
  Judge waiting for a slot (`max-judges` 1 and a first Judge hooked with `hold`), lower the hourly
  limit to 1: the pace text appears with no reload.
- With the weekly window seeded at or above its mark and a reset two days ahead, the time names the day.
- Shape `source`: a follow-up that waits for `demo:checkout` shows "waits for demo:checkout" and no
  pace text, also with the Claude 5-hour window seeded at or above the mark.
- The sidebar's judge waiting row reads the same with and without a pace hold.
- At 390 px width, the paced row and card show the full text with no sideways scroll.
- Flows 234 and 238 pass.

Explain (stories 22 to 22)

- Surface: `gx server tickets explain`. Temporary fixture server, scenario `judge`, shape `run`,
  hourly limit 1 and two filed follow-ups.
- `gx server tickets explain <held judge>` prints a line that starts with `Judge pace: `, names the
  hourly limit and gives an RFC 3339 time in UTC, and exits 0.

Settings (stories 23 to 26)

- Surfaces: the web Settings page, `gx server settings`, `gx server settings-set --set`, the global
  config file, the flow `settings-page.e2e.ts` that edits "Judge limit". Temporary fixture server,
  scenario `judge`, shape `run`.
- The web Settings page shows the three settings in the same group as "Judge limit", with values 6,
  70 and 80. Saving a change writes it to the global config file.
- Saving 0 for the hourly limit, 0 or 99 for either mark, or a fraction is refused with a message on
  the page. `gx server settings-set --set` with the same values exits non-zero. The config file does
  not change.
- The three settings are not offered as project overrides.
- Set the hourly limit to 1 and file two follow-ups. The held Judge shows no pause, no pause button
  and no notification. Raise the limit: it starts with no restart.
- The `settings-page.e2e.ts` flow passes.

Upgrade (stories 28 to 28)

- Surfaces: `gx server follow-ups`, `gx tickets validate`, the web Follow-ups page. Temporary fixture
  server, scenario `judge`, shape `upgrade`.
- After the pending migrations run, no project is in Migration block.
- Remove the shape's hold file, let a Judge be made, and run `gx tickets validate` on it: it passes.

## Out of Scope

- What a Judge does, and the Judge's model.
- The 98% usage stop for other agents.
- A separate off switch for the pace.
- A "start anyway" button above a stop mark.
- A start estimate per row.
- A per-project or per-harness pace setting.
- Pace text in the sidebar.

## Further Notes

- Research on 200 real Judges: one Judge is about 0.37 points of the 5-hour window and 0.05 of the
  weekly window (low confidence). A burst of 30 follow-ups is about 11 points of the 5-hour window.
  At 6 starts per hour it clears in about 4 hours.
- The weekly window often passes 80% days before its reset. Judges then wait until the reset or until
  the Person raises the weekly mark.
- Right after the upgrade, scan Judges may wait until the next weekly reset. On 2026-12-03 the
  Claude weekly window read 95%, with a reset on 2026-12-05 at 14:00 local time. At the default
  mark of 80%, that is a wait of about 44 hours.
- No Judge had run on Codex when the pace was designed, so nothing shows that a real Codex Judge run
  updates the Codex usage sample. The Codex stop marks work from the timed readings even if Judge runs
  save nothing. The number is then up to about 30 minutes old while those readings succeed. No real
  Codex Judge run is needed before the build.
- On 2026-12-03 the Codex account reported only a weekly window. With no 5-hour number, the 5-hour
  mark holds nothing for Codex.
