package serverapi

import (
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/elentok/gx/server/wire/statsdesigns"
)

// notAvailable stands for a value with no source, which must not read as 0.
const notAvailable = "not available"

// beforeChange names a Design with no gx version.
const beforeChange = "before the change"

// printDesigns prints the Design section; there is none when the range has no
// finished Design and no Design is left to compare with.
func printDesigns(w io.Writer, d statsdesigns.StatsDesigns, days int) error {
	if len(d.Rows) == 0 && d.BeforeChange.Designs == 0 {
		return nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "designs (%d days)\n", days)
	for _, r := range d.Rows {
		version := "gx " + r.GxVersion
		if r.BeforeChange {
			version = beforeChange
		}
		fmt.Fprintf(&b, "  %s:%s (%s)\n", r.Project, r.Map, version)
		writeDesignValues(&b, r.Values)
		if len(r.Writers) == 0 {
			fmt.Fprintf(&b, "    writers: %s\n", notAvailable)
		}
		for _, wr := range r.Writers {
			writeDesignWriter(&b, fmt.Sprintf("writer %d", wr.Writer), wr)
		}
	}
	if len(d.Rows) > 0 {
		b.WriteString("  medians\n")
		writeDesignValues(&b, d.Medians)
		writeDesignWriter(&b, "writer median", d.WriterMedians)
	}
	if base := d.BeforeChange; base.Designs > 0 {
		noun := "Designs"
		if base.Designs == 1 {
			noun = "Design"
		}
		fmt.Fprintf(&b, "  %s: medians of %d %s that ran writer subagents, any day\n", beforeChange, base.Designs, noun)
		writeDesignValues(&b, base.Medians)
		writeDesignWriter(&b, "writer median", base.WriterMedians)
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func writeDesignValues(b *strings.Builder, v statsdesigns.StatsDesignValues) {
	fmt.Fprintf(b, "    published tickets %s, per ticket: time %s, cost %s\n",
		count(v.PublishedTickets), seconds(v.SecondsPerTicket), dollars(v.CostPerTicket))
	for _, step := range []struct {
		name string
		s    statsdesigns.StatsDesignStep
	}{{"spec", v.Spec}, {"claim check", v.ClaimCheck}, {"review", v.Review}, {"ticket writing", v.TicketWriting}} {
		fmt.Fprintf(b, "    %s: time %s, cost %s, tokens %s\n",
			step.name, seconds(step.s.Seconds), dollars(step.s.Cost), count(step.s.Tokens))
	}
	f := v.Faults
	fmt.Fprintf(b, "    faults: failed writers %s, restarted writers %s, refused hand-ins %s, spec redrafts %s, review findings %s, scope findings %s, wrong claims %s\n",
		count(f.FailedWriters), count(f.RestartedWriters), count(f.RefusedHandIns), count(f.SpecRedrafts),
		count(f.ReviewFindings), count(f.ScopeFindings), count(f.WrongClaims))
	q := v.Quality
	fmt.Fprintf(b, "    quality: paused %s, deviations %s, overrun %s, fix tickets per ticket %s, build cost per ticket %s\n",
		share(q.PausedShare), share(q.DeviationShare), share(q.OverrunShare), count(q.FixesPerTicket), dollars(q.BuildCostPerTicket))
}

func writeDesignWriter(b *strings.Builder, label string, w statsdesigns.StatsDesignWriter) {
	fmt.Fprintf(b, "    %s: tickets %s, time %s, cost %s, peak context %s, tool calls %s\n",
		label, count(w.Tickets), seconds(w.Seconds), dollars(w.Cost), count(w.PeakContext), count(w.ToolCalls))
}

// available formats v, which may be absent.
func available(v *float64, format func(float64) string) string {
	if v == nil {
		return notAvailable
	}
	return format(*v)
}

// count keeps a median's half and never switches to an exponent.
func count(v *float64) string {
	return available(v, func(f float64) string { return strconv.FormatFloat(math.Round(f*100)/100, 'f', -1, 64) })
}

func seconds(v *float64) string {
	return available(v, func(f float64) string { return fmt.Sprintf("%.0fs", f) })
}

func dollars(v *float64) string {
	return available(v, func(f float64) string { return fmt.Sprintf("$%.2f", f) })
}

func share(v *float64) string {
	return available(v, func(f float64) string { return fmt.Sprintf("%.0f%%", f*100) })
}
