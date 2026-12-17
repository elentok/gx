package wire

// ProjectInfo is one project in the /v1/projects payload.
type ProjectInfo struct {
	Name    string         `json:"name"`
	Repo    string         `json:"repo,omitempty"`
	VCS     string         `json:"vcs,omitempty"`
	BuiltIn bool           `json:"built_in,omitempty"` // made by gx itself (scratch, a VCS-less outbox)
	Tickets map[string]int `json:"tickets"`            // ticket counts by status
}
