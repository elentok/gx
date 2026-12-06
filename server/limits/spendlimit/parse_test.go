package spendlimit_test

import (
	"testing"
	"time"

	"github.com/elentok/gx/server/limits/spendlimit"
)

func utc(y int, m time.Month, d, h, mi int) time.Time {
	return time.Date(y, m, d, h, mi, 0, 0, time.UTC)
}

func TestParse(t *testing.T) {
	now := utc(2026, time.December, 20, 12, 0)
	tests := []struct {
		name    string
		text    string
		now     time.Time
		want    *spendlimit.Limit
		wantErr bool
	}{
		{
			name: "real example, monthly with year",
			text: "Spend limit: $248.73 / $300.00 spent this month (83%) · resets Jan 1, 2027 at 2am (Asia/Jerusalem)",
			want: &spendlimit.Limit{Used: 248.73, Limit: 300, Symbol: "$", Percent: 83, Period: "monthly", ResetsAt: utc(2027, 1, 1, 0, 0)},
		},
		{
			name: "daily",
			text: "Spend limit: $1.50 / $10.00 spent today (15%) · resets Dec 21, 2026 at 3am (UTC)",
			want: &spendlimit.Limit{Used: 1.5, Limit: 10, Symbol: "$", Percent: 15, Period: "daily", ResetsAt: utc(2026, 12, 21, 3, 0)},
		},
		{
			name: "weekly with minutes and pm",
			text: "Spend limit: $20.00 / $50.00 spent this week (40%) · resets Dec 22, 2026 at 11:30pm (UTC)",
			want: &spendlimit.Limit{Used: 20, Limit: 50, Symbol: "$", Percent: 40, Period: "weekly", ResetsAt: utc(2026, 12, 22, 23, 30)},
		},
		{
			name: "no period, no reset",
			text: "Spend limit: $5.00 / $10.00 spent (50%)",
			want: &spendlimit.Limit{Used: 5, Limit: 10, Symbol: "$", Percent: 50},
		},
		{
			name: "euro",
			text: "Spend limit: €5.00 / €10.00 spent today (50%)",
			want: &spendlimit.Limit{Used: 5, Limit: 10, Symbol: "€", Percent: 50, Period: "daily"},
		},
		{
			name: "pound",
			text: "Spend limit: £5.00 / £10.00 spent today (50%)",
			want: &spendlimit.Limit{Used: 5, Limit: 10, Symbol: "£", Percent: 50, Period: "daily"},
		},
		{
			name: "yen with no decimals",
			text: "Spend limit: ¥500 / ¥1,000 spent today (50%)",
			want: &spendlimit.Limit{Used: 500, Limit: 1000, Symbol: "¥", Percent: 50, Period: "daily"},
		},
		{
			name: "R$",
			text: "Spend limit: R$5.00 / R$10.00 spent today (50%)",
			want: &spendlimit.Limit{Used: 5, Limit: 10, Symbol: "R$", Percent: 50, Period: "daily"},
		},
		{
			name: "CA$",
			text: "Spend limit: CA$5.00 / CA$10.00 spent today (50%)",
			want: &spendlimit.Limit{Used: 5, Limit: 10, Symbol: "CA$", Percent: 50, Period: "daily"},
		},
		{
			name: "A$",
			text: "Spend limit: A$5.00 / A$10.00 spent today (50%)",
			want: &spendlimit.Limit{Used: 5, Limit: 10, Symbol: "A$", Percent: 50, Period: "daily"},
		},
		{
			name: "NZ$",
			text: "Spend limit: NZ$5.00 / NZ$10.00 spent today (50%)",
			want: &spendlimit.Limit{Used: 5, Limit: 10, Symbol: "NZ$", Percent: 50, Period: "daily"},
		},
		{
			name: "S$",
			text: "Spend limit: S$5.00 / S$10.00 spent today (50%)",
			want: &spendlimit.Limit{Used: 5, Limit: 10, Symbol: "S$", Percent: 50, Period: "daily"},
		},
		{
			name: "3-letter code keeps its trailing space",
			text: "Spend limit: CHF 5.00 / CHF 10.00 spent today (50%)",
			want: &spendlimit.Limit{Used: 5, Limit: 10, Symbol: "CHF ", Percent: 50, Period: "daily"},
		},
		{
			name: "thousands commas",
			text: "Spend limit: $1,234.50 / $12,000.00 spent this month (10%)",
			want: &spendlimit.Limit{Used: 1234.5, Limit: 12000, Symbol: "$", Percent: 10, Period: "monthly"},
		},
		{
			name: "no year, January read in December is next year",
			text: "Spend limit: $1.00 / $10.00 spent this month (10%) · resets Jan 1 at 2am (Asia/Jerusalem)",
			want: &spendlimit.Limit{Used: 1, Limit: 10, Symbol: "$", Percent: 10, Period: "monthly", ResetsAt: utc(2027, 1, 1, 0, 0)},
		},
		{
			name: "no year, a reset just passed stays in the past",
			text: "Spend limit: $1.00 / $10.00 spent this month (10%) · resets Dec 20 at 11am (UTC)",
			want: &spendlimit.Limit{Used: 1, Limit: 10, Symbol: "$", Percent: 10, Period: "monthly", ResetsAt: utc(2026, 12, 20, 11, 0)},
		},
		{
			name: "no year, December read in January is last year",
			text: "Spend limit: $1.00 / $10.00 spent this month (10%) · resets Dec 31 at 10pm (UTC)",
			now:  utc(2027, time.January, 2, 0, 0),
			want: &spendlimit.Limit{Used: 1, Limit: 10, Symbol: "$", Percent: 10, Period: "monthly", ResetsAt: utc(2026, 12, 31, 22, 0)},
		},
		{
			name: "unreadable date keeps the amounts",
			text: "Spend limit: $1.00 / $10.00 spent today (10%) · resets soon-ish",
			want: &spendlimit.Limit{Used: 1, Limit: 10, Symbol: "$", Percent: 10, Period: "daily"},
		},
		{
			name: "impossible date keeps the amounts",
			text: "Spend limit: $1.00 / $10.00 spent today (10%) · resets Feb 30, 2027 at 2am (UTC)",
			want: &spendlimit.Limit{Used: 1, Limit: 10, Symbol: "$", Percent: 10, Period: "daily"},
		},
		{
			name: "unknown time zone keeps the amounts",
			text: "Spend limit: $1.00 / $10.00 spent today (10%) · resets Jan 1, 2027 at 2am (Mars/Base)",
			want: &spendlimit.Limit{Used: 1, Limit: 10, Symbol: "$", Percent: 10, Period: "daily"},
		},
		{
			name: "used above the limit",
			text: "Spend limit: $12.00 / $10.00 spent today (120%)",
			want: &spendlimit.Limit{Used: 12, Limit: 10, Symbol: "$", Percent: 120, Period: "daily"},
		},
		{
			name: "limit line among other lines",
			text: "Session: 5% used\nSpend limit: $1.00 / $10.00 spent today (10%)\nWeekly: 20% used\n",
			want: &spendlimit.Limit{Used: 1, Limit: 10, Symbol: "$", Percent: 10, Period: "daily"},
		},
		{
			name: "no limit set",
			text: "Spend (UTC): $1.00 today · $5.00 this week · $20.00 this month",
		},
		{
			name:    "percent only",
			text:    "Spend limit: 83% used · resets Jan 1, 2027 at 2am (Asia/Jerusalem)",
			wantErr: true,
		},
		{
			name:    "malformed amounts",
			text:    "Spend limit: lots / plenty spent today (10%)",
			wantErr: true,
		},
		{
			name:    "no spend line",
			text:    "Session: 5% used\nWeekly: 20% used",
			wantErr: true,
		},
		{
			name:    "empty text",
			text:    "",
			wantErr: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			at := tc.now
			if at.IsZero() {
				at = now
			}
			got, err := spendlimit.Parse(tc.text, at)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.want == nil {
				if got != nil {
					t.Fatalf("got %+v, want nil", got)
				}
				return
			}
			if got == nil {
				t.Fatal("got nil limit")
			}
			w := *tc.want
			g := *got
			if !g.ResetsAt.Equal(w.ResetsAt) {
				t.Errorf("ResetsAt = %v, want %v", g.ResetsAt, w.ResetsAt)
			}
			g.ResetsAt, w.ResetsAt = time.Time{}, time.Time{}
			if g != w {
				t.Errorf("got %+v, want %+v", g, w)
			}
		})
	}
}
