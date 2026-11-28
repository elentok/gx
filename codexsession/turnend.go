package codexsession

// TurnEnded reports whether the rollout at path ended its turn: a task_complete
// event follows the last visible (user or assistant) message.
func TurnEnded(path string) (bool, error) {
	ended := false
	err := scanLines(path, func(line rolloutLine) {
		switch {
		case line.Type == "response_item" && line.Payload.Type == "message":
			ended = false
		case line.Type == "event_msg" && line.Payload.Type == "task_complete":
			ended = true
		}
	})
	return ended, err
}
