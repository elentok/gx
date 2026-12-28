package codexsession

import (
	"encoding/json"

	"github.com/elentok/gx/costfigures"
	"github.com/elentok/gx/transcript"
)

// FollowedChat is what ReadChat and ReadRollout give for a rollout's complete
// lines.
type FollowedChat struct {
	Chat
	Rollout
}

// NewChatFollower follows Codex rollouts whose pasted images are found as
// images says. execShape says whether a cli_version writes the exec shape that
// task records need. onLine, when set, is called for each line parsed.
func NewChatFollower(images transcript.Images, execShape func(version string) bool, onLine func()) *transcript.Follower[FollowedChat] {
	return transcript.NewFollower(func() transcript.FollowState[FollowedChat] {
		return &chatState{
			chat:      newChatParser(images, chatOpts{}),
			plain:     newScanner(false, nil),
			shaped:    newScanner(true, nil),
			execShape: execShape,
			onLine:    onLine,
		}
	})
}

// chatState keeps a scanner for each answer of execShape: a full read applies
// the last session_meta version to every line, and that version can arrive late.
type chatState struct {
	chat          *chatParser
	plain, shaped *scanner
	execShape     func(version string) bool
	onLine        func()
}

func (s *chatState) Add(raw []byte) {
	if s.onLine != nil {
		s.onLine()
	}
	line, ok := s.chat.add(raw)
	if !ok {
		return
	}
	s.plain.add(line, raw)
	s.shaped.add(line, raw)
}

func (s *chatState) Snapshot() FollowedChat {
	chat := s.chat.snapshot()
	scan := s.plain
	if s.execShape(chat.Version) {
		scan = s.shaped
	}
	return FollowedChat{Chat: chat, Rollout: scan.rollout()}
}

// NewUsageFollower follows the usage totals of Codex rollouts: what
// ReadContextUsage gives, without its line size limit. A price function adds
// an estimated cost for the requests reported by the rollout.
func NewUsageFollower(priceRequest func(Request) costfigures.ReplyCost) *transcript.Follower[ContextUsage] {
	return transcript.NewFollower(func() transcript.FollowState[ContextUsage] {
		return &followedUsage{usageState{priceRequest: priceRequest}}
	})
}

type followedUsage struct{ usageState }

func (s *followedUsage) Add(raw []byte) {
	var line usageLine
	if json.Unmarshal(raw, &line) != nil {
		return
	}
	s.add(line)
}

// Snapshot is a value copy: add replaces the token pointers, never writes
// through them.
func (s *followedUsage) Snapshot() ContextUsage { return s.result }
