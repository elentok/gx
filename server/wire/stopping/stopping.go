// Package stopping is the wire type of a stopping epic's running tickets.
package stopping

// StoppingTicket is a ticket that still runs on a removed epic.
type StoppingTicket struct {
	Address string `json:"address"`
	Number  string `json:"number"`
	Title   string `json:"title"`
}
