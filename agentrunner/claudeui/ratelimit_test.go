package claudeui

import (
	"testing"
	"time"
)

func TestDetectRateLimit_MatchesKnownMessageVariants(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		text      string
		wantToken string
	}{
		{
			name:      "session limit hit with reset time and zone",
			text:      "You've hit your session limit · resets 10:10am (UTC)",
			wantToken: "10:10am (UTC)",
		},
		{
			name:      "usage limit reached, no reset time",
			text:      "Claude usage limit reached",
			wantToken: "",
		},
		{
			name:      "usage limit reached, reset later in the line",
			text:      "Claude usage limit reached. Your limit will reset at 3pm (America/New_York).",
			wantToken: "3pm (America/New_York)",
		},
		{
			name:      "hour limit reached",
			text:      "5-hour limit reached ∙ resets 3pm",
			wantToken: "3pm",
		},
		{
			name:      "reset time comes from the hit line, not an earlier clock time",
			text:      "✻ Cogitated for 2m 42s · done 6:49 PM\nYou've hit your session limit · resets 10:50pm",
			wantToken: "10:50pm",
		},
		{
			name:      "weekly limit hit with a dated reset",
			text:      "You've hit your weekly limit · resets Dec 5 at 2pm (Asia/Jerusalem)",
			wantToken: "Dec 5 at 2pm (Asia/Jerusalem)",
		},
		{
			name:      "dated reset with minutes and no zone",
			text:      "You've hit your weekly limit · resets Dec 5 at 2:30pm",
			wantToken: "Dec 5 at 2:30pm",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			token, matched := DetectRateLimit(tc.text)
			if !matched {
				t.Fatalf("DetectRateLimit(%q) matched = false, want true", tc.text)
			}
			if token != tc.wantToken {
				t.Errorf("DetectRateLimit(%q) token = %q, want %q", tc.text, token, tc.wantToken)
			}
		})
	}
}

func TestDetectRateLimit_DoesNotMatchIncidentalMentions(t *testing.T) {
	t.Parallel()
	cases := []string{
		"",
		"Added a rate limit of 100 requests per minute",
		"blocked: waiting for your permission to run this command",
		"agent status: idle",
		"session limit resets at 3pm",
		"Approaching usage limit · resets at 10pm",
		"You've used 90% of your session limit · resets 10:50pm",
		"✻ Cogitated for 2m 42s · done 6:49 PM",
	}

	for _, text := range cases {
		if _, matched := DetectRateLimit(text); matched {
			t.Errorf("DetectRateLimit(%q) matched = true, want false", text)
		}
	}
}

func TestSecondsUntilReset_ParsesClockTimeRollingToNextDayIfPassed(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 8, 1, 9, 0, 0, 0, time.UTC)

	cases := []struct {
		name  string
		token string
		want  time.Duration
	}{
		{"later today, with minutes", "10:10am", 70 * time.Minute},
		{"already passed today, rolls to tomorrow", "3am", 18 * time.Hour},
		{"exactly now rolls to tomorrow", "9am", 24 * time.Hour},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ok := SecondsUntilReset(tc.token, now)
			if !ok {
				t.Fatalf("SecondsUntilReset(%q) ok = false, want true", tc.token)
			}
			if got != tc.want {
				t.Errorf("SecondsUntilReset(%q) = %v, want %v", tc.token, got, tc.want)
			}
		})
	}
}

func TestSecondsUntilReset_HonorsZoneSuffixElseNowsZone(t *testing.T) {
	t.Parallel()
	idt := time.FixedZone("IDT", 3*60*60)
	now := time.Date(2026, 10, 6, 18, 49, 0, 0, idt) // 15:49 UTC

	cases := []struct {
		name  string
		token string
		want  time.Duration
	}{
		{"bare time is in now's zone", "10:50pm", 4*time.Hour + time.Minute},
		{"UTC suffix", "6pm (UTC)", 2*time.Hour + 11*time.Minute},
		{"IANA zone suffix", "11pm (Asia/Jerusalem)", 4*time.Hour + 11*time.Minute},
		{"unknown zone falls back to now's zone", "10:50pm (Mars/Base)", 4*time.Hour + time.Minute},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ok := SecondsUntilReset(tc.token, now)
			if !ok {
				t.Fatalf("SecondsUntilReset(%q) ok = false, want true", tc.token)
			}
			if got != tc.want {
				t.Errorf("SecondsUntilReset(%q) = %v, want %v", tc.token, got, tc.want)
			}
		})
	}
}

func TestSecondsUntilReset_DatedTokenTakesNearestYear(t *testing.T) {
	t.Parallel()
	idt := time.FixedZone("IDT", 3*60*60)
	day := 24 * time.Hour

	cases := []struct {
		name  string
		token string
		now   time.Time
		want  time.Duration
	}{
		{"zone suffix", "Dec 5 at 2pm (Asia/Jerusalem)", time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC), 3 * day},
		{"minutes, in now's zone", "Dec 5 at 2:30pm", time.Date(2026, 12, 2, 14, 0, 0, 0, idt), 3*day + 30*time.Minute},
		{"next year seen in late December", "Jan 2 at 9am", time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC), 3 * day},
		{"leap day next year", "Feb 29 at 9am", time.Date(2027, 12, 31, 9, 0, 0, 0, time.UTC), 60 * day},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ok := SecondsUntilReset(tc.token, tc.now)
			if !ok {
				t.Fatalf("SecondsUntilReset(%q) ok = false, want true", tc.token)
			}
			if got != tc.want {
				t.Errorf("SecondsUntilReset(%q) = %v, want %v", tc.token, got, tc.want)
			}
		})
	}
}

func TestSecondsUntilReset_DatedTokenPastOrImpossible_ReturnsNotOK(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 5, 14, 0, 0, 0, time.UTC)

	cases := []struct {
		name  string
		token string
		now   time.Time
	}{
		{"earlier the same day", "Dec 5 at 1pm", now},
		{"exactly now", "Dec 5 at 2pm", now},
		{"last year seen in early January", "Dec 30 at 2pm", time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC)},
		{"no such day", "Feb 30 at 2pm", time.Date(2027, 2, 1, 9, 0, 0, 0, time.UTC)},
		{"leap day outside a leap year", "Feb 29 at 2pm", time.Date(2027, 2, 1, 9, 0, 0, 0, time.UTC)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if d, ok := SecondsUntilReset(tc.token, tc.now); ok {
				t.Errorf("SecondsUntilReset(%q) = %v, true; want ok = false", tc.token, d)
			}
		})
	}
}

func TestResetToken_UsageLimitLineWordings(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 8, 1, 23, 0, 0, 0, time.UTC)
	cases := []struct {
		text, wantToken string
		want            time.Duration
	}{
		{"Usage limit reached · set to continue automatically at 3am", "3am", 4 * time.Hour},
		{"Usage limit reached again · set to continue automatically at 3:30am", "3:30am", 4*time.Hour + 30*time.Minute},
		{"Usage limit reached · continuing automatically at 2pm · esc to cancel", "2pm", 15 * time.Hour},
		{"Usage limit reached again · continuing automatically at 12am · esc to cancel", "12am", time.Hour},
	}

	for _, tc := range cases {
		token := ResetToken(tc.text)
		if token != tc.wantToken {
			t.Errorf("ResetToken(%q) = %q, want %q", tc.text, token, tc.wantToken)
		}
		if got, _ := SecondsUntilReset(token, now); got != tc.want {
			t.Errorf("SecondsUntilReset(%q) = %v, want %v", token, got, tc.want)
		}
	}
}

func TestSecondsUntilReset_UnparseableToken_ReturnsNotOK(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 8, 1, 9, 0, 0, 0, time.UTC)

	for _, token := range []string{"", "not a time", "midnight"} {
		if _, ok := SecondsUntilReset(token, now); ok {
			t.Errorf("SecondsUntilReset(%q) ok = true, want false", token)
		}
	}
}
