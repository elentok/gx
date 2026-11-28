package serverapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/server/wire/ops"
)

func TestServerRestartNow_ReadsOnlyTheBuildState(t *testing.T) {
	for _, tc := range []struct {
		state    ops.DevBuildState
		out, err string
		requests []string
	}{
		{
			state: ops.DevBuildStateRunning, err: "refused (" + ops.ReasonDevBuildRunning + "): a Dev build is running",
			requests: []string{"GET /v1/dev-build?state-only=1"},
		},
		{
			state: ops.DevBuildStateIdle, out: "restarting; log: restart.log\n",
			requests: []string{"GET /v1/dev-build?state-only=1", "GET /v1/restart/check", "POST /v1/restart"},
		},
	} {
		t.Run(string(tc.state), func(t *testing.T) {
			sock := filepath.Join(cmdtest.ShortTempDir(t), "a.sock")
			ln, err := net.Listen("unix", sock)
			if err != nil {
				t.Fatal(err)
			}
			answers := map[string]any{
				"/v1/dev-build":     ops.DevBuildStatus{State: tc.state},
				"/v1/restart/check": ops.RestartCheckReport{Status: ops.RestartCheckOK},
				"/v1/restart":       ops.RestartResult{Started: true, RestartLog: "restart.log"},
			}
			// One request runs at a time, and each ends before the command goes on.
			var requests []string
			srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests = append(requests, r.Method+" "+r.URL.RequestURI())
				_ = json.NewEncoder(w).Encode(answers[r.URL.Path])
			})}
			go func() { _ = srv.Serve(ln) }()
			t.Cleanup(func() { _ = srv.Close() })

			var out bytes.Buffer
			err = runServerRestartNow(context.Background(), apiclient.New(sock), &out, false)

			if tc.err == "" && err != nil || tc.err != "" && (err == nil || !strings.HasPrefix(err.Error(), tc.err)) {
				t.Errorf("restart-now err = %v, want %q", err, tc.err)
			}
			if out.String() != tc.out {
				t.Errorf("restart-now out = %q, want %q", out.String(), tc.out)
			}
			if !reflect.DeepEqual(requests, tc.requests) {
				t.Errorf("requests = %q, want %q", requests, tc.requests)
			}
		})
	}
}
