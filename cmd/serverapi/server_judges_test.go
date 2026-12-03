package serverapi

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
)

func TestJudgeCloseVerbs_SendTheirFlags(t *testing.T) {
	sock := filepath.Join(cmdtest.ShortTempDir(t), "a.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	var path string
	var got wire.QueueRequest
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
		_ = json.NewEncoder(w).Encode(wire.QueueResult{Closed: "proj:follow-ups/.archive/01"})
	})}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })

	for _, verb := range []string{"close", "ready-close"} {
		path, got = "", wire.QueueRequest{}
		var out bytes.Buffer
		d := Deps{Env: cmdbase.Env{
			Stdout:    &out,
			Stderr:    &bytes.Buffer{},
			NewClient: func() (*apiclient.Client, error) { return apiclient.New(sock), nil },
		}}

		err := execute(t, []string{"server", "judges", verb, "proj:follow-ups/01",
			"--reason", "duplicate", "--kept", "proj:follow-ups/02", "--note", "same bug", "--json"}, d)
		if err != nil {
			t.Fatalf("%s: %v", verb, err)
		}

		if want := "/v1/follow-ups/" + verb; path != want {
			t.Errorf("%s: path = %q, want %q", verb, path, want)
		}
		if got.Address != "proj:follow-ups/01" || got.CloseReason != "duplicate" ||
			got.Kept != "proj:follow-ups/02" || got.Note != "same bug" {
			t.Errorf("%s: request = %+v", verb, got)
		}
		if !strings.Contains(out.String(), "proj:follow-ups/.archive/01") {
			t.Errorf("%s: out = %q, want the result as JSON", verb, out.String())
		}
	}
}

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
