package serverapi

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/server/wire/statspage"
	"github.com/elentok/gx/server/wire/statsspend"
	"github.com/spf13/cobra"
)

// newServerStatsCmd shows the per-day stats the web UI's Stats page draws.
func newServerStatsCmd(d Deps) *cobra.Command {
	var jsonOut bool
	var days int
	var project string
	var includeDev bool
	cmd := &cobra.Command{
		Use:   "stats",
		Short: "show per-day throughput, cost and friction stats through the gx server",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, args []string) error {
			return cmdbase.ServerRead(d.Dial(), c.Context(), jsonOut, c.OutOrStdout(),
				func(ctx context.Context, cl *apiclient.Client) (statspage.Stats, error) {
					return cl.Reads.Stats(ctx, days, project, includeDev)
				},
				func(w io.Writer, s statspage.Stats) error { return printStats(w, s, includeDev) })
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit structured JSON instead of human-readable text")
	cmd.Flags().IntVar(&days, "range", 0, "days to cover: 14, 30 or 90 (default 14)")
	cmd.Flags().StringVar(&project, "project", "", "only this project (default: all projects)")
	cmd.Flags().BoolVar(&includeDev, "include-dev", false, "count dev web performance samples too")
	cmd.AddCommand(newServerStatsPinsCmd(d))
	cmd.AddCommand(newServerStatsSpendCmd(d))
	return cmd
}

// newServerStatsSpendCmd prints what the Spend page draws: the limit windows
// with their bars, coverage per day and limit samples.
func newServerStatsSpendCmd(d Deps) *cobra.Command {
	var jsonOut bool
	var group, split, stepKey string
	var steps []string
	var from, to string
	var bar apiclient.SessionsBar
	cmd := &cobra.Command{
		Use:   "spend",
		Short: "show the Spend page data: windows, bars, spike marks, coverage, limit samples and the sessions behind a bar",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, args []string) error {
			return cmdbase.ServerRead(d.Dial(), c.Context(), jsonOut, c.OutOrStdout(),
				func(ctx context.Context, cl *apiclient.Client) (statsspend.Spend, error) {
					return cl.Reads.StatsSpend(ctx, group, split, stepKey, steps, from, to, bar)
				},
				printStatsSpend)
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit structured JSON instead of human-readable text")
	cmd.Flags().StringVar(&group, "group", "", "only this exact group name (default: every group)")
	cmd.Flags().StringVar(&split, "split", "", "split bars and legend by: group (default) or step")
	cmd.Flags().StringVar(&stepKey, "step-key", "", "only this step key, such as merge, group:<name>, old-queue (default: every step)")
	cmd.Flags().StringArrayVar(&steps, "step", nil, "show a past window: <limit id>@<window start in unix seconds> (repeat for several limits)")
	cmd.Flags().StringVar(&from, "from", "", "first local day of a custom range, YYYY-MM-DD (use with --to)")
	cmd.Flags().StringVar(&to, "to", "", "last local day of a custom range, YYYY-MM-DD, inclusive")
	cmd.Flags().StringVar(&bar.Harness, "sessions-harness", "", "list the sessions behind one bar: the bar's harness, claude or codex (use with --sessions-limit and --sessions-at)")
	cmd.Flags().StringVar(&bar.Limit, "sessions-limit", "", "list the sessions behind one bar: the bar's limit id")
	cmd.Flags().StringVar(&bar.At, "sessions-at", "", "list the sessions behind one bar: the bar start in unix seconds")
	return cmd
}

func printStatsSpend(w io.Writer, s statsspend.Spend) error {
	if s.Error != "" {
		if _, err := fmt.Fprintln(w, s.Error); err != nil {
			return err
		}
	}
	for _, l := range s.Lines {
		if _, err := fmt.Fprintln(w, l); err != nil {
			return err
		}
	}
	for _, win := range s.Windows {
		if !win.Open {
			if _, err := fmt.Fprintf(w, "%s\t%s\tnot open\n", win.Harness, win.LimitID); err != nil {
				return err
			}
			continue
		}
		if _, err := fmt.Fprintf(w, "%s\t%s\t$%.2f\t%d bars\n", win.Harness, win.LimitID, win.Total, len(win.Bars)); err != nil {
			return err
		}
		for _, b := range win.Bars {
			if !b.Spike {
				continue
			}
			if _, err := fmt.Fprintf(w, "%s\t$%.2f\t$%.2f\n", b.At.Format(time.RFC3339), b.Dollars, win.UsualBar); err != nil {
				return err
			}
		}
	}
	return printSessions(w, s.Sessions)
}

func printSessions(w io.Writer, s *statsspend.Sessions) error {
	if s == nil {
		return nil
	}
	for _, row := range s.Rows {
		if _, err := fmt.Fprintf(w, "%s\t%s\t$%.2f\t%s\n", row.Name, row.Group, row.Dollars, row.Link); err != nil {
			return err
		}
		for _, st := range row.Steps {
			if _, err := fmt.Fprintf(w, "\t%s\t$%.2f\n", st.Label, st.Dollars); err != nil {
				return err
			}
		}
	}
	return nil
}

// newServerStatsPinsCmd lists the charts pinned on the web UI's Stats page.
// Pinning is web-only.
func newServerStatsPinsCmd(d Deps) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "pins",
		Short: "list the pinned Stats chart ids, in pin order",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, args []string) error {
			return cmdbase.ServerRead(d.Dial(), c.Context(), jsonOut, c.OutOrStdout(),
				func(ctx context.Context, cl *apiclient.Client) (ops.StatsPins, error) {
					return cl.Reads.StatsPins(ctx)
				},
				printStatsPins)
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit structured JSON instead of human-readable text")
	return cmd
}

func printStatsPins(w io.Writer, p ops.StatsPins) error {
	for _, id := range p.IDs {
		if _, err := fmt.Fprintln(w, id); err != nil {
			return err
		}
	}
	return nil
}

func printStats(w io.Writer, s statspage.Stats, includeDev bool) error {
	if _, err := fmt.Fprintln(w, "date\ttickets_merged\tepics_merged\tdesigns_completed"); err != nil {
		return err
	}
	for i, day := range s.Days {
		if _, err := fmt.Fprintf(w, "%s\t%d\t%d\t%d\n", day, s.Throughput.TicketsMerged[i], s.Throughput.EpicsMerged[i], s.Throughput.DesignsCompleted[i]); err != nil {
			return err
		}
	}
	l := s.Launch
	var err error
	if l.MedianMs == nil || l.ShareUnderTgt == nil {
		_, err = fmt.Fprintln(w, "launch: no data")
	} else {
		_, err = fmt.Fprintf(w, "launch median: %.1fs, %.0f%% under %ds (%d launches)\n",
			float64(*l.MedianMs)/1000, *l.ShareUnderTgt*100, l.TargetMs/1000, l.Count)
	}
	if err != nil {
		return err
	}
	if err := printWebPerformance(w, s, includeDev); err != nil {
		return err
	}
	return printDesigns(w, s.Designs, s.Range)
}

func printWebPerformance(w io.Writer, s statspage.Stats, includeDev bool) error {
	p := s.WebPerformance
	cards := append(append([]statspage.StatsWebPerfCard{}, p.HardLoads...), p.RouteChanges...)
	samples := p.BuildStrip != nil
	for _, c := range cards {
		samples = samples || c.Count > 0
	}
	if !samples {
		_, err := fmt.Fprintln(w, "web performance: no samples")
		return err
	}
	dev := "dev samples hidden"
	if includeDev {
		dev = "dev samples included"
	}
	if _, err := fmt.Fprintf(w, "web performance (%d days, %s)\n", len(s.Days), dev); err != nil {
		return err
	}
	for _, tab := range []struct {
		name  string
		cards []statspage.StatsWebPerfCard
	}{{"hard loads", p.HardLoads}, {"route changes", p.RouteChanges}} {
		for _, c := range tab.cards {
			if _, err := fmt.Fprintf(w, "  %s %s: p75 %s, count %d, %s\n",
				tab.name, c.Metric, num(c.P75), c.Count, orDash(c.Status)); err != nil {
				return err
			}
		}
	}
	if b := p.BuildStrip; b != nil {
		_, err := fmt.Fprintf(w, "  build %s (%s): lcp %s, inp %s, js %s\n",
			b.Current.BuildID, b.Current.WebVersion, pct(b.LCPChangePct), pct(b.INPChangePct), pct(b.JSChangePct))
		return err
	}
	return nil
}

func num(v *float64) string {
	if v == nil {
		return "-"
	}
	return strconv.FormatFloat(*v, 'g', 4, 64)
}

func pct(v *float64) string {
	if v == nil {
		return "-"
	}
	return fmt.Sprintf("%+.1f%%", *v)
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// newServerTipsCmd shows the tips the web UI's Tips page lists.
func newServerTipsCmd(d Deps) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "tips",
		Short: "show the tips for the server machine's OS",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, args []string) error {
			return cmdbase.ServerRead(d.Dial(), c.Context(), jsonOut, c.OutOrStdout(),
				func(ctx context.Context, cl *apiclient.Client) ([]wire.Tip, error) { return cl.Reads.Tips(ctx) },
				printTips)
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit structured JSON instead of human-readable text")
	return cmd
}

func printTips(w io.Writer, tips []wire.Tip) error {
	for _, t := range tips {
		if _, err := fmt.Fprintf(w, "%s\n%s\n", t.Title, t.Body); err != nil {
			return err
		}
		for _, f := range t.Folders {
			if _, err := fmt.Fprintf(w, "  %s\n", f); err != nil {
				return err
			}
		}
	}
	return nil
}
