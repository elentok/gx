// Package finishrefusal words the finish guard's refusals of failed tests, and
// decides whether a follow-up names one.
package finishrefusal

import (
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/elentok/gx/check"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/candidates"
	"github.com/elentok/gx/tickets/schema"
)

const (
	maxListedTests = 5
	maxHintedAddrs = 10
)

// TooFew refuses a finish that gave got follow-up addresses where need are
// needed. failed are all the failed tests of the run, fresh the ones that need a
// follow-up.
func TooFew(label, epicDir string, failing check.Record, failed, fresh []string, need, got int) error {
	count := fmt.Sprintf("at least %d follow-up address(es), got %d", need, got)
	way := "pass --check-failures with " + count
	if need > 1 {
		way = "pass --known-failures <addr>: one or a few follow-ups that together name every failing test in their title or `## Problem` section, as for a base-red family or load-only failures; or pass --check-failures, one address per test: " + count
	}
	return fmt.Errorf("%s: the last `gx check` run failed %d test(s) (log: %s); %s%s", label, need, FailureLogs(failing, fresh), way, flakeHint(epicDir, failed))
}

// Uncovered refuses a finish whose follow-ups do not name the uncovered tests.
func Uncovered(label, epicDir string, failing check.Record, uncovered []string) error {
	names := strings.Join(uncovered[:min(len(uncovered), maxListedTests)], ", ")
	if more := len(uncovered) - maxListedTests; more > 0 {
		names += fmt.Sprintf(" and %d more", more)
	}
	return fmt.Errorf("%s: the given follow-ups do not name these failing tests in their title or Problem section (%d uncovered): %s; the check log lists every failure: %s%s", label, len(uncovered), names, FailureLogs(failing, uncovered), flakeHint(epicDir, uncovered))
}

// FailureLogs lists the logs of the failing kinds that hold one of failures: a
// test name, or the kind's own name when it recorded no test names.
func FailureLogs(r check.Record, failures []string) string {
	listed := func(n string) bool { return slices.Contains(failures, n) }
	var logs []string
	for _, k := range r.Kinds {
		if k.Status != check.StatusFail || k.Log == "" || slices.Contains(logs, k.Log) {
			continue
		}
		if slices.ContainsFunc(k.Failed, listed) || (len(k.Failed) == 0 && listed(k.Kind)) {
			logs = append(logs, k.Log)
		}
	}
	if len(logs) == 0 {
		return "(no log recorded)"
	}
	return strings.Join(logs, ", ")
}

var (
	vitestNameRe = regexp.MustCompile(`^(.+?\.test\.tsx?)\.(.+)$`)
	// Groups: the package, empty when the name has none, and the test without its
	// subtests. An import path holds dots and slashes, so a name must be split
	// here before anything cuts it at a "/".
	goBareNameRe = regexp.MustCompile(`^((?:Test|Fuzz|Example)[\pL\pN_]*)(?:/.*)?$`)
	goPkgNameRe  = regexp.MustCompile(`^(.+?)\.((?:Test|Fuzz|Example)[\pL\pN_]*)(?:/.*)?$`)
)

// NamesFailure returns the text by which a follow-up's title or Problem section
// names the failing test.
func NamesFailure(t tickets.Ticket, name string) (string, bool) {
	haystack := t.Title + "\n" + schema.Section(t.Body, "Problem")
	needles, contains := []string{name}, strings.Contains
	if m := vitestNameRe.FindStringSubmatch(name); m != nil {
		needles = append(needles, path.Base(m[1])+"."+m[2])
	} else if m := goBareNameRe.FindStringSubmatch(name); m != nil {
		needles, contains = append(needles, m[1]), containsGoName
	} else if m := goPkgNameRe.FindStringSubmatch(name); m != nil {
		pkg, test := m[1], m[2]
		needles, contains = append(needles, pkg+"."+test, path.Base(pkg)+"."+test), containsGoName
	}
	for _, n := range needles {
		if contains(haystack, n) {
			return n, true
		}
	}
	return "", false
}

// containsGoName reports whether haystack holds needle as a whole name, so that
// TestFooBar does not cover TestFoo, nor testserver.TestX cover server.TestX.
func containsGoName(haystack, needle string) bool {
	return regexp.MustCompile(`(?:^|[^\pL\pN_])` + regexp.QuoteMeta(needle) + `(?:$|[^\pL\pN_])`).MatchString(haystack)
}

type hit struct {
	line, last string
	more       int
}

// flakeHint names the open follow-ups that name a failed test (see
// NamesFailure), so an agent passes the address instead of re-diagnosing a
// failure that is already filed.
func flakeHint(epicDir string, failed []string) string {
	projectDir := filepath.Dir(epicDir)
	epic := tickets.LoadEpic(projectDir, tickets.FollowUpsEpic)
	made := candidates.MadeIn(projectDir)
	var hits []*hit
	byAddr := map[string]*hit{}
	add := func(addr, name, matched string) {
		if h := byAddr[addr]; h == nil {
			byAddr[addr] = &hit{last: name, line: fmt.Sprintf("\nknown flake: %s (%s) matched %q", addr, name, matched)}
			hits = append(hits, byAddr[addr])
		} else if h.last != name {
			h.last = name
			h.more++
		}
	}
	for _, name := range failed {
		for _, t := range epic.Tickets {
			if t.IsDone() || t.IsCancelled() {
				continue
			}
			if matched, ok := NamesFailure(t, name); ok {
				a := tickets.Address{Project: filepath.Base(projectDir), Epic: tickets.FollowUpsEpic, ID: t.Identifier}
				add(a.String(), name, matched)
			}
		}
		// A ready ticket has no Problem section: its promoted follow-up has.
		for _, m := range made {
			if matched, ok := NamesFailure(m.FollowUp, name); ok {
				add(m.Address.String(), name, matched)
			}
		}
	}
	if len(hits) == 0 {
		return ""
	}
	var b strings.Builder
	for _, h := range hits[:min(len(hits), maxHintedAddrs)] {
		b.WriteString(h.line)
		if h.more > 0 {
			fmt.Fprintf(&b, " and %d more test(s)", h.more)
		}
	}
	if more := len(hits) - maxHintedAddrs; more > 0 {
		fmt.Fprintf(&b, "\nand %d more follow-up(s) matched", more)
	}
	return b.String() + "\nrerun `gx check` once, then pass the address via --check-failures (or --known-failures for a family red on the base)"
}
