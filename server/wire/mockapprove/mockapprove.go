// Package mockapprove holds the wire request of `gx tickets mock-approve`. It
// is its own package so server/wire stays under its size limit.
package mockapprove

// Request is one known difference of a mock state approved before the build,
// backed by a closed ticket or by a heading of a spec file. It is its own type
// so wire.QueueRequest stays unchanged.
type Request struct {
	Address  string `json:"address"`
	Mock     string `json:"mock"`
	State    string `json:"state"`
	Part     string `json:"part"`
	Property string `json:"property"`
	// CiteTicket is the address of a done ticket. CiteSpec and CiteHeading name
	// a spec file under the project and a heading in it. Exactly one of the two
	// citations is set.
	CiteTicket  string `json:"cite_ticket,omitempty"`
	CiteSpec    string `json:"cite_spec,omitempty"`
	CiteHeading string `json:"cite_heading,omitempty"`
	// CallerSession is the agent session id the CLI could read, "" when it
	// could not tell.
	CallerSession string `json:"caller_session,omitempty"`
	// Question is the sequence number of an answered question that backs the
	// approval. When set, the field and citation checks are skipped: the
	// Person's answer is the proof.
	Question int `json:"question,omitempty"`
	// RemoveUnit removes the unit the question names instead of approving a
	// difference.
	RemoveUnit bool `json:"remove_unit,omitempty"`
}

// Reasons a mock approval is refused.
const (
	ReasonFields   = "mock-approve-fields"
	ReasonCitation = "mock-approve-citation"
	ReasonRunning  = "mock-approve-running"
	ReasonCaller   = "mock-approve-caller"
	ReasonDup      = "mock-approve-duplicate"

	ReasonAskKey       = "mock-ask-key"
	ReasonAskDeclined  = "mock-ask-declined"
	ReasonNoAnswer     = "mock-approve-no-answer"
	ReasonNotApproval  = "mock-approve-not-approval"
	ReasonNoDifference = "mock-approve-no-difference"
	ReasonUsed         = "mock-approve-used"
	ReasonNotPerson    = "mock-approve-not-person"
)
