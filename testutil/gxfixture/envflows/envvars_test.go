package envflows

import (
	"strings"
	"testing"
)

// Large: settings could show only one of the seeded env lists, which needs the live server and the web page.
func TestEnvVars_SettingsShowsBothSeededLists(t *testing.T) {
	t.Parallel()
	r := start(t)
	for _, c := range []struct {
		args []string
		want []string
	}{
		{[]string{"server", "settings"}, []string{"HTTPS_PROXY=http://proxy.corp:3128", "NODE_OPTIONS=--max-old-space-size=4096"}},
		{[]string{"server", "settings", "--project", "web-app"}, []string{"NODE_OPTIONS=--max-old-space-size=8192", "DATABASE_URL=postgres://localhost/web_dev"}},
	} {
		out := r.Gx(t, c.args...)
		for _, want := range c.want {
			if !strings.Contains(out, want) {
				t.Errorf("gx %v lacks %q:\n%s", c.args, want, out)
			}
		}
	}
}
