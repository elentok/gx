//go:build gxfixture

package serverctl

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// spendClock pins the usage summary's spend windows to noon on the GX_SPEND_NOW
// day, so a state that only shows on some weekdays can be checked on any day. It
// returns nil (the real clock) when the variable is unset.
func spendClock(getenv func(string) string) (func() time.Time, error) {
	v := getenv("GX_SPEND_NOW")
	if v == "" {
		return nil, nil
	}
	day, err := time.ParseInLocation(time.DateOnly, v, time.Local)
	if err != nil {
		return nil, fmt.Errorf("GX_SPEND_NOW: %w", err)
	}
	noon := day.Add(12 * time.Hour)
	return func() time.Time { return noon }, nil
}

// snapshotBuild reads the web build the snapshot reports from the file named by
// GX_SNAPSHOT_BUILD_FILE, so a flow can fake a new version with one binary. A
// missing or empty file reads as "", the real build. It returns nil when the
// variable is unset.
func snapshotBuild(getenv func(string) string) func() string {
	path := getenv("GX_SNAPSHOT_BUILD_FILE")
	if path == "" {
		return nil
	}
	return func() string {
		data, err := os.ReadFile(path)
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(data))
	}
}

// schedulesLoad reads the scheduler's 1-minute load from the file named by
// GX_SCHEDULES_LOAD_FILE, so a flow can hold the load high or lower it. A
// missing or unreadable file reads as 0 (idle). It returns nil when the variable
// is unset.
func schedulesLoad(getenv func(string) string) func() float64 {
	path := getenv("GX_SCHEDULES_LOAD_FILE")
	if path == "" {
		return nil
	}
	return func() float64 {
		data, err := os.ReadFile(path)
		if err != nil {
			return 0
		}
		v, _ := strconv.ParseFloat(strings.TrimSpace(string(data)), 64)
		return v
	}
}

// fastSleep caps each ralphloop pacing wait (finish debounce, poll backoffs) so
// a scenario that only needs the loop to turn over does not sit through them.
func fastSleep(getenv func(string) string) func(time.Duration) {
	if getenv("GX_FAST_PACING") != "1" {
		return nil
	}
	return func(d time.Duration) { time.Sleep(min(d, fastPacing)) }
}

// fastPollInterval shortens the index and claim poll. A pause verb such as
// resume does not kick the scheduler, so the next rescan would otherwise be the
// 15 s backstop of a live store watch.
func fastPollInterval(getenv func(string) string) time.Duration {
	if getenv("GX_FAST_PACING") != "1" {
		return 0
	}
	return fastPacing
}

const fastPacing = 100 * time.Millisecond

// wrapLateFinishScan holds the late-finish rescan while the file named by
// GX_HOLD_LATE_FINISH_SCAN exists, so a flow can send its answer before the
// scan adopts. It returns nil (no hold) when the variable is unset.
func wrapLateFinishScan(getenv func(string) string) func(func()) func() {
	hold := getenv("GX_HOLD_LATE_FINISH_SCAN")
	if hold == "" {
		return nil
	}
	return func(scan func()) func() {
		return func() {
			if _, err := os.Stat(hold); err == nil {
				return
			}
			scan()
		}
	}
}
