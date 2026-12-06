package codexsession

import "time"

// ReadSpan returns the first and last timestamps of the rollout of sessionID
// under the Codex home, found by id alone: the worktree the session ran in may
// be gone. ok is false when no rollout has a dated session_meta of that id.
func ReadSpan(home, sessionID string) (start, end time.Time, ok bool, err error) {
	if sessionID == "" {
		return start, end, false, nil
	}
	err = walkSessionFiles(home, sessionID, func(path string) error {
		matching := false
		return scanLines(path, func(line sessionLine) {
			if line.Type == "session_meta" {
				matching = line.Payload.ID == sessionID
			}
			if !matching || line.Timestamp.IsZero() {
				return
			}
			if !ok || line.Timestamp.Before(start) {
				start = line.Timestamp
			}
			if !ok || line.Timestamp.After(end) {
				end = line.Timestamp
			}
			ok = true
		})
	})
	if err != nil {
		return time.Time{}, time.Time{}, false, err
	}
	return start, end, ok, nil
}
