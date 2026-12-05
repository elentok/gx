// Package usageseed parses the `--judge-usage` values of gxfixture and writes
// them into the server's usage state files.
package usageseed

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/wire"
)

// Form is the shape of one value, for the help and error texts.
const Form = "<source>:<window>=<percent>[,reset=<duration>][,age=<duration>]"

const (
	claudeSample  = "claude-sample"
	codexSample   = "codex-sample"
	claudeReading = "claude-reading"
	codexReading  = "codex-reading"

	fiveHour = "5h"
	weekly   = "weekly"

	defaultAge = time.Minute
)

var defaultReset = map[string]time.Duration{fiveHour: 2 * time.Hour, weekly: 72 * time.Hour}

// Value is one parsed value.
type Value struct {
	source, window string
	percent        float64
	// reset runs forward from the write and age back from it.
	reset, age time.Duration
}

// Parse reads the values and refuses what cannot be written together.
func Parse(raw []string) ([]Value, error) {
	var out []Value
	seen := map[string]bool{}
	ages := map[string]time.Duration{}
	for _, s := range raw {
		v, err := parseValue(s)
		if err != nil {
			return nil, fmt.Errorf("judge usage %q: %w", s, err)
		}
		key := v.source + ":" + v.window
		if seen[key] {
			return nil, fmt.Errorf("judge usage: %s given twice", key)
		}
		seen[key] = true
		if v.source == claudeSample || v.source == codexSample {
			if age, ok := ages[v.source]; ok && age != v.age {
				return nil, fmt.Errorf("judge usage: %s has one observation time, but got the ages %s and %s", v.source, age, v.age)
			}
			ages[v.source] = v.age
		}
		out = append(out, v)
	}
	return out, nil
}

func parseValue(s string) (Value, error) {
	parts := strings.Split(s, ",")
	key, percent, hasPercent := strings.Cut(parts[0], "=")
	source, window, hasWindow := strings.Cut(key, ":")
	if !hasPercent || !hasWindow {
		return Value{}, errors.New("want " + Form)
	}
	switch source {
	case claudeSample, codexSample, claudeReading, codexReading:
	default:
		return Value{}, fmt.Errorf("unknown source %q; known: %s, %s, %s, %s", source, claudeSample, codexSample, claudeReading, codexReading)
	}
	reset, ok := defaultReset[window]
	if !ok {
		return Value{}, fmt.Errorf("unknown window %q; known: %s, %s", window, fiveHour, weekly)
	}
	v := Value{source: source, window: window, reset: reset, age: defaultAge}
	var err error
	// The negated range also refuses NaN.
	if v.percent, err = strconv.ParseFloat(percent, 64); err != nil || !(v.percent >= 0 && v.percent <= 100) {
		return Value{}, fmt.Errorf("percent %q is not a number from 0 to 100", percent)
	}
	for _, opt := range parts[1:] {
		name, text, _ := strings.Cut(opt, "=")
		var into *time.Duration
		switch name {
		case "reset":
			into = &v.reset
		case "age":
			into = &v.age
		default:
			return Value{}, fmt.Errorf("unknown option %q", opt)
		}
		if *into, err = time.ParseDuration(text); err != nil {
			return Value{}, err
		}
	}
	return v, nil
}

// Write replaces the state file of every source the values name, so a window
// left out of a named source is gone. The server reads the files at start only.
func Write(stateDir string, values []Value, now time.Time) error {
	bySource := map[string][]Value{}
	for _, v := range values {
		bySource[v.source] = append(bySource[v.source], v)
	}
	for source, vs := range bySource {
		var err error
		switch source {
		case claudeSample:
			err = limits.SeedUsageSample(stateDir, false, sample(vs, now, false))
		case codexSample:
			err = limits.SeedUsageSample(stateDir, true, sample(vs, now, true))
		case claudeReading:
			err = limits.SeedState(stateDir, report(vs, now))
		case codexReading:
			err = limits.SeedHistory(stateDir, history(vs, now))
		}
		if err != nil {
			return fmt.Errorf("write %s: %w", source, err)
		}
	}
	return nil
}

// sample is one record; a Codex one names its windows, as its rollout does.
func sample(vs []Value, now time.Time, named bool) nativerunner.UsageRecord {
	rec := nativerunner.UsageRecord{SeenAt: now.Add(-vs[0].age)}
	for _, v := range vs {
		w := &nativerunner.UsageWindow{UsedPercentage: v.percent, ResetsAt: now.Add(v.reset).Unix()}
		slot, name := &rec.FiveHour, "5-hour"
		if v.window == weekly {
			slot, name = &rec.SevenDay, "weekly"
		}
		if named {
			w.Name = name
		}
		*slot = w
	}
	return rec
}

func report(vs []Value, now time.Time) wire.LimitsReport {
	var r wire.LimitsReport
	for _, v := range vs {
		w := &wire.LimitWindow{UsedPercentage: v.percent, ResetsAt: now.Add(v.reset).Unix(), ReceivedAt: now.Add(-v.age).Unix()}
		if v.window == weekly {
			r.SevenDay = w
		} else {
			r.FiveHour = w
		}
	}
	return r
}

func history(vs []Value, now time.Time) map[string][]wire.LimitSample {
	out := map[string][]wire.LimitSample{}
	for _, v := range vs {
		id := wire.LimitIDCodex5h
		if v.window == weekly {
			id = wire.LimitIDCodexWeekly
		}
		out[id] = []wire.LimitSample{{LimitID: id, UsedPercentage: v.percent, ResetsAt: now.Add(v.reset).Unix(), ReceivedAt: now.Add(-v.age).Unix()}}
	}
	return out
}
