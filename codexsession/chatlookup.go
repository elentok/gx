package codexsession

// ReadOption changes which rollouts a reader accepts.
type ReadOption struct{ anyFolder bool }

// OrAnyFolder is for a plain chat, which can be continued from another folder
// while Codex keeps writing the same rollout: the reader takes the rollout
// launched in the caller's folder when there is one, and otherwise matches the
// id alone. The Queue's readers must not pass it, because there the folder
// keeps another worktree's rollout out.
func OrAnyFolder() ReadOption { return ReadOption{anyFolder: true} }

// rolloutMatch is what a session_meta line must match.
type rolloutMatch struct {
	cwd, sessionID string
	anyFolder      bool
}

// matchFor decides the folder rule once for all rollout files of the id, so a
// rollout of the caller's folder wins over a later one of another folder.
func matchFor(home, cwd, sessionID string, opts []ReadOption) (rolloutMatch, error) {
	want := rolloutMatch{cwd: cwd, sessionID: sessionID}
	if !orAnyFolder(opts) {
		return want, nil
	}
	ok, err := VerifyIdentityIn(home, cwd, sessionID)
	want.anyFolder = !ok
	return want, err
}

func orAnyFolder(opts []ReadOption) bool {
	for _, o := range opts {
		if o.anyFolder {
			return true
		}
	}
	return false
}
