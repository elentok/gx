# Cost per session and the jump warning

## Problem Statement

A Person can see total spend on the Stats page, and its spike marks show hours or days with a lot of
spend. Neither shows that one session of an Agent group became more expensive. A skill, prompt or
model change can double the cost of every session of a group, as happened to Evolve on Nov 26, and
the Person finds out only after it has used much of the weekly limit.

## Solution

The Spend section of the Stats page shows one card per Harness with a daily chart of the average
cost per session, one small chart per Agent group. Once an hour gx checks each group. When a group's
average jumps, gx marks the jump on the chart and sends one "Cost jump" notification through the
Channels the Person already set up.

## User Stories

1. As a Person watching costs, I want a daily chart of each Agent group's average cost per session,
   for Claude and for Codex, so that I can see which kind of work became more expensive.
2. As a Person investigating a change, I want the chart to follow the From and To range and the
   Agent group filter, so that I can look at one group or an older period.
3. As a Person scanning the card, I want the groups with a jump first, then the most expensive, each
   with its latest 2-day average, so that I find what needs attention.
4. As a Person reading the chart, I want days with no sessions and days with incomplete data to look
   different from cheap days, so that I do not read a gap as a saving.
5. As a Person watching costs, I want a notification within a day when a group's average cost per
   session jumps, so that I can act before it uses much of my weekly limit.
6. As a Person reading the chart, I want a mark on the day of each warning with the numbers behind
   it, so that I can see what jumped, when and by how much.
7. As a Person receiving warnings, I want one warning per jump, also across server restarts, so that
   a lasting jump does not warn every hour or every day.
8. As a Person choosing notifications, I want a "Cost jump" row with its own chips per Channel, so
   that I can turn the warning on or off without changing other notifications.
9. As a Person who receives the warning, I want a click to open the chart card of the warning's
   Harness, so that I see the jump at once.
10. As a Person in a Rest period, I want the warning held and sent when the rest's quiet time ends,
    so that I do not lose it.

## Implementation Decisions

### Session and day

- A session is one Harness, root conversation and Agent group in the spend records, with its
  subagents. Its cost is the sum of all its records, in estimated dollars.
- A session counts once, on the server's local day of its first record, with its whole cost so far.
  A past day's average can still rise while a session from that day runs.
- Records with no session or no time are left out. Claude sessions can be told apart from Nov 20,
  2026 on, so earlier days are gaps.
- All projects count together. Claude and Codex have separate averages and separate warnings.
- The chart and the jump check use one query of the spend store for sessions by start day. It visits
  only sessions that have a record on a day in the asked range, and adds no stored aggregate.

### Jump rule

- A group jumps when both hold: the mean cost of its sessions of the last 2 calendar days, today
  included, is at least 1.5 times the mean of its sessions of the 7 days before them; and
  `mean >= base_mean + 4 * base_stdev / sqrt(n)`, where `base_stdev` is the population standard
  deviation of the older sessions and `n` is the number of recent sessions.
- The check needs at least 5 recent sessions, 5 older sessions and one session that started today.
  There is no minimum rise in dollars.
- Every Agent group is checked except Chat and Other.
- The check uses every day that has records, partial days included.

### Hourly check and repeats

- The server runs the check once an hour. The first check after a start runs once the startup
  migrations have ended and the first token collection has run.
- gx keeps, per Harness and group, the last day the rule was met. A group that meets the rule warns
  when it has no such day, or when at least 3 full calendar days lie between that day and today.
  Every check that meets the rule updates the day. Days with the server off count as not met.
- A failed check is logged and runs again the next hour.

### Stored warnings

- A warning holds the Harness, the group, the local day of the check, the recent mean, the older
  mean and whether it was sent. The chart mark, its tooltip and the notification all read these
  stored values, so they agree even when costs change later.
- Warnings and last-met days are kept in their own file in the state folder, outside the spend
  store, which is a rebuildable cache (ADR 0056). A rebuild of the spend data keeps them.
- A warning is stored before it is sent. A warning that cannot be stored is not sent and is retried
  by the next check.

### Notification

- A new Notification kind "Cost jump", on by default, with the hint "A group's average cost per
  session jumped". Its row follows "Budget and usage". "Budget and usage" stays as it is. No config
  migration is needed. The implementer picks the permanent kind id.
- One message per Harness and group, sent to the global destination, with these words (the numbers
  are examples):

  > 📈 Claude Evolve cost per session jumped
  > $5.90 on average over the last 2 days, 1.7x the $3.50 of the 7 days before.

- The message opens the Spend section (`/stats/spend`) at the warning's Harness card. Telegram and
  Slack add the full link as a line when gx knows its web address.
- Each Harness and group has its own target path, so a phone or desktop notification for one group
  never replaces another group's. The implementer picks how the path carries the Harness and group.
  The path sets no Agent group filter and no range.
- With the row off for every Channel, the warning is still stored and marked on the chart.

### Rest periods

- A warning that comes while notifications are quiet for a Rest period stays unsent. After an early
  unlock they stay quiet until the rest's original end.
- gx sends every unsent warning when the quiet time ends, and also after a server start and on each
  hourly check when notifications are not quiet.
- The rest runner's `NextWake` also picks `QuietUntil` when the Rest periods feature is on, so the
  Rest period's end hook runs at the rest's original end after an early unlock, with no heartbeat.
  The Claude login notices share that hook, so they get the end of quiet time on time too.
- The Rest period's end hook holds one subscriber today, the Claude login notices. It takes several,
  so both get the end of the quiet time.

### Spend read

- The existing Spend page read also returns, per Harness, the chart data: the days of the range,
  their coverage, and per group the daily average and session count, the latest 2-day average and
  the warnings in the range with their stored values. A read of the sessions behind one bar returns
  none of it.
- `gx server stats spend --json` returns the same data. The text output does not change.
- The range is From to To when both are set, else the 30 days ending today. Past-window steps, the
  Step filter and Split by do not change the chart.

### Chart card

- One card per Harness, full width, below that Harness's limit window cards, titled "Claude ·
  average cost per session" or "Codex · average cost per session", with the range and "all
  projects".
- One small chart per group that has a session in the range, each with its own scale and one top
  value: three in a row on desktop, two on a mid-size screen, one on a phone. A single group fills
  the width.
- Groups with a warning in the range come first. Inside each set, the highest average over the whole
  range (all sessions weighted equally) comes first.
- The number by a group name is the average of the sessions of the 2 days ending at the range's To
  date (today by default), or "—" with none.
- A day with no sessions is a gap. A day whose coverage is partial or unavailable is shaded.
- A warning is a red ring and triangle on the day's point, plus "jumped <date>" by the group name.
  With several warnings in the range each gets a mark and the name shows the latest date.
- The tooltip shows the day; "$2.10 a session · 6 sessions" or "No sessions this day"; "Spend may
  be incomplete" on a partial day; "No spend data" on an unavailable day; and on a warning day
  "Jumped: $5.90 over 2 days, 1.7x the $3.50 of the 7 days before".
- The footnote reads "Estimated dollars. The number by a group is its average over the last 2 days.
  A session counts on the day it starts.", then "The shaded day, Dec 21, may be incomplete." for one
  shaded day or "Shaded days may be incomplete." for several, then "Chat and Other never warn."
  naming only those of the two that are on the card.
- With no sessions in the range the card shows "No sessions in this range".
- A failed read shows the page's existing "Could not load spend" state with Retry. A rejected range
  shows the page's existing range error and no cards.

### Focus and keys

- Each small chart is one tab stop with the slider role, named "<Harness> <group>, average cost per
  session". Its value text is the tooltip text of the chosen day.
- Focus opens the tooltip on the last day of the range. Left and Right move between days, Escape
  closes the tooltip and leaves the focus on the chart, and after Escape Left or Right opens it again
  from the same day. Moving focus away closes it. A pointer hover or a tap shows a day's tooltip, and
  a tap elsewhere closes it.
- The card adds no buttons.
- Opening the page from a warning scrolls the Harness card into view once the data has loaded, on
  every open, and moves no focus.

### Glossary

- Add **Cost jump**: a rise in an Agent group's average cost per session that meets the jump rule,
  and the warning gx stores and sends for it.
- In **Rest period**, the Cost jump notification is a second exception to the rule that gx never
  sends held-back events later: gx sends it when the quiet time ends.

## Testing Decisions

- A good test seeds spend records, runs the server, and checks what the Person can see: the
  notification a Channel receives, the Spend read and the rendered page. It does not check file
  layouts or internal calls.
- Main seam: a temporary gx server with a seeded spend store, a fake chat channel and a controlled
  clock, with a way to run the hourly check at a given time. It is the highest point that covers the
  rule, repeats, restarts, rest periods, the kind row and the Spend read together.
- Second seam: the existing Spend page tests (Vitest) with a given Spend read, for card order, gaps,
  shading, marks, tooltip words, keys and the empty state. Layout and words need the rendered page.
- Cover the rule's edges on the main seam: 5 and 4 sessions on each side, no session today, the 1.5
  ratio, the standard error test, Chat and Other, separate Harnesses, a session over midnight, and
  the 3-day re-arm.
- Test the wake at the original end after an early unlock on `NextWake` or with a real timer. The
  test helper `AdvanceRest` calls `Tick` itself, so a test that uses it hides a missing wake.
- Prior art: the Claude login notice tests (notices, rest hold, restart), the Spend range and
  session tests, the Spend page tests and the notification router table test.
- The fixture scenario `cost-per-session` seeds real spend records and stored warnings. Its data
  comes from the prototype scenario; the prototype's server handler is not copied.
- The existing checks of the number of kind rows (17) become 18.

## New e2e flows

New e2e flows: 1

- **Spend page: average cost per session** (scenario `cost-per-session`): the cards come from seeded
  records through the real server, show three charts in a row on desktop and one on a 390 px phone
  with no sideways scroll, and opening the warning's path scrolls to that Harness's card. Vitest
  cannot check the server round trip, the layout or the scroll position.

## Verification

### Chart card (stories 1 to 4)

- Surfaces: web Spend section (`/stats/spend`) and `gx server stats spend --json` on a temporary
  server from the new fixture scenario `cost-per-session`. Flows: the new flow "Spend page: average
  cost per session", and catalog flow 254 (Spend page cards and group picker) still passes.
- `gx server stats spend --json` exits 0 and holds, for Claude and for Codex, 30 days and per group
  daily averages and session counts that match the seeded sessions, each counted once on its first
  record's day with its subagent cost. Records with no session are absent.
- `gx server stats spend --json --from <day> --to <day>` returns only those days, and each group's
  2-day average ends at the To date.
- In the page: one card per Harness below its limit window cards; groups with a jump first, then by
  average; the Agent group filter leaves one full-width chart and the other Harness card reads "No
  sessions in this range" when it has none; Step and Split by change nothing on the card.
- A day with no sessions is a gap and its tooltip reads "No sessions this day". A partial day is
  shaded and reads "Spend may be incomplete". The footnote names the shaded day or days and, of Chat
  and Other, those on the card.
- With the keyboard: Tab reaches each chart once. Each chart is a slider named "<Harness> <group>,
  average cost per session". Focus opens the tooltip on the last day, Left and Right move it and
  change the slider's value text to the tooltip text, Escape closes it, and Left or Right then opens
  it again.
- Scenario `cost-per-session-empty` shows "No sessions in this range" on both cards.

### Jump warning (stories 5 to 8)

- Surfaces: the captured Telegram and Slack messages, the web Spend section, `gx server stats spend
  --json` and the Notifications settings page, on a temporary server from the new fixture scenario
  `cost-per-session`, shape `live`: seeded records in which one Claude group and one Codex group
  meet the rule today, one Chat group and one Other group would meet it, no stored warning, and chat
  capture on. Flow: catalog flow 200 (Settings page), updated to 18 kind rows.
- After the server start, the capture file holds exactly one message for the Claude group and one
  for the Codex group, titled "<Harness> <group> cost per session jumped", with the line "$… on
  average over the last 2 days, …x the $… of the 7 days before." and a link to the Spend section.
  None is for Chat or Other.
- The Spend read and the card show a mark on today for both groups with the same numbers as the
  message, and the tooltip reads "Jumped: …".
- Restart the server: no new message arrives and the marks stay.
- The Notifications settings show a "Cost jump" row after "Budget and usage", with the hint "A
  group's average cost per session jumped", checked by default. On a fresh server of the same shape
  with that row off for Telegram and Slack before the first start, no message arrives and the marks
  show.

### Opening from a warning (story 9)

- Surface: web, on a temporary server from the new fixture scenario `cost-per-session`, shape
  `live` (records that meet the rule today, chat capture on). Flow: the new flow "Spend page:
  average cost per session".
- Open the link from the captured message: the Spend section opens with the warning's Harness card
  in view, the Agent group filter on All and no range. Open the other warning's link from the same
  page: its Harness card comes into view.

### Rest period (story 10)

- Surfaces: captured chat messages and the web Spend section, on a temporary server from the new
  fixture scenario `cost-per-session`, shape `rest`: seeded records in which one Claude group and one
  Codex group meet the rule today, no stored warning, a short Break running at start with a few
  minutes left, and chat capture on.
- No "cost per session jumped" message arrives while the Break runs, and the card already shows the
  mark. Restart the server during the Break: still no message. Let the Break end by itself: each held
  warning arrives once. Restart again: nothing more arrives.
- On a fresh server of the same shape, with no web page open, end the Break early with
  `gx rest unlock <sentence>`. No warning message arrives before the Break's original end, and each
  arrives once at that end with no other action.

**Mock states**

Each line uses `$(gx tickets root)/usage-cost-watch-cost-per-run-warning/mocks/05-cost-per-session-chart-v2.html`
and the new scenario `cost-per-session`, except `no-jump` (`cost-per-session-calm`) and `empty`
(`cost-per-session-empty`). The mock check opens a scenario's default shape, so these two states have
their own scenario names. In the part names, "page parts" are `sidebar`,
`nav-buttons`, `tray`, `header`, `group-filter`, `step-filter`, `split-by`, `heading-claude` and
`heading-codex`. "panels of G" means `<harness>-panel-G` and `<harness>-G-partial-day` for each G.
"Claude groups" are evolve, judge, initiative, investigate, design, chat, other, queue-verify,
code-review, queue-ci-fix, one-off, queue-implement, merge, triage, scheduled-skill, queue-pr-text.
"Codex groups" are chat, queue-verify, other, queue-implement. The mock states other than
`place-on-page` leave out the limit window cards; the real page keeps them, so scroll to the chart
cards. Dates and amounts follow the fixture.

- jump, width 1280, default shape: page parts, `claude-cost-per-session`,
  `codex-cost-per-session`, panels of the Claude and Codex groups, `claude-evolve-evolve-jump-mark`,
  `claude-judge-judge-jump-mark`. Reach: open `/stats/spend`.
- jump-tooltip, width 1280, default shape: the parts of `jump` plus `claude-evolve-tooltip`.
  Reach: open `/stats/spend` and hover Evolve's warning day.
- no-jump, width 1280, scenario `cost-per-session-calm` (to write: same groups, no warning):
  page parts, both cards, panels of the Claude and Codex groups. Reach: open `/stats/spend`.
- one-group, width 1280, default shape: page parts, both cards, panels of Claude judge,
  `claude-judge-judge-jump-mark`. Reach: open `/stats/spend` and pick Judge in Agent group.
- empty, width 1280, scenario `cost-per-session-empty` (to write: no spend records): page parts,
  `claude-cost-per-session`, `codex-cost-per-session`. Reach: open `/stats/spend`.
- phone, width 390, default shape: `header`, `group-filter`, `step-filter`, `split-by`,
  both headings, both cards, panels of the Claude and Codex groups, both jump marks,
  `claude-evolve-tooltip`. Reach: open `/stats/spend` and tap Evolve's warning day.
- place-on-page, width 1280, default shape: the parts of `jump` plus `claude-5h-card`,
  `claude-weekly-card` and `codex-weekly-card`. Reach: open `/stats/spend`.

## Out of Scope

- Average cost per implementation ticket. The Person ruled it out: since Dec 10 it equals the
  average per implementation session ($0.63 over 1,221 tickets and over 1,194 sessions; map, Dec
  2026).
- Design cost in the product. The report on it is a one-time answer.
- Warnings as a share of the weekly limit, and any change to the spike marks or budget enforcement.
- A project filter on the chart. The Spend page has none.

### Left out

- Extra: jump marks for days before this feature runs. The chart shows the older averages without
  marks.
- Extra: a text table of the chart in `gx server stats spend`; the JSON output carries the data.
- Rare case: a range that starts before Nov 20, 2026 shows "No sessions this day" for Claude on the
  earlier days, although sessions ran; those records have no session.
- Rare case: a warning held overnight, or while the server was off, still says "over the last 2
  days", counted from the day of the check.
- Rare case: a server that stops between sending a warning and saving it as sent sends it twice.
- Rare case: a damaged warnings file is logged and starts empty, so a current jump can warn again.
- Rare case: a group with sessions only outside the limit windows is not in the Agent group picker;
  its chart still shows under All.
- Rare case: a warning whose day has no sessions of its group after a later regrouping keeps the
  "jumped" date by the name, with no ring.

## Further Notes

- The rule is rule A of the jump rule replay without its $0.25 minimum rise. On Claude records of
  Nov 23 to Dec 27, 2026 it gives 8 warnings in 35 days without Chat, 1 of them false, and catches
  97 of 153 planted doublings (63%) by the next day (map ticket 03, Dec 27, 2026). The counts are a
  fit to the days the rule was chosen on.
- Known limits: the rule misses about 4 in 10 doublings by the next day, and an average per session
  does not show when the same work is split into more sessions. Codex has too few grouped sessions
  to warn at today's volume.
- Design cost report (map ticket 02, Dec 27, 2026): the mean per Design session fell from $2.77 (Nov
  28 to Dec 8) to $2.05 (Dec 20 to 26), but the cost per whole finished Design fell only from $34.90
  to $31.00, on 11 finished Designs in the last period. This answers the Initiative's deferred item
  on Design cost.

## Self-decided design questions

1. **What does a failed chart read show?** The Spend page's existing error state. Reason: decided by
   the main session; the chart is part of that read.
2. **What happens when an hourly check fails?** It is logged and retried the next hour. Reason:
   decided by the main session.
3. **Can a warning be lost in a rest or a restart?** It is stored before it is sent, and a held
   warning survives a restart. Reason: decided by the main session; it prevents data loss.
4. **Do warnings survive a rebuild of the spend data?** Yes, with the last-met days. Reason: decided
   by the main session.
5. **What happens with the "Cost jump" row off?** The warning is stored and marked. Reason: decided
   by the main session; the row controls notifications only.
6. **Which 2 days give the number by a group?** The 2 ending at the range's To date. Reason: decided
   by the main session.
7. **Where are warnings stored?** In their own state file. Reason: ADR 0056 calls the spend store a
   rebuildable cache.
8. **Where does the chart data come from?** The existing Spend read. Reason: one load, error and
   refresh state, and no new route or command.
9. **What range applies with only one of From and To?** The last 30 days. Reason: the page already
   treats a range as set only with both.
10. **What order do the groups take?** Jumped first, then by average over the whole range. Reason:
    this is what the approved mock's code does.
11. **What does the footnote say with several or no shaded days?** "Shaded days may be incomplete.",
    or nothing. Reason: the mock has one shaded day; this is its sentence in the plural.
12. **What do unavailable days look like?** Shaded, with "No spend data" in the tooltip. Reason: the
    jump rule ticket says the chart marks missing days; the words are the Spend page's.
13. **Where does the "Cost jump" row sit?** After "Budget and usage". Reason: both are about spend.
14. **How do the charts work with a keyboard?** One tab stop per chart, arrows between days. Reason:
    a stop for each day of each chart would be hundreds of stops.
15. **Does the Agent group picker gain groups that only the chart has?** No. Reason: it changes the
    existing picker, and each group already has its own chart under All.
16. **How is a held warning sent when a rest ended while the server was off?** On the next start or
    hourly check. Reason: the rest's end hook does not fire for it.
19. **When is a held warning sent after an early unlock?** At the rest's original end. Reason: gx
    keeps all notifications quiet until then, and the rest runner wakes at that time.
17. **Which new e2e flows?** One: "Spend page: average cost per session". Reason: the server round
    trip, the layout and the scroll to a card need a browser.
18. **Does the glossary get a term?** Yes, "Cost jump". Reason: documentation of the agreed feature.
