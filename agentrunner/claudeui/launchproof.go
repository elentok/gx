package claudeui

import (
	"cmp"
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/transcript"
)

// NudgePrompt is the decision logged for each resend of a launch prompt.
const NudgePrompt NudgeDecision = "prompt-nudged"

// UnknownCommandMarker is the pane line claude draws for a skill its registry
// does not list (yet).
const UnknownCommandMarker = "Unknown command:"

// LaunchProof decides whether a launch command reached the agent. Its inputs
// are small funcs so a runner wires its own and a test fakes them.
//
// The proof is the session transcript: the command is delivered once the first
// user record written after the caller's pre-send count (see NewRecordSource)
// is the launch command. The pane only shortens the wait.
type LaunchProof struct {
	// FirstUser returns the content of the first user record written after
	// the caller's count taken before the first send; ok is false while there
	// is none.
	FirstUser func() (content string, ok bool, err error)
	// CheckPasted (Claude only) fails a record that wraps the command in
	// Claude Code's pasted-content tag with ErrPastedLaunch.
	CheckPasted bool
	// UnknownMarker is the pane text that says the agent does not know the
	// skill; empty means Claude's UnknownCommandMarker.
	UnknownMarker string
	// Pane returns the current pane text.
	Pane  func() (string, error)
	Now   func() time.Time
	Sleep func(time.Duration)
}

// LaunchProofCaps bound CheckLaunchDelivered: Grace is how long a missing user
// record is waited for, UnknownGrace how long the unknown-command line may
// stay on screen (a started turn can leave a stale one), Poll the wait between
// reads.
type LaunchProofCaps struct {
	Grace        time.Duration
	UnknownGrace time.Duration
	Poll         time.Duration
}

// ErrPastedLaunch means the launch command reached the transcript as pasted
// text, so the skill did not run.
var ErrPastedLaunch = fmt.Errorf("%w: the launch command was pasted as plain text and the skill did not run", agentrunner.ErrNotDelivered)

const pastedMarker = "<pasted_content"

// DefaultLaunchProofCaps wait for about 30 seconds.
var DefaultLaunchProofCaps = LaunchProofCaps{Grace: 30 * time.Second, UnknownGrace: 5 * time.Second, Poll: 500 * time.Millisecond}

// NewRecordSource returns a LaunchProof.FirstUser over the transcript that
// find locates. It counts the person records there now, so call it before the
// first send: the source then returns the first record written after that
// count. A fresh session counts 0; a resumed one keeps its old records out of
// the proof.
func NewRecordSource(find func() (path string, ok bool, err error)) func() (string, bool, error) {
	texts := personTexts(find)
	before := 0
	if old, err := texts(); err == nil {
		before = len(old)
	}
	return recordAfter(texts, before)
}

// NewFreshRecordSource is NewRecordSource for a fresh session whose prompt may
// be recorded already, as one in the launch arguments: it counts nothing now.
func NewFreshRecordSource(find func() (path string, ok bool, err error)) func() (string, bool, error) {
	return recordAfter(personTexts(find), 0)
}

// personTexts reads the person records of the transcript that find locates.
func personTexts(find func() (path string, ok bool, err error)) func() ([]string, error) {
	return func() ([]string, error) {
		path, ok, err := find()
		if err != nil || !ok {
			return nil, err
		}
		msgs, _, err := transcript.ReadChat(path, "")
		if err != nil {
			return nil, err
		}
		var out []string
		for _, m := range msgs {
			if m.Role == transcript.ChatRolePerson {
				out = append(out, recordText(m))
			}
		}
		return out, nil
	}
}

// recordText is m's text as the proof reads it: the chat reader strips the
// pasted-content wrapper, and ErrPastedLaunch depends on it.
func recordText(m transcript.ChatMessage) string {
	if !m.Pasted {
		return m.Text
	}
	return pastedMarker + ">\n" + m.Text + "\n</pasted_content>"
}

// recordAfter is the first record of texts past the first before ones.
func recordAfter(texts func() ([]string, error), before int) func() (string, bool, error) {
	return func() (string, bool, error) {
		all, err := texts()
		if err != nil || len(all) <= before {
			return "", false, err
		}
		return all[before], true, nil
	}
}

// NewSessionRecordSource is NewRecordSource for a session known by id: while
// the id is empty there is no transcript to find, and find is not called.
func NewSessionRecordSource(sessionID string, find func() (path string, ok bool, err error)) func() (string, bool, error) {
	return NewRecordSource(func() (string, bool, error) {
		if sessionID == "" {
			return "", false, nil
		}
		return find()
	})
}

func firstPerson(path string) (string, bool, error) {
	msgs, _, err := transcript.ReadChat(path, "")
	if err != nil {
		return "", false, err
	}
	for _, m := range msgs {
		if m.Role == transcript.ChatRolePerson {
			return recordText(m), true, nil
		}
	}
	return "", false, nil
}

// LaunchRecordedIn reports whether the first person record of the transcript at
// path is the launch command. known is false only when the transcript cannot be
// read; a readable one with no person message is known and not recorded (the
// session never got its task).
func LaunchRecordedIn(path, text string) (recorded, known bool, err error) {
	content, _, err := firstPerson(path)
	if err != nil {
		return false, false, err
	}
	return LaunchedBy(content, text), true, nil
}

// LaunchedBy reports whether a user record's content is the launch command:
// the command-name tag claude writes for a skill, or the typed text itself.
func LaunchedBy(content, text string) bool {
	content, text = joinCommand(content), joinCommand(text)
	name, _, _ := strings.Cut(text, " ")
	return strings.Contains(content, "<command-name>"+name+"</command-name>") ||
		strings.HasPrefix(content, text)
}

// joinCommand trims s and, for a slash command, puts one space between the name
// and its args. A transcript's chat message joins them that way, while the
// typed text may have a line break there.
func joinCommand(s string) string {
	s = strings.TrimSpace(s)
	end := strings.IndexFunc(s, unicode.IsSpace)
	if !strings.HasPrefix(s, "/") || end < 0 {
		return s
	}
	return s[:end] + " " + strings.TrimSpace(s[end:])
}

// inputBoxHolds reports whether the input box on pane shows the start of text.
// An echo or marker line outside the box does not count.
func inputBoxHolds(pane, text string) bool {
	box, ok := InputBoxRows(strings.Split(pane, "\n"))
	if !ok {
		return false
	}
	first, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	if len(first) > 20 {
		first = first[:20]
	}
	return first != "" && strings.Contains(strings.Join(box, "\n"), first)
}

// CheckLaunchDelivered returns nil once the transcript shows text as the first
// user record, and agentrunner.ErrNotDelivered when the grace ends first. It
// only reads: typing and retyping belong to deliver.Deliver. A cancelled ctx
// ends the loop within one poll with the context error, not a delivery failure.
func CheckLaunchDelivered(ctx context.Context, p LaunchProof, text string, caps LaunchProofCaps) error {
	start := p.Now()
	var unknownAt time.Time
	marker := cmp.Or(p.UnknownMarker, UnknownCommandMarker)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		content, ok, err := p.FirstUser()
		if err != nil {
			return fmt.Errorf("reading transcript: %w", err)
		}
		if ok && LaunchedBy(content, text) {
			return nil
		}
		if ok && p.CheckPasted && strings.Contains(content, pastedMarker) && strings.Contains(content, strings.TrimSpace(text)) {
			return fmt.Errorf("%w: %q", ErrPastedLaunch, text)
		}

		pane, err := p.Pane()
		if err != nil {
			return fmt.Errorf("reading pane: %w", err)
		}
		now := p.Now()
		if unknownAt.IsZero() && strings.Contains(pane, marker) {
			unknownAt = now
		}
		if !unknownAt.IsZero() && now.Sub(unknownAt) >= caps.UnknownGrace {
			return &agentrunner.UnknownCommandError{Text: text, Marker: marker}
		}
		if now.Sub(start) >= caps.Grace {
			// The command still sits in the input and never reached the
			// transcript: the pane stopped taking keys.
			if inputBoxHolds(pane, text) {
				return &HungPaneError{Screen: pane}
			}
			return fmt.Errorf("%w: %q: no user record after %s", agentrunner.ErrNotDelivered, text, caps.Grace)
		}

		p.Sleep(caps.Poll)
	}
}
