package serverapi

import (
	"bytes"
	"strings"
	"testing"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/server/servertest"
)

func TestJudgeVerbs_PrintTheServersRefusal(t *testing.T) {
	h := servertest.StartWithStore(t, t.TempDir())
	for _, args := range [][]string{
		{"assignment", "proj:one-offs/01", "1"},
		{"ticket", "proj:one-offs/01", "proj:follow-ups/01"},
		{"history", "proj:one-offs/01", "a.txt", "--patch", "--limit", "3", "--commit", "abc1234"},
		{"tools", "proj:one-offs/01"},
		{"ready", "proj:one-offs/01"},
		{"submit", "proj:one-offs/01", "proj:follow-ups/01"},
	} {
		var out bytes.Buffer
		d := Deps{Env: cmdbase.Env{
			Stdin:     strings.NewReader(`{"result":"close","evidence":"abc1234"}`),
			Stdout:    &out,
			Stderr:    &bytes.Buffer{},
			NewClient: func() (*apiclient.Client, error) { return h.Client, nil },
		}}

		err := execute(t, append(append([]string{"server", "judges"}, args...), "--json"), d)

		if err == nil || !strings.Contains(err.Error(), "refused (unknown-judge)") {
			t.Errorf("%s: err = %v, want an unknown-judge refusal", args[0], err)
		}
		if !strings.Contains(out.String(), `"reason": "unknown-judge"`) &&
			!strings.Contains(out.String(), `"reason":"unknown-judge"`) {
			t.Errorf("%s: out = %q, want the refusal as JSON", args[0], out.String())
		}
	}
}
