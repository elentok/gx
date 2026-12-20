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
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/mockapprove"
)

func TestMockApproveCmd_QuestionAndRemoveUnitSendTheAnswerRequest(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want mockapprove.Request
		out  string
	}{
		{"approve", []string{"--question", "3"}, mockapprove.Request{Address: "p:e/01", Question: 3}, "approved the difference of question 3"},
		{"remove unit", []string{"--question", "3", "--remove-unit"}, mockapprove.Request{Address: "p:e/01", Question: 3, RemoveUnit: true}, "removed the unit of question 3"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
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
			d.Env = cmdbase.Env{Getenv: func(string) string { return "" }}
			d.NewClient = func() (*apiclient.Client, error) { return apiclient.New(sock), nil }
			c := NewMockApproveCmd(d)
			c.SetOut(&out)
			c.SetArgs(append([]string{"p:e/01"}, tc.args...))
			if err := c.Execute(); err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("request = %+v, want %+v", got, tc.want)
			}
			if !strings.Contains(out.String(), tc.out) {
				t.Errorf("output = %q, want %q", out.String(), tc.out)
			}
		})
	}
}
