package codexsession

import "time"

// TurnModel is the model and reasoning effort of a rollout's newest turn.
type TurnModel struct {
	Model  string
	Effort string
	// At is the turn_context line's time, zero when it has none.
	At time.Time
}

// turnContextLine keeps the timestamp as text, so a bad one leaves At zero
// instead of dropping the line.
type turnContextLine struct {
	Type      string `json:"type"`
	Timestamp string `json:"timestamp"`
	Payload   struct {
		Model  string `json:"model"`
		Effort string `json:"effort"`
	} `json:"payload"`
}

// ReadTurnModel reads the newest `turn_context` line of the rollout at path.
// ok is false when the rollout has no turn yet.
func ReadTurnModel(path string) (m TurnModel, ok bool, err error) {
	err = scanLines(path, func(line turnContextLine) {
		if line.Type != "turn_context" || line.Payload.Model == "" {
			return
		}
		at, _ := time.Parse(time.RFC3339Nano, line.Timestamp)
		m, ok = TurnModel{Model: line.Payload.Model, Effort: line.Payload.Effort, At: at}, true
	})
	if err != nil {
		return TurnModel{}, false, err
	}
	return m, ok, nil
}
