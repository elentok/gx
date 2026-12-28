package codexsession

import "time"

// A plain chat can be continued from another folder while Codex keeps writing
// the same rollout, so its readers fall back to the id alone. The Queue's
// readers must not: there the folder keeps another worktree's rollout out.

// anyFolder as a cwd matches a session_meta of any folder.
const anyFolder = "*"

// chatFolder is cwd when a rollout of sessionID was launched there, else
// anyFolder.
func chatFolder(home, cwd, sessionID string) (string, error) {
	ok, err := VerifyIdentityIn(home, cwd, sessionID)
	if err != nil || ok || cwd == "" {
		return cwd, err
	}
	return anyFolder, nil
}

// ReadChatStatsIn is ReadStatsIn for a plain chat.
func ReadChatStatsIn(home, cwd, sessionID string) (Stats, bool, error) {
	folder, err := chatFolder(home, cwd, sessionID)
	if err != nil {
		return Stats{}, false, err
	}
	return ReadStatsIn(home, folder, sessionID)
}

// ChatContextTokensIn is LastContextTokensIn for a plain chat.
func ChatContextTokensIn(home, cwd, sessionID string) (int, bool, error) {
	folder, err := chatFolder(home, cwd, sessionID)
	if err != nil {
		return 0, false, err
	}
	return LastContextTokensIn(home, folder, sessionID)
}

// VerifyChatIdentityIn is VerifyIdentityIn for a plain chat.
func VerifyChatIdentityIn(home, cwd, sessionID string) (bool, error) {
	folder, err := chatFolder(home, cwd, sessionID)
	if err != nil {
		return false, err
	}
	return VerifyIdentityIn(home, folder, sessionID)
}

// LatestChatUsageIn is LatestUsageIn for a plain chat.
func LatestChatUsageIn(home, cwd, sessionID string) (UsageSample, bool, error) {
	folder, err := chatFolder(home, cwd, sessionID)
	if err != nil {
		return UsageSample{}, false, err
	}
	return LatestUsageIn(home, folder, sessionID)
}

// LastChatTurnErrorIn is LastTurnErrorIn for a plain chat.
func LastChatTurnErrorIn(home, cwd, sessionID string, switchedAt time.Time) (TurnErrorReading, bool, error) {
	folder, err := chatFolder(home, cwd, sessionID)
	if err != nil {
		return TurnErrorReading{}, false, err
	}
	return LastTurnErrorIn(home, folder, sessionID, switchedAt)
}
