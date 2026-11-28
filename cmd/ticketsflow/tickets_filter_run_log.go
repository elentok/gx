package ticketsflow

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

// isSchedulerScan reports whether an event type is the every-pass scheduler
// scan, which `paused` and `filter-run-log` both hide by default.
func isSchedulerScan(eventType string) bool {
	return eventType == string(events.SchedulerScan)
}

// runLogFilter holds filter-run-log's flags. Its zero value shows every event
// but the scheduler scans.
type runLogFilter struct {
	ticket        string
	events        []string
	excludeEvents []string
	scans         bool
	tail          int // 0 prints every match
}

// runTicketsFilterRunLog reads epicPath's run-log.jsonl (via
// runlog.ReadEvents, the same decoding the scheduler itself uses) and
// prints only the events matching filter as pretty-printed JSON blocks, in
// file order. The filters AND together. scheduler-scan events fire every pass
// and bury the real ones, so they show only with scans or an explicit --event
// scheduler-scan. tail applies last, so it counts matching events only.
// epicPath must already be a resolved epic directory (see
// ticketref.ResolveEpicArg) — a missing epic directory is an error, but a
// missing run-log.jsonl (an epic that hasn't started yet) is not: it prints a
// short message and returns nil so callers see exit 0.
func runTicketsFilterRunLog(epicPath string, filter runLogFilter, w io.Writer) error {
	if filter.tail < 0 {
		return fmt.Errorf("--tail must not be negative: %d", filter.tail)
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
		case filter.ticket != "" && ev.Ticket != filter.ticket,
			slices.Contains(filter.excludeEvents, ev.Type):
			return true
		case len(filter.events) > 0:
			return !slices.Contains(filter.events, ev.Type)
		default:
			return !filter.scans && isSchedulerScan(ev.Type)
		}
	})
	if filter.tail > 0 && len(matched) > filter.tail {
		matched = matched[len(matched)-filter.tail:]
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
