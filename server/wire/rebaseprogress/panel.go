package rebaseprogress

// The states of a RebasePanel step.
const (
	StepDone       = "done"
	StepRunning    = "running"
	StepPending    = "pending"
	StepFailed     = "failed"
	StepNotStarted = "not_started"
)

// The states of a RebasePanel.
const (
	PanelRunning = "running"
	// PanelFailed waits on the Person; once they give up on it, it is abandoned.
	PanelFailed    = "failed"
	PanelFinished  = "finished"
	PanelAbandoned = "abandoned"
)

// RebasePanel is the steps panel of the running or last rebase onto main.
type RebasePanel struct {
	State string `json:"state"`
	// Title is set once no rebase runs or waits on the Person.
	Title string `json:"title,omitempty"`
	// Status is the status line; empty once Title is set.
	Status string            `json:"status,omitempty"`
	Steps  []RebasePanelStep `json:"steps"`
	// TicketLabels are the ticket row labels by ticket id.
	TicketLabels map[string]string `json:"ticket_labels,omitempty"`
	// PushAgain is set while the push is refused: "Push again" follows the steps.
	PushAgain bool `json:"push_again,omitempty"`
}

// RebasePanelStep is one line of a RebasePanel.
type RebasePanelStep struct {
	Title   string `json:"title"`
	State   string `json:"state"`
	SubLine string `json:"sub_line,omitempty"`
}
