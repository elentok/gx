package oneoff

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
	"github.com/elentok/gx/server/wire/oneofflist"
)

func TestOneOffListVerb_PrintsOneLinePerRow(t *testing.T) {
	sock := filepath.Join(cmdtest.ShortTempDir(t), "a.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	var sent string
	mux.HandleFunc("/v1/one-offs", func(w http.ResponseWriter, r *http.Request) {
		sent = r.URL.Query().Encode()
		_ = json.NewEncoder(w).Encode(oneofflist.OneOffList{OneOffs: []oneofflist.OneOffListRow{
			{Address: "p:one-offs/02", Status: oneofflist.OneOffListStatusRunning, Type: "prompt", Title: "second\nline"},
			{Address: "p:one-offs/01", Status: oneofflist.OneOffListStatusDone, Type: "evolve", Title: "first"},
		}})
	})
	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })

	cmd := NewListCmd(cmdbase.Env{Env: cmdtest.EnvFor(t), NewClient: func() (*apiclient.Client, error) { return apiclient.New(sock), nil }})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--search", "a,b", "--project", "p", "--project", "q", "--type", "evolve", "--status", "done"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if want := "limit=50&project=p&project=q&search=a%2Cb&status=done&type=evolve"; sent != want {
		t.Errorf("query = %q, want %q", sent, want)
	}
	want := []string{"p:one-offs/02\trunning\tprompt\tsecond line", "p:one-offs/01\tdone\tevolve\tfirst"}
	if got := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n"); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("output lines = %q, want %q", got, want)
	}
}
