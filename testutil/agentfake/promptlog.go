package agentfake

import "encoding/json"

// PromptRecord is one prompt a fake session received at idle: the session id
// it was started or resumed with, its working directory and the text.
type PromptRecord struct {
	Cwd     string `json:"cwd"`
	Text    string `json:"text"`
	Session string `json:"session"`
}

// AppendPrompt adds r to the prompt log at path (TUIPromptLogEnv).
func AppendPrompt(path string, r PromptRecord) error { return appendJSONLine(path, r) }

// ReadPromptLog is every prompt in the log at path, in order. The first
// record of a session is its first prompt.
func ReadPromptLog(path string) ([]PromptRecord, error) {
	var out []PromptRecord
	err := readJSONLines(path, func(raw []byte) error {
		var r PromptRecord
		if err := json.Unmarshal(raw, &r); err != nil {
			return err
		}
		out = append(out, r)
		return nil
	})
	return out, err
}
