// Package rantests answers which tests ran, from the fields of a brief index
// line.
package rantests

import (
	"maps"
	"slices"
)

// Names returns the names of the tests that ran. A playwright line's tests hold
// only the failures, so its durations name what ran.
func Names(tool string, tests []string, durations map[string]int64) []string {
	if tool == "playwright" {
		return slices.Collect(maps.Keys(durations))
	}
	return tests
}

// ListsAll reports whether the tool's lines name every test that ran.
func ListsAll(tool string) bool {
	switch tool {
	case "go-test", "vitest", "playwright":
		return true
	}
	return false
}
