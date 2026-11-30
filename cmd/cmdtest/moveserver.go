package cmdtest

import (
	"encoding/json"
	"net"
	"net/http"
	"path/filepath"
	"sync"
	"testing"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/server/wire"
)

// FakeMoveServer serves the queue, the iterations and the changed ping on a
// unix socket. It returns the dialer for it and the pinged addresses.
func FakeMoveServer(t *testing.T, queue []wire.QueueItem, live []wire.IterationInfo) (func() (*apiclient.Client, error), *[]string) {
	t.Helper()
	sock := filepath.Join(ShortTempDir(t), "a.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	pings := []string{}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/queue/items", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(queue)
	})
	mux.HandleFunc("/v1/iterations", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(live)
	})
	mux.HandleFunc("/v1/tickets/changed", func(w http.ResponseWriter, r *http.Request) {
		var req wire.ChangedRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		mu.Lock()
		pings = append(pings, req.Address)
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return func() (*apiclient.Client, error) { return apiclient.New(sock), nil }, &pings
}
