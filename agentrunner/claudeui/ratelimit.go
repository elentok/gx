// Package claudeui reads Claude Code's own UI: its screen text and its
// transcript. It is runner-neutral, so any agentrunner adapter can use it.
package claudeui

import (
	"regexp"
	"strings"
	"time"
)

// rateLimitMessagePattern matches Claude Code's own "limit hit" messages
// (e.g. "You've hit your session limit · resets 10:10am (UTC)", "Claude usage
// limit reached", "5-hour limit reached ∙ resets 3pm") without tripping on
// incidental mentions like "Added a rate limit of 100 requests per minute",
// or on Claude Code's near-limit warnings ("Approaching usage limit · resets
// at 10pm", "You've used 90% of your session limit · resets 10:50pm"), which
// show while the agent can still work. This is distinct from a generic
// `blocked` agent status, which can also mean an ordinary permission prompt.
var rateLimitMessagePattern = regexp.MustCompile(`(?i)\bhit your (session|usage|weekly|[0-9]+-hour) limit|\b(session|usage|weekly|[0-9]+-hour) limit reached`)

const (
	resetClock = `[0-9]{1,2}(?::[0-9]{2})?\s*[ap]m(?:\s*\([^)]+\))?`
	resetDate  = `(?:jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)\s+[0-9]{1,2}`
)

// resetTimeTokenPattern extracts a matched rate-limit line's reset time, plus
// its zone suffix if it has one, e.g. "10:10am (UTC)" from "resets 10:10am
// (UTC)", "Dec 5 at 2pm" from "resets Dec 5 at 2pm", or "3pm" from "will reset
// at 3pm" or "continuing automatically at 3pm". The token is in the first
// group for a "resets" wording and in the second for an "automatically" one,
// which has never been seen with a date.
var resetTimeTokenPattern = regexp.MustCompile(`(?i)\b(?:resets?\s+(?:at\s+)?((?:` + resetDate + `\s+at\s+)?` + resetClock + `)|continu(?:e|ing) automatically\s+(?:at\s+)?(` + resetClock + `))`)

// resetZonePattern splits a reset token into its time and its optional
// "(Zone/Name)" suffix.
var resetZonePattern = regexp.MustCompile(`^(.*?)\s*\(([^)]+)\)$`)

// resetDatePattern splits a dated reset time into its date and clock time.
var resetDatePattern = regexp.MustCompile(`(?i)^(` + resetDate + `)\s+at\s+(.*)$`)

// DetectRateLimit reports whether text contains a Claude usage/session
// rate-limit hit and, if so, the reset-time token on that same line (empty
// if the line didn't include one). Only the hit line is searched, so other
// clock times in the pane (e.g. a status line's "done 6:49 PM") are never
// taken for the reset time.
func DetectRateLimit(text string) (token string, matched bool) {
	for _, line := range strings.Split(text, "\n") {
		loc := rateLimitMessagePattern.FindStringIndex(line)
		if loc == nil {
			continue
		}
		return ResetToken(line[loc[1]:]), true
	}
	return "", false
}

// ResetToken extracts the reset time from text already known to be a
// rate-limit message, "" if it names none.
func ResetToken(text string) string {
	if m := resetTimeTokenPattern.FindStringSubmatch(text); m != nil {
		return m[1] + m[2]
	}
	return ""
}

// SecondsUntilReset parses token (a clock time, e.g. "10:10am" or "3pm",
// optionally preceded by a date, e.g. "Dec 5 at 2pm", and followed by a zone,
// e.g. "3pm (America/New_York)") and returns the duration from now until that
// moment. A time without a date rolls to the next day if it has already passed
// today; a dated one never rolls. A token without a zone, or with one that
// doesn't load, is read in now's zone: Claude Code prints reset times in the
// machine's local time. ok is false if token is empty or unparseable, or names
// a date that is past or doesn't exist, so callers can fall back.
func SecondsUntilReset(token string, now time.Time) (d time.Duration, ok bool) {
	clock, loc := strings.TrimSpace(token), now.Location()
	if m := resetZonePattern.FindStringSubmatch(clock); m != nil {
		clock = m[1]
		if zone, err := time.LoadLocation(strings.TrimSpace(m[2])); err == nil {
			loc = zone
		}
	}
	date := ""
	if m := resetDatePattern.FindStringSubmatch(clock); m != nil {
		date, clock = m[1], m[2]
	}
	hour, minute, ok := parseClock(clock)
	if !ok {
		return 0, false
	}

	nowIn := now.In(loc)
	if date != "" {
		target, ok := nearestDate(date, hour, minute, nowIn)
		if !ok || !target.After(nowIn) {
			return 0, false
		}
		return target.Sub(nowIn), true
	}
	target := time.Date(nowIn.Year(), nowIn.Month(), nowIn.Day(), hour, minute, 0, 0, loc)
	if !target.After(nowIn) {
		target = target.AddDate(0, 0, 1)
	}
	return target.Sub(nowIn), true
}

func parseClock(clock string) (hour, minute int, ok bool) {
	normalized := strings.ToLower(strings.ReplaceAll(clock, " ", ""))
	for _, layout := range []string{"3:04pm", "3pm"} {
		if t, err := time.Parse(layout, normalized); err == nil {
			return t.Hour(), t.Minute(), true
		}
	}
	return 0, 0, false
}

// nearestDate places date (e.g. "Dec 5"), which names no year, in the year
// that puts it closest to now, in now's zone. ok is false if the date doesn't
// exist in that year. The year is picked before that check so that a "Feb 29"
// seen just after a non-leap February isn't held until the next leap year.
func nearestDate(date string, hour, minute int, now time.Time) (nearest time.Time, ok bool) {
	// With no year in the layout, time.Parse reads a leap year, so "Feb 29"
	// parses and "Feb 30" doesn't.
	day, err := time.Parse("Jan 2", strings.Join(strings.Fields(date), " "))
	if err != nil {
		return time.Time{}, false
	}
	for year := now.Year() - 1; year <= now.Year()+1; year++ {
		candidate := time.Date(year, day.Month(), day.Day(), hour, minute, 0, 0, now.Location())
		if nearest.IsZero() || candidate.Sub(now).Abs() < nearest.Sub(now).Abs() {
			nearest = candidate
		}
	}
	// time.Date moves a missing date to another day instead of failing.
	return nearest, nearest.Month() == day.Month()
}
