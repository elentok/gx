// Package oneofflist holds the wire types of the One-offs list. They sit in a
// package of their own because server/wire is at its size limit.
package oneofflist

import (
	"fmt"
	"net/url"
	"strconv"
	"time"
)

// DefaultLimit is the page size of a query that names none.
const DefaultLimit = 50

// Query selects a page of one-offs. Values of one filter combine with OR; the
// search and the filters combine with AND.
type Query struct {
	// Search matches the title or the Result section, ignoring case.
	Search   string   `json:"search,omitempty"`
	Projects []string `json:"projects,omitempty"`
	Types    []string `json:"types,omitempty"`
	Statuses []string `json:"statuses,omitempty"`
	// Limit is the row count the page reaches before it ends; 0 is DefaultLimit.
	Limit int `json:"limit,omitempty"`
}

// Values is the query's URL form, the one ParseQuery reads.
func (q Query) Values() url.Values {
	v := url.Values{"project": q.Projects, "type": q.Types, "status": q.Statuses}
	if q.Search != "" {
		v.Set("search", q.Search)
	}
	if q.Limit != 0 {
		v.Set("limit", strconv.Itoa(q.Limit))
	}
	return v
}

// ParseQuery reads a query from the request's URL values.
func ParseQuery(v url.Values) (Query, error) {
	q := Query{Search: v.Get("search"), Projects: v["project"], Types: v["type"], Statuses: v["status"]}
	if raw := v.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			return Query{}, fmt.Errorf("limit %q is not a positive number", raw)
		}
		q.Limit = n
	}
	return q, nil
}

// OneOffList is a page of the one-offs matching a Query, in family order: roots
// newest first, each followed by its matching descendants, siblings oldest first.
// A page ends only between families, so it may hold more rows than the limit.
// GET /v1/one-offs.
type OneOffList struct {
	OneOffs []OneOffListRow `json:"one_offs"`
	// Total counts every match, on the page or not.
	Total int `json:"total"`
	// Projects and Types are those present among all one-offs, whatever the query.
	Projects []string `json:"projects"`
	Types    []string `json:"types"`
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
