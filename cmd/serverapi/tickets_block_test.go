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
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/server/wire"
)

func TestBlockCmd(t *testing.T) {
	tests := []struct {
		name string
		res  wire.QueueResult
		want []string
	}{
		{"recorded", wire.QueueResult{}, []string{"p:e/01", "p:e/02", "end your turn now"}},
		{"refused", wire.QueueResult{Refused: true, Reason: wire.ReasonBlockerDone, Message: "it has landed"},
			[]string{wire.ReasonBlockerDone, "it has landed"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sock := filepath.Join(cmdtest.ShortTempDir(t), "a.sock")
			ln, err := net.Listen("unix", sock)
			if err != nil {
				t.Fatal(err)
			}
			var got wire.QueueRequest
			mux := http.NewServeMux()
			mux.HandleFunc("/v1/tickets/block", func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewDecoder(r.Body).Decode(&got)
				_ = json.NewEncoder(w).Encode(tc.res)
			})
			srv := &http.Server{Handler: mux}
			go func() { _ = srv.Serve(ln) }()
			t.Cleanup(func() { _ = srv.Close() })

			var out bytes.Buffer
			var d Deps
			d.NewClient = func() (*apiclient.Client, error) { return apiclient.New(sock), nil }
			c := NewBlockCmd(d)
			c.SetOut(&out)
			c.SetArgs([]string{"p:e/01", "--on", "p:e/02"})
			c.SilenceUsage, c.SilenceErrors = true, true
			err = c.Execute()
			if (err != nil) != tc.res.Refused {
				t.Fatalf("err = %v", err)
			}
			if got.Address != "p:e/01" || got.On != "p:e/02" {
				t.Errorf("request = %+v", got)
			}
			text := out.String()
			if err != nil {
				text += err.Error()
			}
			for _, w := range tc.want {
				if !strings.Contains(text, w) {
					t.Errorf("output = %q; want %q in it", text, w)
				}
			}
		})
	}
}
