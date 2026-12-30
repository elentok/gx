package apiclient_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/presentationlist"
)

// fakeServer answers /v1/handshake with h on a temp unix socket.
func fakeServer(t *testing.T, h wire.Handshake) *apiclient.Client {
	t.Helper()
	dir, err := os.MkdirTemp("", "gxc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	sock := filepath.Join(dir, "s.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/handshake", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(h)
	})
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	return apiclient.New(sock)
}

func TestAdminNotify_AnswerOf404IsAnUnknownRoute(t *testing.T) {
	c := fakeServer(t, wire.Handshake{APIVersion: wire.APIVersion, Build: "old"})

	_, err := c.Admin.Notify(context.Background(), "hi")
	_, errTest := c.Admin.TestNotifications(context.Background())

	if !apiclient.IsUnknownRoute(err) || !apiclient.IsUnknownRoute(errTest) {
		t.Errorf("errors = %v, %v, want an unknown-route error from an old server", err, errTest)
	}
	if apiclient.IsUnknownRoute(errors.New("server returned 500")) {
		t.Error("a plain error counts as an unknown route")
	}
}

func TestNegotiate_MatchingBuildHasNoHintAndAllowsWrites(t *testing.T) {
	c := fakeServer(t, wire.Handshake{APIVersion: wire.APIVersion, Build: "b1"})

	n, err := c.Negotiate(context.Background(), "b1")
	if err != nil {
		t.Fatal(err)
	}
	if n.Hint != "" || n.ReadOnly {
		t.Errorf("negotiation = %+v", n)
	}
	if err := c.CheckWrite(); err != nil {
		t.Errorf("CheckWrite = %v", err)
	}
}

func TestNegotiate_BuildMismatchOnlyHints(t *testing.T) {
	c := fakeServer(t, wire.Handshake{APIVersion: wire.APIVersion, Build: "old"})

	n, err := c.Negotiate(context.Background(), "new")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(n.Hint, "older build") || n.ReadOnly {
		t.Errorf("negotiation = %+v", n)
	}
	if err := c.CheckWrite(); err != nil {
		t.Errorf("CheckWrite = %v", err)
	}
}

func TestNegotiate_APIVersionMismatchGoesReadOnly(t *testing.T) {
	// The older version is the server a build before the pause terminology runs.
	for _, version := range []int{wire.APIVersion + 1, wire.APIVersion - 1} {
		c := fakeServer(t, wire.Handshake{APIVersion: version, Build: "x"})

		n, err := c.Negotiate(context.Background(), "x")
		if err != nil {
			t.Fatal(err)
		}
		if !n.ReadOnly || !strings.Contains(n.Hint, "gx server restart") {
			t.Errorf("API v%d: negotiation = %+v", version, n)
		}
		if err := c.CheckWrite(); !errors.Is(err, apiclient.ErrReadOnly) {
			t.Errorf("API v%d: CheckWrite = %v, want ErrReadOnly", version, err)
		}
	}
}

// stopServer answers the handshake with h and /v1/sessions/stop, recording the
// origin header of each stop request.
func stopServer(t *testing.T, h wire.Handshake) (*apiclient.Client, *[]string) {
	t.Helper()
	dir, err := os.MkdirTemp("", "gxc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	sock := filepath.Join(dir, "s.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	var origins []string
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/handshake", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(h)
	})
	mux.HandleFunc("POST /v1/sessions/stop", func(w http.ResponseWriter, r *http.Request) {
		origins = append(origins, r.Header.Get(wire.OriginHeader))
		_ = json.NewEncoder(w).Encode(wire.SessionResult{})
	})
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	return apiclient.New(sock), &origins
}

func TestSessions_ShareTheClientsTransport(t *testing.T) {
	t.Run("AsTUI after New tags the sub-client's writes", func(t *testing.T) {
		c, origins := stopServer(t, wire.Handshake{APIVersion: wire.APIVersion, Build: "b"})
		sessions := c.Sessions

		c.AsTUI()
		if _, err := sessions.Stop(context.Background(), "s1"); err != nil {
			t.Fatal(err)
		}
		if len(*origins) != 1 || (*origins)[0] != wire.OriginTUI {
			t.Errorf("origins = %v, want [%s]", *origins, wire.OriginTUI)
		}
	})
	t.Run("an API mismatch from Negotiate makes the sub-client read-only", func(t *testing.T) {
		c, origins := stopServer(t, wire.Handshake{APIVersion: wire.APIVersion + 1, Build: "b"})
		sessions := c.Sessions

		if _, err := c.Negotiate(context.Background(), "b"); err != nil {
			t.Fatal(err)
		}
		if _, err := sessions.Stop(context.Background(), "s1"); !errors.Is(err, apiclient.ErrReadOnly) {
			t.Errorf("Stop = %v, want ErrReadOnly", err)
		}
		if len(*origins) != 0 {
			t.Errorf("the server saw %d stop requests, want 0", len(*origins))
		}
	})
}

type changedRequest struct {
	method, path, origin, contentType, body string
}

// changedServer answers the handshake with h and both "changed" routes with
// status, recording each ping.
func changedServer(t *testing.T, h wire.Handshake, status int) (*apiclient.Client, *[]changedRequest) {
	t.Helper()
	dir, err := os.MkdirTemp("", "gxc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	sock := filepath.Join(dir, "s.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	var got []changedRequest
	record := func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		got = append(got, changedRequest{r.Method, r.URL.Path, r.Header.Get(wire.OriginHeader), r.Header.Get("Content-Type"), string(body)})
		w.WriteHeader(status)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/handshake", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(h)
	})
	mux.HandleFunc("/v1/tickets/changed", record)
	mux.HandleFunc("/v1/presentations/changed", record)
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	return apiclient.New(sock), &got
}

func TestChanged_PostsWithTheOriginAndAcceptsNoContent(t *testing.T) {
	c, got := changedServer(t, wire.Handshake{APIVersion: wire.APIVersion, Build: "b"}, http.StatusNoContent)
	c.AsTUI()

	if err := c.Tickets.Changed(context.Background(), "gx:epic/1"); err != nil {
		t.Fatal(err)
	}
	if err := c.Presentations.Changed(context.Background(), presentationlist.ChangedRequest{}); err != nil {
		t.Fatal(err)
	}

	want := []changedRequest{
		{http.MethodPost, "/v1/tickets/changed", wire.OriginTUI, "application/json", `{"address":"gx:epic/1"}`},
		{http.MethodPost, "/v1/presentations/changed", wire.OriginTUI, "application/json", `{}`},
	}
	if !slices.Equal(*got, want) {
		t.Errorf("requests = %+v, want %+v", *got, want)
	}
}

func TestChanged_OtherStatusNamesThePath(t *testing.T) {
	c, _ := changedServer(t, wire.Handshake{APIVersion: wire.APIVersion, Build: "b"}, http.StatusNotFound)

	errTickets := c.Tickets.Changed(context.Background(), "gx:epic/1")
	errPresentations := c.Presentations.Changed(context.Background(), presentationlist.ChangedRequest{})

	for _, tc := range []struct {
		err  error
		want string
	}{
		{errTickets, "server returned 404 Not Found for /v1/tickets/changed"},
		{errPresentations, "server returned 404 Not Found for /v1/presentations/changed"},
	} {
		if tc.err == nil || tc.err.Error() != tc.want {
			t.Errorf("Changed = %v, want %q", tc.err, tc.want)
		}
		if apiclient.IsUnknownRoute(tc.err) {
			t.Errorf("%v counts as an unknown route", tc.err)
		}
	}
}

func TestChanged_ReadOnlyClientSendsNothing(t *testing.T) {
	c, got := changedServer(t, wire.Handshake{APIVersion: wire.APIVersion + 1, Build: "b"}, http.StatusNoContent)
	if _, err := c.Negotiate(context.Background(), "b"); err != nil {
		t.Fatal(err)
	}

	if err := c.Tickets.Changed(context.Background(), "gx:epic/1"); !errors.Is(err, apiclient.ErrReadOnly) {
		t.Errorf("Tickets.Changed = %v, want ErrReadOnly", err)
	}
	if err := c.Presentations.Changed(context.Background(), presentationlist.ChangedRequest{}); !errors.Is(err, apiclient.ErrReadOnly) {
		t.Errorf("Presentations.Changed = %v, want ErrReadOnly", err)
	}
	if len(*got) != 0 {
		t.Errorf("the server saw %+v, want no requests", *got)
	}
}

func TestTicketUnmute_PostsTheAddressAndReturnsTheResult(t *testing.T) {
	dir, err := os.MkdirTemp("", "gxc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	sock := filepath.Join(dir, "s.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	var got wire.QueueRequest
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/tickets/unmute", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
		_ = json.NewEncoder(w).Encode(wire.QueueResult{Refused: true, Reason: wire.ReasonNotMuted})
	})
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })

	res, err := apiclient.New(sock).Tickets.Unmute(context.Background(), "p:e/01")
	if err != nil {
		t.Fatal(err)
	}
	if got.Address != "p:e/01" || !res.Refused || res.Reason != wire.ReasonNotMuted {
		t.Errorf("request = %+v, result = %+v", got, res)
	}
}

// followServer serves /v1/snapshot with an incrementing seq and replays
// scripted event streams, one per /v1/events call.
func followServer(t *testing.T, streams [][]wire.Event) (*apiclient.Client, *int) {
	t.Helper()
	dir, err := os.MkdirTemp("", "gxc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	sock := filepath.Join(dir, "s.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	snaps, evCalls := 0, 0
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/snapshot", func(w http.ResponseWriter, _ *http.Request) {
		snaps++
		_ = json.NewEncoder(w).Encode(wire.Snapshot{Seq: uint64(snaps * 10)})
	})
	mux.HandleFunc("GET /v1/events", func(w http.ResponseWriter, r *http.Request) {
		i := evCalls
		evCalls++
		if i >= len(streams) {
			<-r.Context().Done()
			return
		}
		for _, ev := range streams[i] {
			b, _ := json.Marshal(ev)
			_, _ = w.Write([]byte("data: " + string(b) + "\n\n"))
		}
	})
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	return apiclient.New(sock), &snaps
}

func TestFollow_ResnapshotsOnStreamEndAndOnSeqGap(t *testing.T) {
	c, snaps := followServer(t, [][]wire.Event{
		{{Seq: 11, Type: "ticket-changed", Address: "a"}}, // then the stream drops
		{{Seq: 25, Type: "ticket-changed", Address: "b"}}, // gap: snapshot was at 20
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var got []string
	err := c.Follow(ctx, func(s *wire.Snapshot, ev *wire.Event) {
		if s != nil {
			got = append(got, "snap")
		} else {
			got = append(got, ev.Address)
		}
		if len(got) == 4 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Follow = %v, want context.Canceled", err)
	}
	// gap event "b" is never delivered; it forces a third snapshot.
	if want := "snap a snap snap"; strings.Join(got, " ") != want {
		t.Fatalf("got %v, want %q", got, want)
	}
	if *snaps != 3 {
		t.Fatalf("snapshots = %d, want 3", *snaps)
	}
}
