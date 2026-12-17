package diffwire

import "time"

// EventCommentsChanged is emitted after a Comment is saved, so another tab
// refetches. The event's Address is the project and its Target the target key.
const EventCommentsChanged = "diff-comments-changed"

// DiffComment is one saved Comment, as the list route returns it.
type DiffComment struct {
	ID        string    `json:"id"`
	Target    string    `json:"target"`
	Path      string    `json:"path"`
	Side      string    `json:"side"`
	StartLine int       `json:"startLine"`
	EndLine   int       `json:"endLine"`
	Quoted    []string  `json:"quoted"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"createdAt"`
	Commit    string    `json:"commit,omitempty"`
	Ticket    string    `json:"ticket,omitempty"`
}

// DiffCommentTarget is the Comments of one target key.
type DiffCommentTarget struct {
	Key      string        `json:"key"`
	Label    string        `json:"label"`
	Comments []DiffComment `json:"comments"`
}

// DiffComments answers GET /v1/diff/comments.
type DiffComments struct {
	Targets []DiffCommentTarget `json:"targets"`
}

// DiffCommentAdd is the body of POST /v1/diff/comments. Target is
// "<kind>:<id>" (epic, chat, design, ticket) or "refs", which names the two
// refs as typed in First and Second. The server sets the label, id and time.
type DiffCommentAdd struct {
	Project   string   `json:"project"`
	Target    string   `json:"target"`
	First     string   `json:"first,omitempty"`
	Second    string   `json:"second,omitempty"`
	Path      string   `json:"path"`
	Side      string   `json:"side"`
	StartLine int      `json:"startLine"`
	EndLine   int      `json:"endLine"`
	Quoted    []string `json:"quoted"`
	Text      string   `json:"text"`
	// Commit and Ticket are set only for a narrowed view.
	Commit string `json:"commit,omitempty"`
	Ticket string `json:"ticket,omitempty"`
}
