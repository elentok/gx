// Package runlogview prints an epic's run log, filtered, for `gx tickets
// filter-run-log`, and says which events it hides by default.
package runlogview

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/runlog"
)

// IsSchedulerScan reports whether an event type is the every-pass scheduler
// scan, which `paused` and `filter-run-log` both hide by default.
func IsSchedulerScan(eventType string) bool {
	return eventType == string(events.SchedulerScan)
}

// Filter holds filter-run-log's flags. Its zero value shows every event but the
// scheduler scans.
type Filter struct {
	Ticket        string
	Events        []string
	ExcludeEvents []string
	Scans         bool
	Tail          int // 0 prints every match
}

// Print reads epicPath's run-log.jsonl (via runlog.ReadEvents, the same
// decoding the scheduler itself uses) and prints only the events matching
// filter as pretty-printed JSON blocks, in file order. The filters AND
// together. scheduler-scan events fire every pass and bury the real ones, so
// they show only with Scans or an explicit --event scheduler-scan. Tail applies
// last, so it counts matching events only. epicPath must already be a resolved
// epic directory (see ticketref.ResolveEpicArg) — a missing epic directory is
// an error, but a missing run-log.jsonl (an epic that hasn't started yet) is
// not: it prints a short message and returns nil so callers see exit 0.
func Print(epicPath string, filter Filter, w io.Writer) error {
	if filter.Tail < 0 {
		return fmt.Errorf("--tail must not be negative: %d", filter.Tail)
	}
	epicPath = filepath.Clean(epicPath)

	info, err := os.Stat(epicPath)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("epic not found: %s", epicPath)
	}

	scratchDir := filepath.Dir(epicPath)
	epicName := filepath.Base(epicPath)

	logged, ok, err := runlog.ReadEvents(scratchDir, epicName)
	if err != nil {
		return err
	}
	if !ok {
		fmt.Fprintf(w, "%s: no run-log.jsonl yet\n", epicPath)
		return nil
	}

	matched := slices.DeleteFunc(logged, func(ev runlog.Event) bool {
		switch {
		case filter.Ticket != "" && ev.Ticket != filter.Ticket,
			slices.Contains(filter.ExcludeEvents, ev.Type):
			return true
		case len(filter.Events) > 0:
			return !slices.Contains(filter.Events, ev.Type)
		default:
			return !filter.Scans && IsSchedulerScan(ev.Type)
		}
	})
	if filter.Tail > 0 && len(matched) > filter.Tail {
		matched = matched[len(matched)-filter.Tail:]
	}

	for _, ev := range matched {
		data, err := json.MarshalIndent(ev, "", "  ")
		if err != nil {
			return err
		}
		fmt.Fprintln(w, string(data))
	}
	return nil
}
