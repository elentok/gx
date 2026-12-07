// Package ticketwriting holds the wire types of a Design's ticket-writing
// progress. They sit in a package of their own because server/wire is at its
// size limit.
package ticketwriting

// WriterState is how far one writer is.
type WriterState string

const (
	// WriterStateWaiting has unwritten tickets and has not started.
	WriterStateWaiting WriterState = "waiting"
	WriterStateRunning WriterState = "running"
	// WriterStateFinished handed in all its tickets.
	WriterStateFinished WriterState = "finished"
	// WriterStateFailed ended with a ticket not handed in.
	WriterStateFailed WriterState = "failed"
)

// DraftState is how far one ticket is.
type DraftState string

const (
	DraftStateWaiting DraftState = "waiting"
	DraftStateWritten DraftState = "written"
	DraftStateRefused DraftState = "refused"
	// DraftStateNotWritten is a ticket its failed writer did not hand in.
	DraftStateNotWritten DraftState = "not written"
	DraftStatePublished  DraftState = "published"
)

// DraftedTicket is one ticket of a writer. Number is its place in the publish
// order, or its real ID once published.
type DraftedTicket struct {
	Number string     `json:"number"`
	Title  string     `json:"title"`
	State  DraftState `json:"state"`
	// Problems counts what the last hand-in was refused for.
	Problems int `json:"problems,omitempty"`
	// Slice is the `project:epic` address of the Slice holding a published
	// ticket, set only in a Design of 2 or more Slices.
	Slice string `json:"slice,omitempty"`
}

// TicketWriter is one writer and its tickets. The main session's writer has
// number 0 and no CallID. A field with no value is absent.
type TicketWriter struct {
	Number          int             `json:"number"`
	Name            string          `json:"name"`
	State           WriterState     `json:"state"`
	SessionID       string          `json:"session_id,omitempty"`
	CallID          string          `json:"call_id,omitempty"`
	CurrentCall     string          `json:"current_call,omitempty"`
	CurrentCallPath string          `json:"current_call_path,omitempty"`
	StartedAt       string          `json:"started_at,omitempty"`
	EndedAt         string          `json:"ended_at,omitempty"`
	LastCallAt      string          `json:"last_call_at,omitempty"`
	Tickets         []DraftedTicket `json:"tickets"`
}

// TicketWriting is the writers of a Design's drafted tickets and the totals.
// Written includes the published tickets.
type TicketWriting struct {
	Writers    []TicketWriter `json:"writers"`
	Total      int            `json:"total"`
	Written    int            `json:"written"`
	Refused    int            `json:"refused"`
	NotWritten int            `json:"not_written"`
	Published  int            `json:"published"`
}
