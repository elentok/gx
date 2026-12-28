//go:build gxfixture

package prflow

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// Only a real server closes an unread body when the headers are flushed.
func TestHoldResponse_StopReadsTheRequestBodyAfterTheHold(t *testing.T) {
	const sent = `{"epic":"better-prs"}`
	srv := httptest.NewServer(holdResponse(0, nil, func(w http.ResponseWriter, r *http.Request) {
		got, err := io.ReadAll(r.Body)
		if err != nil {
			_, _ = io.WriteString(w, err.Error())
			return
		}
		_, _ = w.Write(got)
	}))
	defer srv.Close()

	res, err := srv.Client().Post(srv.URL, "application/json", strings.NewReader(sent))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	got, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != sent {
		t.Errorf("stop read %q, want %q", got, sent)
	}
}

func TestHoldResponse_SendsHeadersThenHoldsTheStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		rec := httptest.NewRecorder()
		start := time.Now()
		ran := false
		holdResponse(time.Minute, nil, func(http.ResponseWriter, *http.Request) {
			ran = true
			if got := time.Since(start); got != time.Minute {
				t.Errorf("stop ran after %v, want %v", got, time.Minute)
			}
			if got := rec.Header().Get("Content-Type"); !rec.Flushed || got != "text/event-stream" {
				t.Errorf("flushed = %v, Content-Type = %q; want the stream headers sent", rec.Flushed, got)
			}
		})(rec, httptest.NewRequest(http.MethodPost, "/", nil))
		if !ran {
			t.Error("stop never ran")
		}
	})
}
