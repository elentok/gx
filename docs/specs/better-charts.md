# Better charts on the Stats page

## Problem Statement

The Stats page is hard to read.

- Charts stretch with their card, so on desktop the bars are wide slabs.
- Colors mislead. In "Pause endings" a Web resume is a good result, but it is red, the same red as gx.
- Numbers use several formats, and some are far more exact than needed ("137,453" words).
- The charts that matter most to one person are spread down a long page.
- A rolling 7 days does not show how this week compares with last week.
- Days with no data are drawn as diagonal stripes, which look like a value.

## Solution

The Stats page keeps its metrics and gets a new look.

- Three columns on desktop, with 110px charts whose bars never stretch.
- Green, amber and red appear only where gx can say good or bad. Every other series is neutral.
- One compact number format (137.5K). The day popup shows exact numbers.
- A person can pin charts. Pinned charts sit in a "Pinned" section at the top, on every device.
- The default range is "2 weeks": last week and this week, Sunday to Saturday.
- A past day with no data is a short gray mark on the baseline.

The approved look is the stored mock (see **Mock states** at the end of Verification).

## User Stories

### Range

1. As a person reading stats, I want "2 weeks" to be the default range, so that I see last week next to this week.
2. As a person, I want the two weeks to run Sunday to Saturday, so that they match my calendar.
3. As a person, I want all 14 places to show every day of the week, so that the chart does not change width during the week.
4. As a person, I want the coming days of this week to be empty places with only a day label, so that I do not read them as zero or as missing data.
5. As a person, I want the range menu to offer "2 weeks", "30d" and "90d", so that I can still look further back.
6. As a person, I want 30d and 90d to stay rolling, so that long views work as before.
7. As a person with an old `?range=7` link, I want it to open the default view, so that the link does not break.
8. As a person, I want the page subtitle to read "last week and this week" on the default range, so that I know what I am looking at.
9. As a person, I want "/day" averages to count only days up to today, so that coming days do not lower them.
10. As a person, I want totals, medians and shares to cover only days up to today, so that the headline is true.
11. As a person, I want coming days not to mark a card as "partial", so that the badge still means missing data.
12. As a person reading Web performance on "2 weeks", I want each change compared with the same days two weeks earlier, so that I compare like with like.
13. As a person, I want that change to read "vs previous 2 weeks", so that the comparison is clear.
14. As a person, I want the weekly limit cards' "7-day average" and forecast to stay as they are, so that the range does not change the forecast.
15. As a CLI user, I want `gx server stats` to cover the same two weeks by default and accept 14, 30 and 90, so that the CLI and the page agree.

### Numbers

16. As a person, I want counts of 1,000 and above shown compact with at most one decimal ("137.5K", "1.5M"), so that I read them at a glance.
17. As a person, I want counts below 1,000 to stay whole and "/day" averages to keep at most one decimal ("4.3/day"), so that small numbers stay true.
18. As a person, I want no trailing zero ("1K", "0/day"), so that numbers stay short.
19. As a person, I want money to show cents below $1,000 and compact from $1,000 ("$812.45", "$1.2K"), so that spend is readable at both sizes.
20. As a person, I want the day popup to show exact numbers, including money with cents, so that I can get the exact value of one day.
21. As a person, I want durations, percentages, web performance values and quota points to keep their formats, so that units I know do not change.
22. As a person, I want the "Launch time" popup to show seconds with one decimal ("3.4s"), so that it matches the headline.

### Colors

23. As a person, I want green, amber and red only on series that are good or bad, so that a color always carries the same meaning.
24. As a person, I want "Pause endings" to show Web green, gx darker blue-green, TUI amber, CLI orange and Unknown gray, so that I see at once how pauses ended.
25. As a person, I want a "Launch time" day green when its median is at or under the target and red when over, with a legend, so that I spot slow days.
26. As a person, I want Breaks green, Break unlocks amber and Bedtime unlocks red, so that I see how well I rested.
27. As a person, I want finished follow-ups green and created follow-ups neutral, so that progress stands out.
28. As a person, I want every other series in a neutral color, so that nothing looks good or bad by accident.
29. As a person, I want each category on a card in a clearly different color, so that I can tell them apart.
30. As a person, I want a run event type to keep its color across ranges and filters, so that I can learn it.
31. As a person with low color vision, I want every chart with two or more series to keep a legend and every bar color to have at least 3:1 contrast on the card, so that color is not the only cue.

### Chart look

32. As a desktop reader, I want three cards per row, so that charts are not too wide.
33. As a phone reader, I want one card per row with no sideways scroll, so that I can read on an iPhone.
34. As a person with a middle-width window, I want two cards per row, so that cards do not get cramped.
35. As a person, I want charts 110px high whose bars take 70% of their day, at most 22px, so that bars never stretch.
36. As a person, I want a past day with no data to be a short gray mark on the baseline, so that it does not look like a value.
37. As a person on "2 weeks", I want a zero day to show a small "0", so that zero differs from no data.
38. As a person on "2 weeks", I want a light background behind this week as one block, so that I see where this week starts.
39. As a person on "2 weeks", I want the day of the month under every bar with today white and bold, so that I can find a day.
40. As a person on 30d, I want a date every 7 days and "Today" at the end, so that labels do not crowd.
41. As a person on 90d, I want a date every 30 days and "Today" at the end, so that labels do not crowd.
42. As a person, I want daily counts as bars, "Waiting for design" as a line and "Lines of code" as up and down bars, so that each chart fits its data.
43. As a person, I want a card with one series to have no legend, so that cards stay clean.
44. As a person, I want the day popup to keep its content and date format on hover and tap, so that I do not lose any detail.

### Pinning

45. As a person, I want a pin button in the top-right corner of every chart card, always visible, so that I can pin on desktop and phone.
46. As a person, I want the pin dim when off and bright when on, so that I see which charts are pinned.
47. As a person, I want a pinned chart to move to a "Pinned" section at the top, so that my important charts come first.
48. As a person, I want unpinning to put the chart back in its old place, so that the page stays familiar.
49. As a person, I want pinned charts in the order I pinned them, so that I control the order.
50. As a person, I want no "Pinned" section and no hint when nothing is pinned, so that the page stays clean.
51. As a person, I want a section whose charts are all pinned to hide its heading, so that no empty headings show.
52. As a person, I want "Launch" to keep its heading while "Median per step" is there, so that the list stays labelled.
53. As a person, I want "Web performance" and "Median per step" to have no pin button, so that only chart cards can be pinned.
54. As a person with a desktop and an iPhone, I want the server to store my pins, so that every device shows the same ones.
55. As a person with another device already open, I want it to show the new pins when it next loads or gets focus, so that it catches up without a manual step.
56. As a person, I want one set of pins for every project and range, so that I pin once.
57. As a person, I want a pinned chart to follow the chosen project and range, so that it behaves like any other chart.
58. As a person whose pin cannot be saved, I want the chart to go back to its earlier state and see an error message, so that I know it did not stick.
59. As a person, I want my pins to survive a server restart, so that I do not pin again.

## Implementation Decisions

### Range and stats window

- The server offers the ranges 14, 30 and 90 days. 14 is the default and replaces 7. The implementer picks the constant names.
- `range=7` on the stats read is refused like any other unknown range, with a message that names 14, 30 and 90. The web page turns an unknown range into the default before it asks, as it does today.
- The CLI stats command follows the server: its `--range` help names 14, 30 and 90 with default 14.
- The window of days is built in one place, from the range and the server's current local time. Every part of the stats payload takes that same window: throughput, friction, launch, cost, grilling, limit burn, mental health and web performance. No part computes its own first day or day count.
- For range 14 the window starts on the Sunday of the week before this one and ends today. So it holds 8 days (on a Sunday) to 14 days (on a Saturday). Weeks start on Sunday and days follow the server's local time.
- For 30 and 90 the window stays the last N days ending today.
- Because the window ends today, totals, medians, shares, "/day" averages and the "partial" rule cover only days up to today with no special case. A day with no data stays left out of an average where it is today.
- The weekly limit cards' "7-day average" and forecast do not change: the last 7 full days before today, whatever the range.

### Coming days in the payload

- The data series in the stats payload hold one entry per window day, and no entry for a coming day.
- The payload also names the coming days of this week (none for 30 and 90, and none on a Saturday). The implementer picks the field name.
- The server decides which days are coming. The browser never computes week boundaries from its own clock or time zone.
- The page draws 14 places on range 14: the data days, then the coming days.
- A page that repaints from its cached copy accepts a payload without the new field.
- The CLI stats table keeps listing data days only, ending today.

### Web performance comparison

- On range 14 the "previous" window is the same days shifted back 14 days. Example: for 22 November to 1 December it is 8 to 17 November.
- On 30 and 90 the previous window stays the N days before the current one.
- The metric cards read "vs previous 2 weeks" on range 14, and "vs previous 30d" or "vs previous 90d" as today.
- The section keeps its look and colors. Its trend chart draws the window days only, with no places for coming days. It has no pin button.

### Number format

- The Stats page uses one shared number formatter. The implementer picks where it lives. No Stats card formats a count or money any other way.
- Counts of 1,000 and above: compact, at most one decimal, no trailing zero ("1K", "137.5K", "1.5M").
- Counts below 1,000: whole. A "/day" average below 1,000 keeps at most one decimal ("4.3/day", "0/day").
- Money: two decimals below $1,000 ("$4.30", "$812.45"); compact from $1,000 ("$1.2K").
- The rule covers headlines, "/day" lines, composed headlines and small lines ("42 created · 37 finished", "+179.4K −31.2K", Breaks and unlocks) and the sample counts in Web performance.
- The day popup shows exact numbers with thousands separators ("137,453"), and money with cents ("$1,234.56"). This covers every popup row, including the Tokens and Spend rows and the folded pause reasons. Card totals get no exact view.
- Unchanged formats: durations, percentages, web performance values (ms, s, file sizes) and quota points (headline, "/day" line, pace line and popup).
- The "Launch time" popup shows seconds with one decimal and the unit ("3.4s").

### Colors

Chart colors are named color tokens in the theme. Stats series name a chart color, not a status tone, so a chart color no longer comes from a tone. The implementer picks the token names. Section headings, status chips, the web performance trend line and the burn cards' red "Runs out" text keep their colors.

| Name | Value |
| --- | --- |
| blue | `#6cb4ff` |
| purple | `#b48cff` |
| pink | `#f0a6ca` |
| cyan | `#7ad8d0` |
| light gray | `#c9d0da` |
| gray | `#6b7584` |
| green | `#55d996` |
| blue-green | `#2f9488` |
| amber | `#f2b845` |
| orange | `#e07b39` |
| red | `#ff7066` |
| sand | `#c4a484` |

| Card or series | Color |
| --- | --- |
| Tickets merged, Epics merged, Designs completed, Words read, Questions asked, Waiting for design | blue |
| Lines of code: Added / Removed | blue / purple |
| Follow-ups: Created / Finished | blue / green |
| Forked tickets: Code review / Verify / Other | pink / cyan / gray |
| Claude weekly and 5-hour burn | blue |
| Codex weekly and 5-hour burn | purple |
| Tokens and Spend: Queue / Design / Triage / One-off / Other | blue / purple / pink / cyan / gray |
| Tokens and Spend: Judge / a group the page does not know | sand / gray |
| Pauses: the top reasons in the server's order | blue, purple, pink, cyan, light gray |
| Pauses: "other" | gray |
| Run events | one fixed color per event type, see below |
| Pause endings: Web / gx / TUI / CLI / Unknown | green / blue-green / amber / orange / gray |
| Launch time: at or under target / over target | green / red |
| Breaks / Break unlocks / Bedtime unlocks | green / amber / red |

- Run events count six types today. Each has its own fixed color: `conflict-hit` blue, `ticket-started-over` purple, `manual-merge` pink, `recovery-escalated` cyan, `paused-rate-limit` light gray, `launch-failed` sand. The color depends on the type alone, never on which types are present in the range. Gray is only for a type the page does not know, as it is for "other" and "Unknown" on other cards.
- "Pause endings" lists and stacks its series in the order Web, gx, TUI, CLI, Unknown, with Web on the baseline.
- "Launch time" colors each day by its own median against the payload's target. The popup swatch uses the day's color. Its legend reads "At or under target" and "Over target".

### Chart components

All changes go into the shared stat card and day and line charts, which only the Stats page and the gallery use. Gallery examples follow the new props.

- Every series names a chart color. The day chart also takes a color per day, which wins over the series color on the bar and the popup swatch. The stat card also takes its own legend entries, for colors that do not stand for series.

- A chart is 110px high. Each day takes an equal slot. A bar takes 70% of its slot, at most 22px, and is centered. The drawing never scales x and y differently, so bars, points and text keep their shape at every card width. The implementer picks how the chart is drawn.
- Side-by-side and diverging charts follow the same width limit and look as the mock.
- Slots have no gap on range 14, so that the week background is one block, a 1px gap on 30 and no gap on 90.
- A card shows a legend only when it has two or more legend entries. This includes the two judged colors of "Launch time".
- "Waiting for design" stays a line with a point per day. A null day still breaks the line. It gets no day popup, as today.

### No data, zero and coming days

- A past day (or today) where every series is null is a gray mark on the baseline: 70% of the slot, at most 16px wide, 3px high.
- On range 14 only, a day where every series is zero shows a small "0" on the baseline. The line chart shows its point at zero instead.
- A coming day has its baseline and day label only: no bar, no point, no mark, no "0" and no popup.
- The hatched (striped) fill is removed, together with the unused "hatch" day style.
- Rebuilt and stamp-only cost days keep their lighter fill and get a 1px outline in the full series color, on each stacked segment. The outline meets 3:1 on the card, and the popup note still names the source.

### Week background and day labels

- Range 14: a light background (the theme's sidebar hover color) behind all seven places of this week, over the chart area, as one block. No line between the weeks.
- Range 14: the day of the month under every place. Today is white and bold.
- Range 30: a "Nov 2" style date every 7 days counted from the first day. Range 90: every 30 days. The last day reads "Today". A date that would collide with "Today" is left out.

### Page layout and kept content

- Each section is a grid with 1 column at the smallest width, 2 at `sm` and 3 from `lg`. The page keeps its maximum width.
- The range menu reads "2 weeks", "30d", "90d". The subtitle reads "last week and this week" on range 14 and "last N days" otherwise. The filter menus keep their look.
- The "Spend (est.)" card stays stacked by group with its legend, like "Tokens". The mock draws it with one series only because its data is a sample.
- Everything the mock's sample data leaves out stays: the "partial" badge, the small-line notes (for example "starts Oct 9", "Codex counts $0", "older days from ticket stamps (lighter)", "ignores the project filter"), card footers, popup extra rows and day notes.
- Where a later decision and the mock differ on behaviour, the decision wins. The mock wins on look.

### Pin storage and API

- The server stores one ordered list of pinned chart ids, for all projects, ranges and devices. It survives a restart. The implementer picks where it is kept.
- Pins have their own read route, separate from the stats payload, with a CLI verb that lists the pinned chart ids in pin order, one per line. It exits 0 and prints nothing when nothing is pinned. The pin write is web-only, behind the web login. The implementer picks the route and verb names.
- The read route is added to the server parity map (`routeVerbs`).
- Each chart card has a stable id that does not depend on its title or on the data. The implementer picks the ids. A stored id that matches no card is ignored.
- A write names one chart and pins or unpins it. A client never sends the whole list, so two open devices cannot overwrite each other's pins. Pinning adds the chart at the end. Pinning a pinned chart and unpinning an unpinned one change nothing.
- Both routes follow the repo's rules for server routes and the server API (ADR 0028), and for config keys if one is added. Under ADR 0028 a new route gets its CLI verb in the same change unless it is one of the web-only cases the ADR allows. The browser-only pin write is one of those cases. The pin read is not.
- Pins are not part of the ticket or epic schema, so no migration step is needed. This feature adds no pause kind.

### Pin controls and Pinned section

- Every chart card, including the four limit burn cards, has a button in its top-right corner with the Lucide pin icon: faint outline when off, filled blue when on. It is a toggle with a pressed state and an accessible name "Pin <title>" or "Unpin <title>".
- "Pinned" is the first section, above "Throughput", with a muted-tone heading and the same grid. It exists only when at least one chart is pinned.
- A pinned chart is drawn once, in "Pinned", in pin order. Unpinning returns it to its place in its section.
- A section with no card left hides its heading. "Launch" keeps its heading while "Median per step" is there.
- "Web performance" and "Median per step" have no pin button and never move.
- The page treats pins as page data: it shows the spinner until it knows both stats and pins, so cards do not jump; it repaints from the cached copy after a reload; and a failed first load shows the existing "Could not load stats" with Retry.
- Only the pins fetch turns on refetch on focus. The stats fetch does not.
- The page reads pins again when the window gets focus and when the app returns to the foreground. The existing page-data fetch with the app's connection already refetches on return to the foreground (and on server events and reconnects), so pins use it. No new visibility listener is added.
- When a card moves after a pin or unpin, keyboard focus stays on that card's pin button, and the page may scroll to it.
  The same holds when a failed save moves the card back. A failed save does not take focus from another control.
- A click moves the chart at once. If the save fails, the chart goes back to its earlier state and the web shows an error message.

## Testing Decisions

A good test here checks what a person or a caller sees: the payload's days and values, the rendered text, the colors and marks on screen, and where a card sits. It does not check helper functions or component internals.

Seams, highest first. All exist already.

1. **Stats build with a fixed clock (Go).** The stats read model takes the current time as input. This is where the window, the coming days, the previous web performance window and limit burn are tested, for a Sunday, a midweek day and a Saturday. Reason: week logic depends on the weekday, so it needs a fixed clock, which a browser run cannot give. Prior art: the existing stats, grilling, web performance and limit burn tests.
2. **Stats page with injected fetchers (vitest).** Number format, colors, legends, marks, labels, week background, pin movement, hidden headings and failed saves are tested by rendering the whole page with fixed payloads. Reason: it is the highest seam that needs no browser or server. Shared chart tests change only where chart behaviour changes (the hatch tests are replaced). Prior art: the Stats page, limit burn card and day chart tests.
3. **Server pin routes and the pin list verb (Go).** Order, repeat writes, restart persistence, and that two writes for different charts both stick. Reason: this is the contract between devices. Prior art: other server-state route tests.
4. **Real browser, by extending the existing Stats flow 184.** A pin round trip through the real server and a second page, and the column count and bar width, which need browser layout. No new Playwright flow. Reason: only a real browser and server show these.

Test data that runs on the real clock (fixtures and Go flow tests) must give the same result on every weekday. Days 0 to 7 ago are always inside the "2 weeks" window and days 14 or more ago are always outside it; assert nothing about days 8 to 13 on the default range.

Existing tests and flows that ask for range 7 move to the new default. Flow 206 opens the Stats page without a range. Flow 184 reads exact popup numbers and compact headlines with the new formats. The flow catalog is updated with every changed flow.

## Verification

Dates below depend on the day the checks run. "Coming days" are the days after today up to Saturday; on a Saturday there are none, and the coming-day checks then pass by having 14 data days.

Range on the page (stories 1 to 11)

- Surfaces: web Stats page at 1160px wide; `gx server stats`.
- Fixture scenario `stats-page` (new: seeded relative to today with data on every Stats card). Flow catalog: 206 (opens the Stats page without a range).
- Open `#/stats`. Expect: range menu shows "2 weeks" selected, with options "2 weeks", "30d", "90d"; subtitle "All projects · last week and this week".
- Every day chart has 14 places, labelled with days of the month, starting on a Sunday and ending on a Saturday. Today's label is white and bold. Places after today have a label only: no bar, mark, "0" or popup.
- "Tickets merged": the headline equals the sum of the popup values of the days up to today, and "/day" equals that sum divided by the number of those days. A card with data on every day up to today shows no "partial" badge.
- Choose "30d" then "90d": 30 and 90 places ending today, no coming days.
- Open `#/stats?range=7`: the page shows "2 weeks".

Web performance comparison (stories 12 to 14)

- Surfaces: web Stats page at 1160px; `gx server stats --json`.
- Scenario `web-performance`. Flow catalog: 184 (Web performance part).
- On "2 weeks", each metric card with a change reads "vs previous 2 weeks"; on "30d" it reads "vs previous 30d". The trend chart's first and last labels are the window's first day (a Sunday) and today.
- Scenario `limit-burn`: the weekly burn cards show the same "7-day average" line and forecast text on "2 weeks", "30d" and "90d".
- Scenario `web-performance`, with one metric whose samples exist only today and 21 days ago, with different values. On every weekday the previous window of range 14 holds the 21-day sample. `gx server stats --json` on range 14 gives the change between the two values, and the metric card shows the same change.

CLI range (stories 15 to 15)

- Surface: shell, scenario `stats-page` (new: seeded relative to today with data on every Stats card).
- `gx server stats` exits 0; the date column starts on a Sunday, ends today and has 8 to 14 rows.
- `gx server stats --json` prints `"range": 14`, and its day series have as many entries as `days`.
- `gx server stats --range 30` lists 30 days and `--range 90` lists 90.
- `gx server stats --range 7` exits non-zero with a message naming 14, 30 and 90.
- `gx server stats --help` shows the ranges 14, 30 or 90 with default 14.

Numbers (stories 16 to 22)

- Surfaces: web Stats page at 1160px (hover for popups) and 390px (tap).
- Scenario `stats-page`.
- "Words read": headline and "/day" line are compact ("137.5K" style); tap or hover a day with 1,000 or more words and the popup shows the full number with separators.
- A count below 1,000 ("Questions asked") is whole; its "/day" has at most one decimal. No card shows ".0K" or "0.0/day".
- "Spend (est.)": cents below $1,000, compact from $1,000; popup rows show cents.
- "Tokens": headline compact with at most one decimal; popup rows exact.
- Burn cards show quota points as whole numbers, not compact. "Pause endings" shows its percentage and duration as before.
- "Launch time": popup value is seconds with one decimal and "s".

Colors (stories 23 to 31)

- Surface: web Stats page at 1160px. Scenario `stats-page`.
- Read the computed colors of bars, points and legend swatches. blue `#6cb4ff`: Tickets merged, Epics merged, Designs completed, Words read, Questions asked, Waiting for design, Claude weekly and 5-hour burn. purple `#b48cff`: Codex weekly and 5-hour burn.
- Lines of code: Added blue, Removed purple `#b48cff`. Follow-ups: Created blue, Finished green `#55d996`. Forked tickets: Code review pink `#f0a6ca`, Verify cyan `#7ad8d0`, Other gray `#6b7584`.
- Tokens and Spend: Queue blue, Design purple, Triage pink, One-off cyan, Other gray.
- Pauses: the reasons in order blue, purple, pink, cyan, light gray `#c9d0da`; "other" gray. Run events: each type its own color from blue, purple, pink, cyan, light gray, sand.
- Pause endings: Web green, gx blue-green `#2f9488`, TUI amber `#f2b845`, CLI orange `#e07b39`, Unknown gray.
- Launch time: green at or under the target, red `#ff7066` over it. Breaks green, Break unlocks amber, Bedtime unlocks red.
- "Pause endings" legend order is Web, gx, TUI, CLI, Unknown.
- "Launch time" has green days at or under the target and red days over it, and the two-item legend.
- No green, amber or red bar appears on any card other than Follow-ups (green "Finished"), "Pause endings", "Launch time" and "Breaks and unlocks".
- "Run events": a type keeps the same color on "2 weeks", "30d" and "90d", and after a project filter change that changes which types are present.
- No known run event type is gray; the sixth color is sand `#c4a484`.
- Every card with two or more series has a legend.

Chart look (stories 32 to 44)

- Surface: web Stats page at 1160px, 800px and 390px. Scenario `stats-page`.
- Flow catalog: 184 (Stats) and 57 (Grilling section, phone).
- Columns: 3 at 1160px, 2 at 800px, 1 at 390px; no horizontal page overflow at 390px.
- Chart area is 110px high; no bar is wider than 22px at any of the three widths.
- A past day with no data shows a short gray mark; no striped fill exists anywhere on the page.
- A zero day shows "0" on "2 weeks" and not on "30d".
- "2 weeks": one unbroken light background behind this week's seven places; no line between weeks.
- "30d": dates every 7 days and "Today"; "90d": dates every 30 days and "Today"; no labels overlap at 390px.
- "Waiting for design" is a line, "Lines of code" goes up and down from a zero line.
- Single-series cards have no legend.
- "Tokens" and "Spend (est.)": a rebuilt or stamp-only day has a lighter fill with a 1px outline in the full series color; a live day has a full fill and no outline.
- Hover (1160px) and tap (390px) open the day popup with the same rows, notes and date format as before.

Pinning (stories 45 to 59)

- Surfaces: web Stats page at 1160px and 390px, two browser pages on one server. Scenario `stats-page`.
- Flow catalog: 184 (extended with the pin round trip).
- With no pins: no "Pinned" heading or hint; the page starts at "Throughput". Every chart card has a visible pin button; "Web performance" and "Median per step" have none.
- Pin "Tickets merged" then "Pause endings": both move to "Pinned" in that order, leave their sections, and show bright pins.
- Change project and range: the pinned cards stay and follow the filter.
- A second page shows the same pins after a load, and shows a later change after it gets focus.
- Reload the page: the pins are still there.
- The pin list verb exits 0 and prints the pinned ids in pin order; with no pins it exits 0 and prints nothing.
- Restart the fixture server from the web (the restart control set so the server comes back up): the page and the pin list verb still show the same pins in the same order.
- With the keyboard, focus a pin button and press Enter: the card moves and focus is on the pin button of the moved card. The same holds for unpin.
- Unpin: the card returns to its old place. Pin "Breaks and unlocks": the "Mental health" heading hides. Pin "Launch time": the "Launch" heading and "Median per step" stay.
- Make the pin write fail in the browser (playwright-cli request mocking), then click a pin: the card returns to its earlier state and an error message shows.

New flows and scenarios to write (these become implementation tickets):

- A fixture scenario `stats-page`, seeded relative to today, with data on every Stats card. It has: merged tickets, epics, designs, lines, follow-ups, forks and waiting maps; tokens and spend in several groups with a day total of $1,000 or more over the range; limit burn history for both harnesses, with one history starting a few days ago so that past no-data days exist; grilling counts above 1,000 words; pauses with several reasons and every pause ending source; every run event type; launches both under and over the target; Breaks and both unlock kinds; at least one rebuilt or stamp-only cost day, and at least one zero day. It has two projects with different run event types, and it supports a real server restart from the web. Data for the default range sits in days 0 to 7 ago.
- Flow 184 extended with the pin round trip, the second page and the layout checks.
- Flow 206 and flow 184's CLI calls moved off range 7.

**Mock states**

- `$(gx tickets root)/gx/better-charts/mocks/06-stats-page-mock.html` · `desktop-pinned` · 1160px · scenario `stats-page`, after pinning "Tickets merged" then "Pause endings" · parts: header, filters, heading-pinned, tickets-merged, pause-endings, heading-throughput, epics-merged, designs-completed, lines-of-code, follow-ups, forked-tickets, waiting-for-design, heading-cost, claude-weekly-burn, codex-weekly-burn, claude-5-hour-burn, codex-5-hour-burn, tokens, spend-est, heading-grilling, words-read, questions-asked, heading-friction, pauses, run-events, heading-launch, launch-time, median-per-step, heading-mental, breaks-and-unlocks
- `$(gx tickets root)/gx/better-charts/mocks/06-stats-page-mock.html` · `desktop-no-pins` · 1160px · scenario `stats-page`, no pins · parts: header, filters, heading-throughput, tickets-merged, epics-merged, designs-completed, lines-of-code, follow-ups, forked-tickets, waiting-for-design, heading-cost, claude-weekly-burn, codex-weekly-burn, claude-5-hour-burn, codex-5-hour-burn, tokens, spend-est, heading-grilling, words-read, questions-asked, heading-friction, pauses, run-events, pause-endings, heading-launch, launch-time, median-per-step, heading-mental, breaks-and-unlocks
- `$(gx tickets root)/gx/better-charts/mocks/06-stats-page-mock.html` · `desktop-30d-90d` · 1160px · scenario `stats-page`, no pins; `tickets-merged-30d` is the "Tickets merged" card on "30d" and `tickets-merged-90d` the same card on "90d" · parts: header, filters, heading-throughput, tickets-merged-30d, tickets-merged-90d
- `$(gx tickets root)/gx/better-charts/mocks/06-stats-page-mock.html` · `phone-pinned` · 390px · scenario `stats-page`, after pinning "Tickets merged" then "Pause endings" · parts: header, filters, heading-pinned, tickets-merged, pause-endings, heading-throughput, epics-merged, designs-completed, lines-of-code, follow-ups, forked-tickets, waiting-for-design, heading-cost, claude-weekly-burn, codex-weekly-burn, claude-5-hour-burn, codex-5-hour-burn, tokens, spend-est, heading-grilling, words-read, questions-asked, heading-friction, pauses, run-events, heading-launch, launch-time, median-per-step, heading-mental, breaks-and-unlocks
- `$(gx tickets root)/gx/better-charts/mocks/06-stats-page-mock.html` · `phone-no-pins` · 390px · scenario `stats-page`, no pins · parts: header, filters, heading-throughput, tickets-merged, epics-merged, designs-completed, lines-of-code, follow-ups, forked-tickets, waiting-for-design, heading-cost, claude-weekly-burn, codex-weekly-burn, claude-5-hour-burn, codex-5-hour-burn, tokens, spend-est, heading-grilling, words-read, questions-asked, heading-friction, pauses, run-events, pause-endings, heading-launch, launch-time, median-per-step, heading-mental, breaks-and-unlocks
- `$(gx tickets root)/gx/better-charts/mocks/06-stats-page-mock.html` · `phone-30d-90d` · 390px · scenario `stats-page`, no pins; `tickets-merged-30d` is the "Tickets merged" card on "30d" and `tickets-merged-90d` the same card on "90d" · parts: header, filters, heading-throughput, tickets-merged-30d, tickets-merged-90d

Differences from the mock that are intended: data, run event names, launch step names and the "30d" and "90d" card titles are samples; the filter menus keep their current look; the day popup keeps its content and date format; "Spend (est.)" is stacked by group with a legend; existing badges, notes and footers stay; the page title keeps the shared page header size (the mock draws it larger); "Web performance" is not drawn in the mock; neither is the "Design" section, between "Launch" and "Mental health". It stays: with no Design data in the range it keeps its heading and the line "No Design data in this range" (the section is not hidden when empty).

## Out of Scope

- New metrics or new charts.
- Changes to how the server counts stats, other than the range change.
- Reordering pinned charts, and pins per project or per range.
- Pinning "Web performance" or "Median per step".
- A new look for the filter menus, the day popup or "Web performance".
- Aligning 30d and 90d to calendar weeks or months.
- An exact view of card totals.
- A Stats view in the TUI.

## Further Notes

- The chart types and the color and no-data rules follow the research ticket of the map: bars on a zero baseline, lines for levels, no dual axis, color never the only cue.
- "Pinned chart" is a glossary term. It is unrelated to a "pinned" Harness.
