// Package spendlimit reads the Spend limit from the `result` text of
// `claude -p /usage`. It imports only the standard library and
// server/wire/spendlimit: server/limits imports it, never the other way round.
package spendlimit

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	wire "github.com/elentok/gx/server/wire/spendlimit"
)

// Limit is one Spend limit reading.
type Limit struct {
	Used, Limit float64
	// Symbol is stored so that Symbol + amount prints right: a 3-letter
	// code keeps its trailing space ("CHF ").
	Symbol  string
	Percent int
	// Period is "", "daily", "weekly" or "monthly".
	Period wire.SpendPeriod
	// ResetsAt is zero when the line has no reset or it is unreadable.
	ResetsAt time.Time
}

const (
	symbolRE = `(R\$|CA\$|A\$|NZ\$|S\$|[A-Z]{3} |\$|€|£|¥)`
	amountRE = `([0-9][0-9,]*(?:\.[0-9]+)?)`
)

var (
	limitLine = regexp.MustCompile(`^Spend limit: ` + symbolRE + amountRE + ` / ` + symbolRE + amountRE +
		` spent(?: (today|this week|this month))? \(([0-9]+)%\)(?: · resets (.+))?$`)
	resetTime = regexp.MustCompile(`^([A-Za-z]{3}) ([0-9]{1,2})(?:, ([0-9]{4}))? at ([0-9]{1,2})(?::([0-9]{2}))?(am|pm) \(([^)]+)\)$`)

	periods = map[string]wire.SpendPeriod{"today": wire.SpendPeriodDaily, "this week": wire.SpendPeriodWeekly, "this month": wire.SpendPeriodMonthly}
)

// Parse reads the Spend limit from a `/usage` result. A limit line gives a
// Limit. A `Spend (UTC):` line (no limit set) gives nil, nil. Anything else is
// a failed reading.
func Parse(result string, now time.Time) (*Limit, error) {
	var sawLimit, sawNoLimit bool
	for line := range strings.SplitSeq(result, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "Spend limit:"):
			sawLimit = true
			if m := limitLine.FindStringSubmatch(line); m != nil {
				return fromMatch(m, now)
			}
		case strings.HasPrefix(line, "Spend (UTC):"):
			sawNoLimit = true
		}
	}
	switch {
	case sawLimit:
		return nil, errors.New("spend limit line has no readable amounts")
	case sawNoLimit:
		return nil, nil
	}
	return nil, errors.New("no spend line in usage text")
}

func fromMatch(m []string, now time.Time) (*Limit, error) {
	if m[1] != m[3] {
		return nil, fmt.Errorf("spend limit symbols differ: %q and %q", m[1], m[3])
	}
	used, err := amount(m[2])
	if err != nil {
		return nil, err
	}
	limit, err := amount(m[4])
	if err != nil {
		return nil, err
	}
	pct, err := strconv.Atoi(m[6])
	if err != nil {
		return nil, fmt.Errorf("spend limit percent: %w", err)
	}
	l := &Limit{Used: used, Limit: limit, Symbol: m[1], Percent: pct, Period: periods[m[5]]}
	if m[7] != "" {
		l.ResetsAt = parseReset(m[7], now)
	}
	return l, nil
}

func amount(s string) (float64, error) {
	v, err := strconv.ParseFloat(strings.ReplaceAll(s, ",", ""), 64)
	if err != nil || math.IsInf(v, 0) || math.IsNaN(v) {
		return 0, fmt.Errorf("spend limit amount %q", s)
	}
	return v, nil
}

// parseReset returns the zero time when the text is not a readable reset.
func parseReset(s string, now time.Time) time.Time {
	m := resetTime.FindStringSubmatch(s)
	if m == nil {
		return time.Time{}
	}
	mon, err := time.Parse("Jan", m[1])
	if err != nil {
		return time.Time{}
	}
	day, _ := strconv.Atoi(m[2])
	hour, _ := strconv.Atoi(m[4])
	minute := 0
	if m[5] != "" {
		minute, _ = strconv.Atoi(m[5])
	}
	if hour < 1 || hour > 12 || minute > 59 {
		return time.Time{}
	}
	hour %= 12
	if m[6] == "pm" {
		hour += 12
	}
	loc, err := time.LoadLocation(m[7])
	if err != nil {
		return time.Time{}
	}
	at := func(year int) time.Time {
		t := time.Date(year, mon.Month(), day, hour, minute, 0, 0, loc)
		if t.Month() != mon.Month() || t.Day() != day {
			return time.Time{}
		}
		return t.UTC()
	}
	if m[3] != "" {
		year, _ := strconv.Atoi(m[3])
		return at(year)
	}
	// No year: the nearest of last, this and next year to now.
	var best time.Time
	for _, y := range []int{now.Year() - 1, now.Year(), now.Year() + 1} {
		t := at(y)
		if t.IsZero() {
			continue
		}
		if best.IsZero() || absDur(t.Sub(now)) < absDur(best.Sub(now)) {
			best = t
		}
	}
	return best
}

func absDur(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}
