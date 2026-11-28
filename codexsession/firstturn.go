package codexsession

import "time"

// FirstTurnEndAfter reads the rollout at path for the first task_complete
// stamped after at. found is false while there is none, a turn still running
// included. kind is the turn's error kind, "" for a clean completion. Lines
// with no time never count.
func FirstTurnEndAfter(path string, at time.Time) (kind string, found bool, err error) {
	err = scanLinesUntil(path, func(line sessionLine) bool {
		if line.Type != "event_msg" || line.Payload.Type != "task_complete" || !line.Timestamp.After(at) {
			return true
		}
		kind, found = errorKind(line.Payload.Error.Info), true
		return false
	})
	return kind, found, err
}
