// Package chatlink is the wire form of the web addresses of a chat.
package chatlink

// Link is one web address of a Chat session's newest conversation. Label is the
// text of its markdown link, empty for a bare address.
type Link struct {
	URL     string `json:"url"`
	Label   string `json:"label"`
	Starred bool   `json:"starred"`
}

// StarRequest is the body of POST /v1/sessions/star-link and unstar-link.
type StarRequest struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}
