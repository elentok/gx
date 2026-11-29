package ticketdetail

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

type fakeHistory struct{ err error }

func (f fakeHistory) ReadHistory(tickets.Address) ([]runlog.Event, error) { return nil, f.err }

type fakeWriter struct{}

func (fakeWriter) FindTicket(string) (queue.TicketRef, bool, error) {
	return queue.TicketRef{}, false, nil
}

func TestDetailsDeps_TicketRunsReturnsTheHistoryError(t *testing.T) {
	want := errors.New("history unreadable")
	s := New(Deps{History: fakeHistory{err: want}})
	if _, err := s.ticketRuns(queue.TicketRef{}, schema.Ticket{}, nil, time.Time{}); !errors.Is(err, want) {
		t.Fatalf("err = %v, want %v", err, want)
	}
}

func TestDetailsDeps_DetailAnswers404WhenTheWriterFindsNothing(t *testing.T) {
	s := New(Deps{Writer: fakeWriter{}})
	rec := httptest.NewRecorder()
	s.Detail(rec, httptest.NewRequest(http.MethodGet, "/v1/detail?address=p:e/01", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}
