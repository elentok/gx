package ops

// StatsPins is the pinned Stats chart ids, in pin order.
type StatsPins struct {
	IDs []string `json:"ids"`
}

// StatsPinRequest pins or unpins one chart.
type StatsPinRequest struct {
	ID     string `json:"id"`
	Pinned bool   `json:"pinned"`
}
