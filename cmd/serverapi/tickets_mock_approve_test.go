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
	"github.com/elentok/gx/cmd/agentsession"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/mockapprove"
)

func TestMockApproveCmd_SendsTheRequestWithTheCallerSession(t *testing.T) {
	sock := filepath.Join(cmdtest.ShortTempDir(t), "a.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	var got mockapprove.Request
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/tickets/mock-approve", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
		_ = json.NewEncoder(w).Encode(wire.QueueResult{})
	})
	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })

	var out bytes.Buffer
	var d Deps
	d.Env = cmdbase.Env{Getenv: func(k string) string {
		if k == agentsession.EnvVar(agentsession.Claude) {
			return "sess-1"
		}
		return ""
	}}
	d.NewClient = func() (*apiclient.Client, error) { return apiclient.New(sock), nil }
	c := NewMockApproveCmd(d)
	c.SetOut(&out)
	c.SetArgs([]string{"p:e/01", "--mock", "m.html", "--state", "s", "--part", "p", "--property", "color", "--cite-ticket", "p:e/02"})
	if err := c.Execute(); err != nil {
		t.Fatal(err)
	}
	want := mockapprove.Request{Address: "p:e/01", Mock: "m.html", State: "s", Part: "p", Property: "color", CiteTicket: "p:e/02", CallerSession: "sess-1"}
	if got != want {
		t.Errorf("request = %+v, want %+v", got, want)
	}
	if !strings.Contains(out.String(), "approved") {
		t.Errorf("output = %q", out.String())
	}
}
