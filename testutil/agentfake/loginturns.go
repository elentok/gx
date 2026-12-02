package agentfake

// BehaviourLoginTurns is a ticket agent whose turns read the fake login: the
// launch commits and stays busy, then ActionTurn or a later plain prompt ends
// the turn with a login error line, or finishes the ticket when the API is ok.
const BehaviourLoginTurns = "login-turns"

// ActionTurn ends the busy turn of a BehaviourLoginTurns TUI fake.
const ActionTurn = "turn"

// LoginTicketPath is the marker that holds the ticket of a login-turns session.
// --resume keeps the session id, so a relaunched fake finds it.
func LoginTicketPath(home, sessionID string) string {
	return TUIControlPath(home, sessionID) + ".login-turns"
}

// CommitOnce commits address's work unless the worktree already has it, so a
// relaunch adds no second commit.
func CommitOnce(address string) error {
	if FileExists(doneFileName(address)) {
		return nil
	}
	return commitWork(address)
}
