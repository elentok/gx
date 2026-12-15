//go:build !gxfixture

package serverctl

import "time"

// snapshotBuild is always nil (the real build) in a release build.
func snapshotBuild(func(string) string) func() string { return nil }

// fastSleep is always nil in a release build.
func fastSleep(func(string) string) func(time.Duration) { return nil }

// fastPollInterval is always zero (the default) in a release build.
func fastPollInterval(func(string) string) time.Duration { return 0 }

// spendClock is always nil (the real clock) in a release build.
func spendClock(func(string) string) (func() time.Time, error) { return nil, nil }

// schedulesLoad is always nil (the machine's load) in a release build.
func schedulesLoad(func(string) string) func() float64 { return nil }

// wrapLateFinishScan installs no hold in a release build.
func wrapLateFinishScan(func(string) string) func(func()) func() { return nil }
