package transcript

// ClaudeChat is what the chat reads of a growing Claude transcript: what
// ReadChatFrom and ReadTaskRecords give for its complete lines.
type ClaudeChat struct {
	Messages []ChatMessage
	Records  []TaskRecord
	InFlight []InFlightTool
}

// NewClaudeChatFollower follows Claude transcripts whose pasted images are saved
// in imagesDir. onLine, when set, is called for each line parsed.
func NewClaudeChatFollower(imagesDir string, onLine func()) *Follower[ClaudeChat] {
	return NewFollower(func() FollowState[ClaudeChat] {
		return &claudeChatState{chat: newChatParser(imagesDir, false), tasks: newTaskScanner(false), onLine: onLine}
	})
}

type claudeChatState struct {
	chat   *chatParser
	tasks  *taskScanner
	onLine func()
}

func (s *claudeChatState) Add(line []byte) {
	if s.onLine != nil {
		s.onLine()
	}
	s.chat.add(line)
	s.tasks.add(line)
}

func (s *claudeChatState) Snapshot() ClaudeChat {
	scan := s.tasks.scan()
	return ClaudeChat{Messages: s.chat.messages(), Records: scan.records, InFlight: scan.inFlight}
}
