// Package presentationlist is the wire form of the presentation reads.
package presentationlist

import (
	"fmt"
	"net/url"
	"strconv"
	"time"
)

// EventPresentationChanged is emitted after a presentation is saved, so an open
// page of it refetches. The event's Address is the presentation's, or "" when
// the writer named none.
const EventPresentationChanged = "presentation-changed"

// DefaultListLimit is the row count of a query that names none.
const DefaultListLimit = 50

// ListQuery selects the rows of the list.
type ListQuery struct {
	// Search matches the title, the project name or the words on a slide,
	// ignoring case.
	Search string `json:"search,omitempty"`
	// Limit is the most rows returned; 0 is DefaultListLimit.
	Limit int `json:"limit,omitempty"`
}

// ChangedRequest is the body of POST /v1/presentations/changed. It is optional,
// and so is each field.
type ChangedRequest struct {
	Address string `json:"address,omitempty"`
	// SessionID is the gx session that wrote the presentation.
	SessionID string `json:"session_id,omitempty"`
}

// Values is the query's URL form, the one ParseQuery reads.
func (q ListQuery) Values() url.Values {
	v := url.Values{}
	if q.Search != "" {
		v.Set("search", q.Search)
	}
	if q.Limit != 0 {
		v.Set("limit", strconv.Itoa(q.Limit))
	}
	return v
}

// ParseQuery reads a query from the request's URL values.
func ParseQuery(v url.Values) (ListQuery, error) {
	q := ListQuery{Search: v.Get("search")}
	if raw := v.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			return ListQuery{}, fmt.Errorf("limit %q is not a positive number", raw)
		}
		q.Limit = n
	}
	return q, nil
}

// PresentationList is the rows matching a ListQuery, newest change first, ties by
// address. GET /v1/presentations.
type PresentationList struct {
	Presentations []PresentationRow `json:"presentations"`
	// Total counts every match, listed or not.
	Total int `json:"total"`
}

// PresentationRow is one presentation of the list. An unreadable one has its
// folder's name as Title, no slides counted and no FirstSlide.
type PresentationRow struct {
	Address string `json:"address"`
	Project string `json:"project"`
	Name    string `json:"name"`
	// Title is the folder's name when the file has none.
	Title      string `json:"title"`
	SlideCount int    `json:"slide_count"`
	// UpdatedAt is when slides.json last changed.
	UpdatedAt  time.Time          `json:"updated_at"`
	FirstSlide *PresentationSlide `json:"first_slide,omitempty"`
	Unreadable bool               `json:"unreadable"`
}

// Presentation is one presentation as the view draws it.
type Presentation struct {
	Address string `json:"address"`
	Project string `json:"project"`
	// Title is the folder's name when Reason is set.
	Title string `json:"title"`
	// UpdatedAt is when slides.json last changed.
	UpdatedAt time.Time           `json:"updated_at"`
	Slides    []PresentationSlide `json:"slides"`
	// Reason says why the presentation cannot be shown; "" when it can.
	Reason string `json:"reason"`
	// ChatID is the Presentation chat: the plain chat that changed it last.
	ChatID string `json:"chat_id,omitempty"`
}

// PresentationLayout is the arrangement of a slide.
type PresentationLayout string

const (
	PresentationLayoutOpening PresentationLayout = "opening"
	PresentationLayoutContent PresentationLayout = "content"
)

// PresentationSlide has a Subtitle when opening and Columns when content.
type PresentationSlide struct {
	ID       string               `json:"id"`
	Layout   PresentationLayout   `json:"layout"`
	Title    string               `json:"title"`
	Subtitle string               `json:"subtitle,omitempty"`
	Columns  [][]PresentationPart `json:"columns,omitempty"`
}

// PresentationPartType says which fields of a part are used.
type PresentationPartType string

const (
	PresentationPartTypeText    PresentationPartType = "text"
	PresentationPartTypeList    PresentationPartType = "list"
	PresentationPartTypeCards   PresentationPartType = "cards"
	PresentationPartTypeTable   PresentationPartType = "table"
	PresentationPartTypeDiagram PresentationPartType = "diagram"
	PresentationPartTypeImage   PresentationPartType = "image"
)

// PresentationPartProblem marks a part that cannot be shown as written.
type PresentationPartProblem string

const (
	// A part of an unknown type, or with broken fields: it has no Type.
	PresentationPartProblemUnknown      PresentationPartProblem = "unknown part"
	PresentationPartProblemMissingImage PresentationPartProblem = "missing image"
)

// PresentationPart is one component of a column.
type PresentationPart struct {
	ID      string                  `json:"id"`
	Type    PresentationPartType    `json:"type,omitempty"`
	Lead    string                  `json:"lead,omitempty"`
	Text    string                  `json:"text,omitempty"`
	Items   []string                `json:"items,omitempty"`
	Ordered bool                    `json:"ordered,omitempty"`
	Cards   []PresentationCard      `json:"cards,omitempty"`
	Head    []string                `json:"head,omitempty"`
	Rows    [][]string              `json:"rows,omitempty"`
	Source  string                  `json:"source,omitempty"`
	Src     string                  `json:"src,omitempty"`
	Alt     string                  `json:"alt,omitempty"`
	Caption string                  `json:"caption,omitempty"`
	Problem PresentationPartProblem `json:"problem,omitempty"`
}

// PresentationCard is one card of a cards part.
type PresentationCard struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}
