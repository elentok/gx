// Package statsdesigns is the wire shape of the stats Design section.
package statsdesigns

// StatsDesigns is the Design section: the finished Designs of the range and
// the medians over them. A value with no source is absent, and a median skips
// it.
type StatsDesigns struct {
	Rows []StatsDesignRow `json:"rows"`
	// Medians are over the rows that have a gx version.
	Medians StatsDesignValues `json:"medians"`
	// WriterMedians are over every ticket writer of those rows.
	WriterMedians StatsDesignWriter `json:"writer_medians"`
	// BeforeChange is what the medians are compared with.
	BeforeChange StatsDesignBaseline `json:"before_change"`
}

// StatsDesignBaseline is the medians over the Designs from before the change
// that ran writer subagents, of any day: with the day range it would leave the
// page.
type StatsDesignBaseline struct {
	Designs       int               `json:"designs"`
	Medians       StatsDesignValues `json:"medians"`
	WriterMedians StatsDesignWriter `json:"writer_medians"`
}

// StatsDesignRow is one Design.
type StatsDesignRow struct {
	Project   string `json:"project"`
	Map       string `json:"map"`
	GxVersion string `json:"gx_version,omitempty"`
	// BeforeChange marks a Design with no gx version.
	BeforeChange bool                `json:"before_change,omitempty"`
	Values       StatsDesignValues   `json:"values"`
	Writers      []StatsDesignWriter `json:"writers,omitempty"`
}

// StatsDesignValues are the numbers a Design and the medians share.
type StatsDesignValues struct {
	// PublishedTickets counts the tickets the Design published to its -impl
	// epic; the two per-ticket values divide the Design's steps by it.
	PublishedTickets *float64 `json:"published_tickets,omitempty"`
	SecondsPerTicket *float64 `json:"seconds_per_ticket,omitempty"`
	CostPerTicket    *float64 `json:"cost_per_ticket,omitempty"`

	Spec          StatsDesignStep `json:"spec"`
	ClaimCheck    StatsDesignStep `json:"claim_check"`
	Review        StatsDesignStep `json:"review"`
	TicketWriting StatsDesignStep `json:"ticket_writing"`

	Faults  StatsDesignFaults  `json:"faults"`
	Quality StatsDesignQuality `json:"quality"`
}

// StatsDesignStep is one Design step's active time, cost and tokens.
type StatsDesignStep struct {
	Seconds *float64 `json:"seconds,omitempty"`
	Cost    *float64 `json:"cost,omitempty"`
	Tokens  *float64 `json:"tokens,omitempty"`
}

// StatsDesignWriter is one ticket writer. Writer is its number, and absent in
// the medians.
type StatsDesignWriter struct {
	Writer      int      `json:"writer,omitempty"`
	Tickets     *float64 `json:"tickets,omitempty"`
	Seconds     *float64 `json:"seconds,omitempty"`
	Cost        *float64 `json:"cost,omitempty"`
	PeakContext *float64 `json:"peak_context,omitempty"`
	ToolCalls   *float64 `json:"tool_calls,omitempty"`
}

// StatsDesignFaults counts what went wrong in the process.
type StatsDesignFaults struct {
	FailedWriters    *float64 `json:"failed_writers,omitempty"`
	RestartedWriters *float64 `json:"restarted_writers,omitempty"`
	RefusedHandIns   *float64 `json:"refused_hand_ins,omitempty"`
	SpecRedrafts     *float64 `json:"spec_redrafts,omitempty"`
	ReviewFindings   *float64 `json:"review_findings,omitempty"`
	ScopeFindings    *float64 `json:"scope_findings,omitempty"`
	WrongClaims      *float64 `json:"wrong_claims,omitempty"`
}

// StatsDesignQuality is how the building of the -impl tickets went. The shares
// are 0 to 1, over the done implementation tickets.
type StatsDesignQuality struct {
	PausedShare    *float64 `json:"paused_share,omitempty"`
	DeviationShare *float64 `json:"deviation_share,omitempty"`
	OverrunShare   *float64 `json:"overrun_share,omitempty"`
	// FixesPerTicket is code-review fix tickets per implementation ticket.
	FixesPerTicket     *float64 `json:"fixes_per_ticket,omitempty"`
	BuildCostPerTicket *float64 `json:"build_cost_per_ticket,omitempty"`
}
