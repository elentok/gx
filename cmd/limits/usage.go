package limits

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/dustin/go-humanize"
	"github.com/spf13/cobra"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/spendlimit"
)

// NewUsage builds `gx usage`.
func NewUsage(d Deps) *cobra.Command {
	cmd := &cobra.Command{Use: "usage", Short: "usage gate", Args: cobra.NoArgs}
	var jsonOut bool
	override := &cobra.Command{
		Use:       "override [claude|codex]",
		Short:     "let new claims of a harness start until its gating usage window resets (asks the server; default harness when none named)",
		Args:      cobra.MatchAll(cobra.MaximumNArgs(1), cobra.OnlyValidArgs),
		ValidArgs: []string{"claude", "codex"},
		RunE: func(c *cobra.Command, args []string) error {
			harness := ""
			if len(args) > 0 {
				harness = args[0]
			}
			return runUsageOverride(d.Dial(), c, harness, jsonOut)
		},
	}
	override.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	cmd.AddCommand(override)

	var summaryJSON bool
	summary := &cobra.Command{
		Use:   "summary",
		Short: "show the usage mode, the Claude limit windows and the spend totals (asks the server)",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return cmdbase.ServerRead(d.Dial(), c.Context(), summaryJSON, c.OutOrStdout(),
				func(ctx context.Context, cl *apiclient.Client) (wire.UsageSummary, error) {
					return cl.Reads.UsageSummary(ctx)
				},
				printUsageSummary)
		},
	}
	summary.Flags().BoolVar(&summaryJSON, "json", false, "emit structured JSON instead of human-readable text")
	cmd.AddCommand(summary)

	var refreshJSON bool
	refresh := &cobra.Command{
		Use:   "refresh",
		Short: "read the Claude and Codex limit windows now and wait for the result (asks the server; exit 1 when no provider succeeded)",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return runUsageRefresh(d.Dial(), c, refreshJSON)
		},
	}
	refresh.Flags().BoolVar(&refreshJSON, "json", false, "emit the structured result (or refusal) as JSON")
	cmd.AddCommand(refresh)
	return cmd
}

func printUsageSummary(w io.Writer, u wire.UsageSummary) error {
	fmt.Fprintf(w, "mode: %s\n", u.Mode)
	for _, row := range []struct {
		name string
		win  *wire.UsageLimitWindow
	}{{"five_hour", u.Limits.FiveHour}, {"seven_day", u.Limits.SevenDay}} {
		if row.win != nil {
			fmt.Fprintf(w, "%s: %.0f%% used, resets at %d\n", row.name, row.win.UsedPercentage, row.win.ResetsAt)
		}
	}
	if u.SpendLimit != nil {
		fmt.Fprintf(w, "spend_limit: %s\n", spendLimitText(*u.SpendLimit))
	}
	if u.Codex != nil {
		for _, row := range []struct {
			name string
			win  *wire.UsageLimitWindow
		}{{"codex_five_hour", u.Codex.FiveHour}, {"codex_seven_day", u.Codex.SevenDay}} {
			if row.win != nil {
				fmt.Fprintf(w, "%s: %.0f%% used, resets at %d\n", row.name, row.win.UsedPercentage, row.win.ResetsAt)
			}
		}
	}
	s := u.Spend
	since := func(short bool) string {
		if short {
			return " (since " + s.FirstDay + ")"
		}
		return ""
	}
	fmt.Fprintf(w, "today: $%.2f\nsince sunday: $%.2f%s\nsince the 1st: $%.2f%s\n",
		s.Today, s.SinceSunday, since(s.SinceSundayShort), s.SinceFirst, since(s.SinceFirstShort))
	return nil
}

// runUsageRefresh exits 1 when no provider succeeded, in both output forms.
func runUsageRefresh(dial func() (*apiclient.Client, error), c *cobra.Command, jsonOut bool) error {
	var got wire.UsageRefreshResult
	err := runServerWrite(c.Context(), dial, c.OutOrStdout(), jsonOut,
		func(ctx context.Context, cl *apiclient.Client) (wire.UsageRefreshResult, error) {
			var err error
			got, err = cl.Admin.UsageRefresh(ctx)
			return got, err
		},
		printUsageRefresh)
	if err == nil && got.Claude.State != wire.UsageRefreshStateOK && got.Codex.State != wire.UsageRefreshStateOK {
		return &cmdbase.ExitError{Code: 1}
	}
	return err
}

func printUsageRefresh(w io.Writer, r wire.UsageRefreshResult) error {
	for _, p := range []struct {
		name string
		got  wire.UsageRefreshProvider
	}{{"claude", r.Claude}, {"codex", r.Codex}} {
		if _, err := fmt.Fprintf(w, "%s: %s\n", p.name, refreshLine(p.got)); err != nil {
			return err
		}
	}
	return nil
}

// spendLimitText prints the stored percent as is, never one computed from the amounts.
func spendLimitText(s spendlimit.SpendLimit) string {
	amount := func(v float64) string { return s.Symbol + humanize.FormatFloat("#,###.##", v) }
	out := fmt.Sprintf("%s of %s (%d%%)", amount(s.Used), amount(s.Limit), s.Percent)
	if s.ResetsAt != 0 {
		out += fmt.Sprintf(", resets at %d", s.ResetsAt)
	}
	return out
}

// refreshLine is a provider's windows, or its state when it was not read.
func refreshLine(p wire.UsageRefreshProvider) string {
	if p.State != wire.UsageRefreshStateOK {
		return string(p.State)
	}
	var windows []string
	for _, w := range []struct {
		name string
		win  *wire.LimitWindow
	}{{"5-hour", p.FiveHour}, {"weekly", p.SevenDay}} {
		if w.win != nil {
			windows = append(windows, fmt.Sprintf("%s %.0f%%", w.name, w.win.UsedPercentage))
		}
	}
	if p.SpendLimit != nil {
		windows = append(windows, "spend limit "+spendLimitText(*p.SpendLimit))
	}
	if len(windows) == 0 {
		return "no windows"
	}
	return strings.Join(windows, ", ")
}

func runUsageOverride(dial func() (*apiclient.Client, error), c *cobra.Command, harness string, jsonOut bool) error {
	return runServerWrite(c.Context(), dial, c.OutOrStdout(), jsonOut,
		func(ctx context.Context, cl *apiclient.Client) (wire.UsageOverrideResult, error) {
			return cl.Admin.UsageOverride(ctx, harness)
		},
		printUsageOverride)
}

// printUsageOverride names what the call lifted: the windows, then the spend limit.
func printUsageOverride(w io.Writer, r wire.UsageOverrideResult) error {
	if len(r.Windows) > 0 {
		if _, err := fmt.Fprintf(w, "usage gate lifted for the %s window until %s\n", strings.Join(r.Windows, " and "), r.Until.UTC().Format(time.RFC3339)); err != nil {
			return err
		}
	}
	if !r.Spend {
		return nil
	}
	line := "usage gate lifted for the spend limit"
	if !r.SpendUntil.IsZero() {
		line += " until " + r.SpendUntil.UTC().Format(time.RFC3339)
	}
	_, err := fmt.Fprintln(w, line)
	return err
}
