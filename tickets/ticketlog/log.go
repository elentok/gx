package ticketlog

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/projectlock"
	"github.com/elentok/gx/tickets/schema"
)

// Pause event types in a ticket's log.
const (
	EventPauseQuestion   = "pause.question"
	EventPauseAnswer     = "pause.answer"
	EventPausePermission = "pause.permission"
	EventPauseClosed     = "pause.closed"
	// EventPauseRepair opens a round that has no question (a repair pause).
	EventPauseRepair = "pause.repair"
	// EventPausePrompted records a prompt sent to the live agent of a pause. It
	// names the round in Question and does not end it.
	EventPausePrompted = "pause.prompted"
	// EventPauseRecommend is an investigate agent's diagnosis (Text) and one verb
	// (Choice) for the round it names in Question. It does not end the round, and
	// a later round leaves it behind.
	EventPauseRecommend = "pause.recommend"
	// EventIterationBlocked is an agent's report that Blocker blocks its ticket.
	// It belongs to no pause round.
	EventIterationBlocked = "iteration.blocked"
	// EventJudgeResult is the result (Result) the judge By submitted on a
	// follow-up. It belongs to no pause round.
	EventJudgeResult = "judge.result"
	// EventJudgeAnswer is the person's answer to the question of a judge.result:
	// the picked option (Choice) and an optional Note. It belongs to no pause round.
	EventJudgeAnswer = "judge.answer"
	// EventJudgeAttemptFailed is a failed run (Reason) of a judge ticket. It
	// belongs to no pause round.
	EventJudgeAttemptFailed = "judge.attempt_failed"
	// EventMockApproval backs one "## Mock approvals" line: Summary is the
	// difference it approves, Note the citation. Question is the answered
	// question's seq, 0 for a citation made before the build. It belongs to no
	// pause round.
	EventMockApproval = "mock.approval"
	// EventMockCopy backs one "## Mock approvals" line copied from another
	// ticket: Summary and Note are the line's, SourceTicket and SourceSeq name the
	// event it was copied from.
	EventMockCopy = "mock.copy"
)

// Round-end sources: who ended the round.
const (
	SourceWeb = "web"
	SourceTUI = "tui"
	SourceCLI = "cli"
	SourceGx  = "gx"
)

// Round-end hows: what ended the round.
const (
	HowAnswer      = "answer"
	HowResume      = "resume"
	HowStartOver   = "start-over"
	HowManualMerge = "manual-merge"
	HowRelaunch    = "relaunch"
	HowCancel      = "cancel"
	HowAuto        = "auto"
)

const (
	// MaxLogTextChars caps every free-text field of a log event.
	MaxLogTextChars = 4000
	// MaxLogSummaryChars caps a pause.question summary. It is above the 120 of
	// an agent's own question because a gx reason used as the headline (the
	// login retries pause) is whole.
	MaxLogSummaryChars = 160
)

// PermissionShown is what the person saw when a permission prompt paused the ticket.
type PermissionShown struct {
	RequestID   string `json:"request_id,omitempty"`
	Tool        string `json:"tool,omitempty"`
	Input       string `json:"input,omitempty"`
	Dialog      string `json:"dialog,omitempty"`
	Description string `json:"description,omitempty"`
	Truncated   bool   `json:"truncated,omitempty"`
}

// LogEvent is one line of a ticket's "<NN-slug>.jsonl" log. Which fields apply
// depends on Type; the rest stay empty and are omitted from the line.
type LogEvent struct {
	Seq  int       `json:"seq"`
	TS   time.Time `json:"ts"`
	Type string    `json:"type"`

	// pause.question
	By        string `json:"by,omitempty"`
	Session   string `json:"session,omitempty"`
	PauseKind string `json:"pause_kind,omitempty"`
	Summary   string `json:"summary,omitempty"`
	Text      string `json:"text,omitempty"`
	Block     string `json:"block,omitempty"`
	Handoff   string `json:"handoff,omitempty"`
	// Pictures are kept for a question that removes a part of a mock.
	Pictures *QuestionPictures `json:"pictures,omitempty"`

	// LegacyKind is the old spelling of PauseKind. readLog moves it into
	// PauseKind, so it is empty on every event a caller sees.
	LegacyKind string `json:"park_kind,omitempty"`

	// pause.answer, pause.permission and pause.closed
	Question int    `json:"question,omitempty"`
	Source   string `json:"source,omitempty"`
	Choice   string `json:"choice,omitempty"`
	Note     string `json:"note,omitempty"`
	// Huh marks a pause.answer sent as Huh?: the person could not follow the question.
	Huh      bool             `json:"huh,omitempty"`
	Decision string           `json:"decision,omitempty"`
	Shown    *PermissionShown `json:"shown,omitempty"`
	Reason   string           `json:"reason,omitempty"`
	Base     string           `json:"base,omitempty"`
	// How is what ended the round (a How* constant); Source says who did it.
	How string `json:"how,omitempty"`

	// iteration.blocked: the blocking ticket's address
	Blocker string `json:"blocker,omitempty"`

	// mock.approval, mock.copy: the values of the approved difference
	MockValue  string `json:"mock_value,omitempty"`
	BuiltValue string `json:"built_value,omitempty"`

	// mock.copy: the event copied from
	SourceTicket string `json:"source_ticket,omitempty"`
	SourceSeq    int    `json:"source_seq,omitempty"`

	// judge.result: the whole submitted result. It is not clipped to
	// MaxLogTextChars, as drafted ticket parts are longer.
	Result json.RawMessage `json:"result,omitempty"`
}

// ClipLogText cuts text to MaxLogTextChars and says whether it cut anything.
func ClipLogText(text string) (string, bool) {
	clipped := ClipRunes(text, MaxLogTextChars)
	return clipped, clipped != text
}

// ClipRunes cuts s to at most n runes.
func ClipRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// LogPath is the log beside the ticket file at ticketPath.
func LogPath(ticketPath string) string {
	return strings.TrimSuffix(ticketPath, ".md") + ".jsonl"
}

// AppendLog adds ev to the log of the ticket at ticketPath. Under the ticket
// lock it assigns Seq as the last seq plus one, stamps TS when zero, drops a
// torn last line left by a crashed writer, and writes the whole line in one
// write() on an O_APPEND file. It returns the event as written.
func AppendLog(ticketPath string, ev LogEvent) (LogEvent, error) {
	return AppendLogIf(ticketPath, ev, nil)
}

// AppendLogIf is AppendLog with a guard that sees the existing events under the
// ticket lock. A guard error writes nothing and is returned as is, so a
// check-then-append cannot race another writer.
func AppendLogIf(ticketPath string, ev LogEvent, guard func([]LogEvent) error) (LogEvent, error) {
	return appendLogWith(ticketPath, func(evs []LogEvent) (LogEvent, error) {
		if guard != nil {
			if err := guard(evs); err != nil {
				return LogEvent{}, err
			}
		}
		return ev, nil
	})
}

// AppendLogFrom appends the event mk builds from the existing events, all under
// the ticket lock. An error from mk writes nothing and is returned as is.
func AppendLogFrom(ticketPath string, mk func([]LogEvent) (LogEvent, error)) (LogEvent, error) {
	return appendLogWith(ticketPath, mk)
}

// AppendLogInner is AppendLog without the project's migration lock, for
// migration steps, which run while their migration holds it exclusive.
func AppendLogInner(ticketPath string, ev LogEvent) (LogEvent, error) {
	return appendLogInner(ticketPath, func([]LogEvent) (LogEvent, error) { return ev, nil })
}

// appendLogWith appends the event mk builds from the existing events, all under
// the project's shared migration lock and the ticket lock.
func appendLogWith(ticketPath string, mk func([]LogEvent) (LogEvent, error)) (LogEvent, error) {
	unlockProject, err := projectlock.Shared(ticketPath)
	if err != nil {
		return LogEvent{}, err
	}
	defer unlockProject()
	return appendLogInner(ticketPath, mk)
}

// appendLogInner is appendLogWith without the migration lock.
func appendLogInner(ticketPath string, mk func([]LogEvent) (LogEvent, error)) (LogEvent, error) {
	unlock, err := schema.LockTicket(ticketPath)
	if err != nil {
		return LogEvent{}, err
	}
	defer unlock()

	logPath := LogPath(ticketPath)
	events, validLen, err := readLog(logPath)
	if err != nil {
		return LogEvent{}, err
	}
	ev, err := mk(events)
	if err != nil {
		return LogEvent{}, err
	}
	if err := validateLogEvent(ev); err != nil {
		return LogEvent{}, err
	}
	if err := os.Truncate(logPath, validLen); err != nil && !os.IsNotExist(err) {
		return LogEvent{}, fmt.Errorf("trimming torn line of %s: %w", logPath, err)
	}

	ev.Seq = 1
	if n := len(events); n > 0 {
		ev.Seq = events[n-1].Seq + 1
	}
	if ev.TS.IsZero() {
		ev.TS = time.Now().UTC()
	}

	line, err := json.Marshal(ev)
	if err != nil {
		return LogEvent{}, err
	}
	line = append(line, '\n')

	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return LogEvent{}, err
	}
	defer f.Close()
	if _, err := f.Write(line); err != nil {
		return LogEvent{}, fmt.Errorf("appending to %s: %w", logPath, err)
	}
	return ev, nil
}

// ReadLog returns the events of the ticket's log in order. A missing log is
// empty. An unparseable last line without a trailing newline is a torn write
// and is skipped; any other unparseable line is an error naming the line.
func ReadLog(ticketPath string) ([]LogEvent, error) {
	events, _, err := readLog(LogPath(ticketPath))
	return events, err
}

// readLog also returns the byte length of the intact prefix, so a writer can
// cut a torn tail off.
func readLog(logPath string) ([]LogEvent, int64, error) {
	data, err := os.ReadFile(logPath)
	if os.IsNotExist(err) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}

	var evs []LogEvent
	var validLen int64
	for lineNo, rest := 1, data; len(rest) > 0; lineNo++ {
		line := rest
		terminated := false
		if i := bytes.IndexByte(rest, '\n'); i >= 0 {
			line, rest, terminated = rest[:i], rest[i+1:], true
		} else {
			rest = nil
		}

		var ev LogEvent
		if err := json.Unmarshal(line, &ev); err != nil {
			if !terminated {
				break
			}
			return nil, 0, fmt.Errorf("%s line %d: malformed event: %w", logPath, lineNo, err)
		}
		ev.Type = events.CurrentLogType(ev.Type)
		if ev.PauseKind == "" {
			ev.PauseKind = ev.LegacyKind
		}
		ev.LegacyKind = ""
		evs = append(evs, ev)
		validLen += int64(len(line))
		if terminated {
			validLen++
		}
	}
	return evs, validLen, nil
}

func validateLogEvent(ev LogEvent) error {
	if ev.Type == "" {
		return fmt.Errorf("log event has no type")
	}
	if n := utf8.RuneCountInString(ev.Summary); n > MaxLogSummaryChars {
		return fmt.Errorf("summary is %d characters, max %d", n, MaxLogSummaryChars)
	}
	texts := map[string]string{
		"text": ev.Text, "handoff": ev.Handoff, "block": ev.Block, "note": ev.Note,
	}
	if s := ev.Shown; s != nil {
		texts["shown.input"] = s.Input
		texts["shown.dialog"] = s.Dialog
		texts["shown.description"] = s.Description
	}
	for name, text := range texts {
		if n := utf8.RuneCountInString(text); n > MaxLogTextChars {
			return fmt.Errorf("%s is %d characters, max %d", name, n, MaxLogTextChars)
		}
	}
	if ev.Type == EventPauseQuestion && ev.By == "agent" && ev.Handoff == "" {
		return fmt.Errorf("pause.question by agent needs a handoff")
	}
	if ev.Type == EventMockApproval && (ev.Summary == "" || ev.Note == "") {
		return fmt.Errorf("%s needs a summary and a note", EventMockApproval)
	}
	if ev.Type == EventMockCopy && (ev.Summary == "" || ev.Note == "" || ev.SourceTicket == "" || ev.SourceSeq <= 0) {
		return fmt.Errorf("%s needs a summary, a note and its source ticket and event", EventMockCopy)
	}
	return nil
}

var errNoOpenQuestion = errors.New("no open question")

// CloseOpenQuestion writes pause.closed{question, reason} for the ticket's open
// question, for a path that leaves the paused state without a person's answer. A
// ticket with no open question (a pre-migration one) gets no write and no error.
func CloseOpenQuestion(ticketPath, reason string) error {
	_, err := appendLogWith(ticketPath, func(evs []LogEvent) (LogEvent, error) {
		open := OpenQuestion(evs)
		if open == nil {
			return LogEvent{}, errNoOpenQuestion
		}
		return LogEvent{Type: EventPauseClosed, Question: open.Seq, Reason: reason}, nil
	})
	if errors.Is(err, errNoOpenQuestion) {
		return nil
	}
	return err
}

// EndOpenRound writes pause.closed{question, source, how} for the latest round
// (question or repair) that has no end. A ticket with no open round gets no
// write and no error.
func EndOpenRound(ticketPath, source, how, reason string) error {
	_, err := appendLogWith(ticketPath, func(evs []LogEvent) (LogEvent, error) {
		rounds := AllRounds(evs)
		n := len(rounds)
		if n == 0 || rounds[n-1].End != nil {
			return LogEvent{}, errNoOpenQuestion
		}
		return LogEvent{
			Type: EventPauseClosed, Question: rounds[n-1].Question.Seq,
			Source: source, How: how, Reason: reason,
		}, nil
	})
	if errors.Is(err, errNoOpenQuestion) {
		return nil
	}
	return err
}

// PromptOpenRound writes pause.prompted{question, source} for the latest round
// that has no end, leaving the round open. A ticket with no open round gets no
// write and no error.
func PromptOpenRound(ticketPath, source string) error {
	_, err := appendLogWith(ticketPath, func(evs []LogEvent) (LogEvent, error) {
		open := OpenRound(evs)
		if open == nil {
			return LogEvent{}, errNoOpenQuestion
		}
		return LogEvent{Type: EventPausePrompted, Question: open.Seq, Source: source}, nil
	})
	if errors.Is(err, errNoOpenQuestion) {
		return nil
	}
	return err
}

// RecommendOpenRound writes pause.recommend{question, choice: verb, text:
// diagnosis} for the latest round that has no end. It reports false, writing
// nothing, when no round is open.
func RecommendOpenRound(ticketPath, verb, diagnosis string) (bool, error) {
	text, _ := ClipLogText(diagnosis)
	_, err := appendLogWith(ticketPath, func(evs []LogEvent) (LogEvent, error) {
		open := OpenRound(evs)
		if open == nil {
			return LogEvent{}, errNoOpenQuestion
		}
		return LogEvent{Type: EventPauseRecommend, Question: open.Seq, Choice: verb, Text: text, Source: SourceCLI}, nil
	})
	if errors.Is(err, errNoOpenQuestion) {
		return false, nil
	}
	return err == nil, err
}

// RecommendationOf is the latest pause.recommend naming the open round, or nil:
// a round that ended, or a newer one, leaves older recommendations behind.
func RecommendationOf(events []LogEvent) *LogEvent {
	open := OpenRound(events)
	if open == nil {
		return nil
	}
	var rec *LogEvent
	for i := range events {
		if events[i].Type == EventPauseRecommend && events[i].Question == open.Seq {
			rec = &events[i]
		}
	}
	return rec
}

// LastPrompt is the time of the latest pause.prompted naming round question, or
// the zero time with none.
func LastPrompt(events []LogEvent, question int) time.Time {
	var at time.Time
	for _, ev := range events {
		if ev.Type == EventPausePrompted && ev.Question == question {
			at = ev.TS
		}
	}
	return at
}

// PauseRound is the event that opened a round and the event that ended it, if any.
type PauseRound struct {
	// Question is the pause.question, or the pause.repair of a round with no question.
	Question LogEvent
	// End is the pause.answer or pause.closed naming Question, nil while open.
	End *LogEvent
}

// Rounds is AllRounds without the repair rounds: the rounds that asked a question.
func Rounds(events []LogEvent) []PauseRound {
	var rounds []PauseRound
	for _, r := range AllRounds(events) {
		if r.Question.Type == EventPauseQuestion {
			rounds = append(rounds, r)
		}
	}
	return rounds
}

// AllRounds pairs each pause.question and pause.repair with the pause.answer or
// pause.closed that names its seq. Other events (pause.permission) belong to no
// round.
func AllRounds(events []LogEvent) []PauseRound {
	var rounds []PauseRound
	bySeq := map[int]int{}
	for _, ev := range events {
		switch ev.Type {
		case EventPauseQuestion, EventPauseRepair:
			bySeq[ev.Seq] = len(rounds)
			rounds = append(rounds, PauseRound{Question: ev})
		case EventPauseAnswer, EventPauseClosed:
			i, ok := bySeq[ev.Question]
			if ok && rounds[i].End == nil {
				end := ev
				rounds[i].End = &end
			}
		}
	}
	return rounds
}

// OpenRound is the opening event (pause.question or pause.repair) of the latest
// round with neither an answer nor a close, or nil. Unlike OpenQuestion it also
// sees repair rounds.
func OpenRound(events []LogEvent) *LogEvent {
	rounds := AllRounds(events)
	if n := len(rounds); n > 0 && rounds[n-1].End == nil {
		r := rounds[n-1].Question
		return &r
	}
	return nil
}

// OpenQuestion is the latest pause.question with neither an answer nor a close,
// or nil.
func OpenQuestion(events []LogEvent) *LogEvent {
	rounds := Rounds(events)
	if n := len(rounds); n > 0 && rounds[n-1].End == nil {
		q := rounds[n-1].Question
		return &q
	}
	return nil
}
