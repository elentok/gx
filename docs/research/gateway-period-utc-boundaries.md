# Are gateway spend periods UTC calendar periods?

Map ticket gx:spend-stats-gateway-period/01, claim C11.

## Verdict

Confirmed, with two small caveats. The Claude apps gateway docs say spend caps reset on UTC calendar boundaries. Calendar math in UTC from the reset instant gives each period's real start.

- Caveat 1: the docs name the weekly weekday (Monday) but not the weekly time of day. Read with the "calendar boundaries" wording and the errors page, it is 00:00 UTC.
- Caveat 2: no real `claude -p /usage` capture of a daily or weekly line exists in the repo. The check rests on the official doc, not on recorded output.

## Primary source

Source: https://code.claude.com/docs/en/claude-apps-gateway-spend-limits (section "How enforcement works"), fetched 2026-12-14.

- "Caps reset on UTC calendar boundaries: daily at 00:00 UTC, weekly on Monday, and monthly on the first."
- Older gateway servers (before v2.1.319) put the reset in the 429 message, for example `spend limit reached (daily; resets 2026-08-08 00:00 UTC)`. That is a reset at 00:00 UTC.
- The `retry-after` header holds the seconds until "that cap's period ends", so the reset instant is the period end.
- The no-cap line in `/usage` is headed "Spend (UTC)" (needs v2.1.319 or later), for example "$13.06 today · $80.76 this week · $272.06 this month".
- Same page: the `/usage` "Spend limit" bar shows "$271.40 / $500.00 spent this month" and "when it resets" (v2.1.251 or later, amounts from v2.1.284).
- The gateway adds the cost of each response to separate daily, weekly and monthly counters, so a period is a calendar bucket, not a rolling window.
- The public Spend Limits API page says monthly spend resets at 00:00 UTC on the first of each calendar month. Not checked in full for this note: it is a different product (the Anthropic API), so it only supports the pattern.

## Repo evidence

- `docs/specs/usage-non-subscription.md` ("Line forms", about line 115): the line forms come from Claude Code 2.1.334 code, "one of them was also seen in a real run". The real example is `Spend limit: $248.73 / $300.00 spent this month (83%) · resets Jan 1, 2027 at 2am (Asia/Jerusalem)`.
  - Asia/Jerusalem is UTC+2 in January, so 2am there is 00:00 UTC on Jan 1. This matches a monthly reset at 12am UTC on the 1st, printed in the machine's zone.
  - The spec does not say which line was the real one, so this is consistent with the doc, not a proof by itself.
- `server/limits/spendlimit/parse_test.go` (added in commit a8ad4d88c): fixtures use `12am (UTC)` and `(Asia/Jerusalem)` for the same instant. The reset text prints the zone of the machine or account, so the printed zone varies. The period boundary does not.
- `server/limits/spendlimit/parse.go` `parseReset`: this corrects the "known" note. It does not drop the zone. It loads the printed zone with `time.LoadLocation`, builds the time there and converts it to UTC (`t.UTC()`). So `ResetsAt` is the exact instant. An unknown zone gives a zero time.
- `docs/specs/usage-non-subscription.md` line 580: the text at 100% has never been seen in a real run. Not relevant to the zone, but it means few real captures exist.
- `docs/research/` has no earlier note with gateway output (searched `limits-and-spending-data-sources.md`, `fresh-limit-claude-usage.md`, `model-switch-unavailable-model.md`).

## Impact on the spec

- The spec's "Calendar math runs in UTC" rule (docs/specs/spend-stats-gateway-period.md, "Periods and previous periods") is correct. Keep it.
- Weekly: reset is Monday 00:00 UTC, so start = reset minus 7 days is exact. Daily: minus 1 day. Monthly: the same day-of-month one calendar month earlier, clamped. Since resets are on the 1st, the clamp never fires for real gateway resets (it matters only for odd test input).
- Watch out: the existing `periodStart` in `server/limits/spendlimit/stats.go` is called with `time.Unix(limit.ResetsAt, 0).In(time.Local)` (stats.go line 54). Its `AddDate` and `time.Date` run in the local zone. In a zone with daylight saving, a monthly start that crosses a clock change lands one hour off the real UTC boundary (for example 00:00 UTC resets at 02:00 or 03:00 Jerusalem time). The new code must run the calendar math on `reset.UTC()`, not on a local time. The spec's "month with a daylight-saving change in the local zone" fixture should test this.
- Display bars stay on the local clock (spec says so). Only the period start and end are UTC instants.

## Fallback

Not needed for the main rule. If a reset is ever found off a UTC midnight (an old or custom gateway), the spec can take the period start from the previous period's reset in the samples, which the real-period grouping already does for past periods.

## Claim list

- C11, gateway periods are UTC calendar periods: confirmed. Proof: Claude apps gateway spend limits doc, "Caps reset on UTC calendar boundaries: daily at 00:00 UTC, weekly on Monday, and monthly on the first". Commit: ff2ae8180 (branch research/gateway-period-utc-boundaries holds this note).
- C11a, weekly reset is Monday at 00:00 UTC: confirmed from the weekday in the doc, time of day by reading it as a calendar boundary (not stated in words). Same source.
- C11b, `parseReset` keeps the exact instant: confirmed from `server/limits/spendlimit/parse.go` (zone is loaded, then converted to UTC).
- C11c, existing `periodStart` caller uses `time.Local`: found in `server/limits/spendlimit/stats.go` line 54; the new code must use UTC.

## Probe commands

No command probe was run (no `claude -p /usage` run). Commands used to read local data, with `REPO` as the worktree:

```sh
REPO=/Users/david/dev/gx/spend-stats-gateway-period-design
rg -n -i "utc|zone|time\.Local|LoadLocation" $REPO/server/limits/spendlimit
rg -n -B2 -A4 "Jerusalem" $REPO/server/limits/spendlimit/parse_test.go
rg -n -B3 -A22 "func periodStart" $REPO/server/limits/spendlimit/stats.go
```
