// Package oneofflist holds the wire types of the One-offs list. They sit in a
// package of their own because server/wire is at its size limit.
package oneofflist

import "time"

// OneOffList is every project's one-offs, newest creation time first.
// GET /v1/one-offs.
type OneOffList struct {
	OneOffs []OneOffListRow `json:"one_offs"`
}

// OneOffListStatus is what a row's ticket means to a person.
type OneOffListStatus string

const (
	OneOffListStatusRunning   OneOffListStatus = "running"
	OneOffListStatusQueued    OneOffListStatus = "queued"
	OneOffListStatusNeedsYou  OneOffListStatus = "needs-you"
	OneOffListStatusDone      OneOffListStatus = "done"
	OneOffListStatusCancelled OneOffListStatus = "cancelled"
	OneOffListStatusDraft     OneOffListStatus = "draft"
)

// OneOffListRow is one one-off ticket. Parent is the parent ticket's address,
// empty without a parent. Type is "scheduled" for a Schedule's run, else the
// ticket's own type. An unreadable file has no parent or type, its file name as
// the title and its modification time as CreatedAt; a ticket without a creation
// time has its finish time there.
type OneOffListRow struct {
	Address string           `json:"address"`
	Parent  string           `json:"parent"`
	Title   string           `json:"title"`
	Project string           `json:"project"`
	Type    string           `json:"type"`
	Status  OneOffListStatus `json:"status"`
	// SecondLine is why the row needs a person, else the first line of its Result.
	SecondLine string    `json:"second_line"`
	CreatedAt  time.Time `json:"created_at,omitzero"`
	// ElapsedTime is the recorded run time in seconds, on Done and Cancelled rows.
	ElapsedTime int `json:"elapsed_time,omitempty"`
	// ClaimedAt is the claim time of a Running row.
	ClaimedAt time.Time `json:"claimed_at,omitzero"`
}
