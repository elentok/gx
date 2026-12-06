package claudeui

import (
	"strings"
	"testing"
)

const rateLimitMenuScreen = `❯ /rate-limit-options

──────────────────────────────────────────────
  What do you want to do?

  ❯ 1. Stop and wait for limit to reset
    2. Wait here, then continue automatically at Dec 5 at 2pm
    3. Switch to usage credits
    4. Upgrade your plan

  Enter to confirm · Esc to cancel
`

func TestParseRateLimitMenu(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, screen string
		want         bool
	}{
		{"menu", rateLimitMenuScreen, true},
		{"narrow screen", `──────────────────────
  What do you want to do?

  ❯ 1. Stop and wait for
       limit to reset
    2. Switch to usage
       credits

  Enter to confirm · Esc
  to cancel
`, true},
		{"singular background update line", rateLimitMenuScreen + "\n  Background update waiting while this panel is open\n", true},
		{"plural background update line", rateLimitMenuScreen + "\n  4 background updates waiting while this panel is open\n", true},
		{"wrapped background update line", rateLimitMenuScreen + "\n  4 background updates waiting\n  while this panel is open\n", true},
		{"other text after the footer", rateLimitMenuScreen + "\n  something else\n", false},
		{"background line then an input box", rateLimitMenuScreen + `
  Background update waiting while this panel is open
──────────────────────────────────────────────
❯
`, false},
		{"quoted above an input box", rateLimitMenuScreen + `
──────────────────────────────────────────────
❯
──────────────────────────────────────────────
  ? for shortcuts
`, false},
		{"another picker", `──────────────────────────────────────────────
  What do you want to do?

  ❯ 1. Keep the changes
    2. Discard the changes

  Enter to confirm · Esc to cancel
`, false},
		{"permission dialog", `──────────────────────────────────────────────
  Bash command
  ls
  Do you want to proceed?
  ❯ 1. Yes
    2. No, and tell Claude what to do differently
`, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := ParseRateLimitMenu(strings.Split(c.screen, "\n")); got != c.want {
				t.Errorf("ParseRateLimitMenu = %v; want %v", got, c.want)
			}
		})
	}
}
