package schema

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// ticketYAML is the on-disk YAML shape of a ticket's frontmatter block —
// separate from Ticket so the wire format (plain strings/slices) can diverge
// from the typed in-memory representation (TicketID, Status, etc.) without
// yaml struct tags leaking into schema's public API.
type ticketYAML struct {
	ID                    string            `yaml:"id"`
	Status                string            `yaml:"status"`
	BlockedBy             []string          `yaml:"blocked_by,omitempty"`
	Parent                string            `yaml:"parent,omitempty"`
	Type                  string            `yaml:"type"`
	ExpectedContextWindow int               `yaml:"expected_context_window,omitempty"`
	ActualContextWindow   int               `yaml:"actual_context_window,omitempty"`
	PrefixTokens          int               `yaml:"prefix_tokens,omitempty"`
	ElapsedTime           int               `yaml:"elapsed_time,omitempty"`
	ActualCost            float64           `yaml:"actual_cost,omitempty"`
	ModelCosts            ModelCosts        `yaml:"model_costs,omitempty"`
	Compactions           int               `yaml:"compactions,omitempty"`
	Commitless            bool              `yaml:"commitless,omitempty"`
	BehaviourChanged      string            `yaml:"behaviour_changed,omitempty"`
	Notify                bool              `yaml:"notify,omitempty"`
	Manual                bool              `yaml:"manual,omitempty"`
	Recover               *bool             `yaml:"recover,omitempty"`
	SkipJudgePace         bool              `yaml:"skip_judge_pace,omitempty"`
	Unique                string            `yaml:"unique,omitempty"`
	ScheduledFor          time.Time         `yaml:"scheduled_for,omitempty"`
	Agent                 string            `yaml:"agent,omitempty"`
	ModelRan              string            `yaml:"model_ran,omitempty"`
	ModelExpected         string            `yaml:"model_expected,omitempty"`
	TierOverride          string            `yaml:"tier_override,omitempty"`
	LongTicketTurns       int               `yaml:"long_ticket_turns,omitempty"`
	SessionIDs            []string          `yaml:"session_ids,omitempty"`
	IterationStatus       string            `yaml:"iteration_status,omitempty"`
	IterationFinishedAt   time.Time         `yaml:"iteration_finished_at,omitempty"`
	ClaimedAt             time.Time         `yaml:"claimed_at,omitempty"`
	DoneAt                time.Time         `yaml:"done_at,omitempty"`
	CompletedAt           time.Time         `yaml:"completed_at,omitempty"`
	LegacyKind            string            `yaml:"park_kind,omitempty"`
	PauseReason           string            `yaml:"pause_reason,omitempty"`
	Mutes                 []MuteRecord      `yaml:"mutes,omitempty"`
	Base                  string            `yaml:"base,omitempty"`
	ResolvedBase          string            `yaml:"resolved_base,omitempty"`
	Category              string            `yaml:"category,omitempty"`
	ExportedAt            time.Time         `yaml:"exported_at,omitempty"`
	CreatedAt             time.Time         `yaml:"created_at,omitempty"`
	OriginalAddress       OriginalAddresses `yaml:"original_address,omitempty"`
	CancelledAt           time.Time         `yaml:"cancelled_at,omitempty"`
	TotalTokens           *int64            `yaml:"total_tokens,omitempty"`
	HadCodex              bool              `yaml:"had_codex,omitempty"`
	Friction              *FrictionSummary  `yaml:"friction,omitempty"`
	Launch                []LaunchStamp     `yaml:"launch,omitempty"`
	JudgeState            string            `yaml:"judge_state,omitempty"`
	JudgeResult           string            `yaml:"judge_result,omitempty"`
	JudgeCommit           string            `yaml:"judge_commit,omitempty"`
	PlainEstimate         int               `yaml:"plain_estimate,omitempty"`
	ConvertedSize         int               `yaml:"converted_size,omitempty"`
	Files                 []string          `yaml:"files,omitempty"`
	SourceEpics           []string          `yaml:"source_epics,omitempty"`
	CurrentJudge          string            `yaml:"current_judge,omitempty"`
	JudgeHarness          string            `yaml:"judge_harness,omitempty"`
	UrgentMark            UrgentMark        `yaml:"urgent_mark,omitempty"`

	// Children is the retired field, declared here and nowhere else: the wire
	// struct is the only place that has to recognize it (yaml.v3 silently
	// ignores a key with no matching struct field, so a `children:` line would
	// otherwise parse as if it weren't there at all), while Ticket stays free
	// of it so nothing downstream can read or write it. Typed as a raw node
	// rather than []string so presence is what registers, whatever shape the
	// value has — a scalar or an empty list is the same retired shape as a
	// populated list. omitempty keeps a zero node out of anything marshaled
	// back.
	Children yaml.Node `yaml:"children,omitempty"`

	// LegacyFinishedAt is the pre-rename key for IterationFinishedAt. Reads
	// fall back to it so an unmigrated ticket keeps working; writes never
	// emit it (zero is omitted), so `gx tickets migrate` is just a re-marshal.
	LegacyFinishedAt time.Time `yaml:"finished_at,omitempty"`
}

// hasLegacyFinishedAt reports whether the frontmatter still used the
// pre-rename `finished_at` key.
func (w ticketYAML) hasLegacyFinishedAt() bool { return !w.LegacyFinishedAt.IsZero() }

// hasChildren reports whether the frontmatter carried a `children:` key at
// all. An absent key leaves the node at its zero value, the one kind YAML
// never produces for a value that was actually present.
func (w ticketYAML) hasChildren() bool { return w.Children.Kind != 0 }

func (w ticketYAML) toTicket() Ticket {
	t := Ticket{
		ID:                    TicketID(w.ID),
		Status:                Status(w.Status),
		BlockedBy:             stringsToIDs(w.BlockedBy),
		Type:                  TicketType(w.Type),
		ExpectedContextWindow: w.ExpectedContextWindow,
		ActualContextWindow:   w.ActualContextWindow,
		PrefixTokens:          w.PrefixTokens,
		ElapsedTime:           w.ElapsedTime,
		ActualCost:            w.ActualCost,
		ModelCosts:            w.ModelCosts,
		Compactions:           w.Compactions,
		Commitless:            w.Commitless,
		BehaviourChanged:      w.BehaviourChanged,
		Notify:                w.Notify,
		Manual:                w.Manual,
		NoRecover:             w.Recover != nil && !*w.Recover,
		SkipJudgePace:         w.SkipJudgePace,
		Unique:                w.Unique,
		ScheduledFor:          w.ScheduledFor,
		Agent:                 w.Agent,
		ModelRan:              w.ModelRan,
		ModelExpected:         w.ModelExpected,
		TierOverride:          w.TierOverride,
		LongTicketTurns:       w.LongTicketTurns,
		SessionIDs:            copyStrings(w.SessionIDs),
		IterationStatus:       normalizeIterationStatus(IterationStatus(w.IterationStatus)),
		IterationFinishedAt:   w.IterationFinishedAt,
		ClaimedAt:             w.ClaimedAt,
		DoneAt:                w.DoneAt,
		CompletedAt:           w.CompletedAt,
		PauseKind:             PauseKind(w.LegacyKind),
		PauseReason:           PauseReason(w.PauseReason),
		Mutes:                 copyMutes(w.Mutes),
		Base:                  w.Base,
		ResolvedBase:          w.ResolvedBase,
		Category:              Category(w.Category),
		ExportedAt:            w.ExportedAt,
		CreatedAt:             w.CreatedAt,
		OriginalAddress:       w.OriginalAddress,
		CancelledAt:           w.CancelledAt,
		TotalTokens:           w.TotalTokens,
		HadCodex:              w.HadCodex,
		Friction:              w.Friction,
		Launch:                w.Launch,
		JudgeState:            JudgeState(w.JudgeState),
		JudgeResult:           JudgeResult(w.JudgeResult),
		JudgeCommit:           w.JudgeCommit,
		PlainEstimate:         w.PlainEstimate,
		ConvertedSize:         w.ConvertedSize,
		Files:                 copyStrings(w.Files),
		SourceEpics:           copyStrings(w.SourceEpics),
		CurrentJudge:          w.CurrentJudge,
		JudgeHarness:          w.JudgeHarness,
		UrgentMark:            w.UrgentMark,
	}
	if t.IterationFinishedAt.IsZero() {
		t.IterationFinishedAt = w.LegacyFinishedAt
	}
	if w.Parent != "" {
		id := TicketID(w.Parent)
		t.Parent = &id
	}
	return t
}

func ticketToYAML(t Ticket) ticketYAML {
	w := ticketYAML{
		ID:                    string(t.ID),
		Status:                string(t.Status),
		BlockedBy:             idsToStrings(t.BlockedBy),
		Type:                  string(t.Type),
		ExpectedContextWindow: t.ExpectedContextWindow,
		ActualContextWindow:   t.ActualContextWindow,
		PrefixTokens:          t.PrefixTokens,
		ElapsedTime:           t.ElapsedTime,
		ActualCost:            t.ActualCost,
		ModelCosts:            t.ModelCosts,
		Compactions:           t.Compactions,
		Commitless:            t.Commitless,
		BehaviourChanged:      t.BehaviourChanged,
		Notify:                t.Notify,
		Manual:                t.Manual,
		Unique:                t.Unique,
		ScheduledFor:          t.ScheduledFor,
		Agent:                 t.Agent,
		ModelRan:              t.ModelRan,
		ModelExpected:         t.ModelExpected,
		TierOverride:          t.TierOverride,
		LongTicketTurns:       t.LongTicketTurns,
		SessionIDs:            copyStrings(t.SessionIDs),
		IterationStatus:       string(t.IterationStatus),
		IterationFinishedAt:   t.IterationFinishedAt,
		ClaimedAt:             t.ClaimedAt,
		DoneAt:                t.DoneAt,
		CompletedAt:           t.CompletedAt,
		PauseReason:           string(t.PauseReason),
		Mutes:                 copyMutes(t.Mutes),
		Base:                  t.Base,
		ResolvedBase:          t.ResolvedBase,
		Category:              string(t.Category),
		ExportedAt:            t.ExportedAt,
		CreatedAt:             t.CreatedAt,
		OriginalAddress:       t.OriginalAddress,
		CancelledAt:           t.CancelledAt,
		TotalTokens:           t.TotalTokens,
		HadCodex:              t.HadCodex,
		Friction:              t.Friction,
		Launch:                t.Launch,
		JudgeState:            string(t.JudgeState),
		JudgeResult:           string(t.JudgeResult),
		JudgeCommit:           t.JudgeCommit,
		PlainEstimate:         t.PlainEstimate,
		ConvertedSize:         t.ConvertedSize,
		Files:                 copyStrings(t.Files),
		SourceEpics:           copyStrings(t.SourceEpics),
		CurrentJudge:          t.CurrentJudge,
		JudgeHarness:          t.JudgeHarness,
		UrgentMark:            t.UrgentMark,
		SkipJudgePace:         t.SkipJudgePace,
	}
	if t.Parent != nil {
		w.Parent = string(*t.Parent)
	}
	if t.NoRecover {
		off := false
		w.Recover = &off
	}
	return w
}

func stringsToIDs(vals []string) []TicketID {
	if len(vals) == 0 {
		return nil
	}
	ids := make([]TicketID, len(vals))
	for i, v := range vals {
		ids[i] = TicketID(v)
	}
	return ids
}

// copyStrings returns a defensive copy of vals, or nil for an empty/nil
// slice — matching stringsToIDs/idsToStrings's nil-when-empty convention so
// an unset session_ids field round-trips through Ticket without becoming a
// non-nil empty slice.
func copyStrings(vals []string) []string {
	if len(vals) == 0 {
		return nil
	}
	out := make([]string, len(vals))
	copy(out, vals)
	return out
}

// copyMutes returns a defensive copy of vals, or nil for an empty/nil slice —
// matching copyStrings's nil-when-empty convention so an unset mutes field
// round-trips through Ticket without becoming a non-nil empty slice.
func copyMutes(vals []MuteRecord) []MuteRecord {
	if len(vals) == 0 {
		return nil
	}
	out := make([]MuteRecord, len(vals))
	copy(out, vals)
	return out
}

func idsToStrings(ids []TicketID) []string {
	if len(ids) == 0 {
		return nil
	}
	vals := make([]string, len(ids))
	for i, id := range ids {
		vals[i] = string(id)
	}
	return vals
}

// frontmatterDelimRe recognizes a "---" delimiter line bounding a
// frontmatter block. Matched against a whole line (not "line + trailing
// content"), since a bare "---" is also valid Markdown (a horizontal rule /
// setext-heading underline) and must not be confused with prose that merely
// starts with dashes.
var frontmatterDelimRe = regexp.MustCompile(`^---\s*$`)

// splitFrontmatter looks for a "---" delimited YAML block at the very start
// of raw. hasFM is false whenever raw doesn't open with such a block, in
// which case yamlPart is empty and body is raw unchanged.
func splitFrontmatter(raw string) (yamlPart, body string, hasFM bool) {
	lines := strings.Split(raw, "\n")
	if len(lines) == 0 || !frontmatterDelimRe.MatchString(lines[0]) {
		return "", raw, false
	}

	for i := 1; i < len(lines); i++ {
		if frontmatterDelimRe.MatchString(lines[i]) {
			return strings.Join(lines[1:i], "\n"), strings.Join(lines[i+1:], "\n"), true
		}
	}

	return "", raw, false
}

// HasFrontmatter reports whether raw opens with a "---" delimited YAML
// frontmatter block, the same detection ParseTicketFromRaw uses to choose
// between the frontmatter and legacy bold-line parse paths. Exported for
// callers (e.g. ralphloop's status writers) that need to pick their own
// write strategy before calling ParseTicketFromRaw/MarshalTicket.
func HasFrontmatter(raw string) bool {
	_, _, hasFM := splitFrontmatter(raw)
	return hasFM
}

// FrontmatterYAML returns the raw YAML of raw's leading frontmatter block, for
// callers whose frontmatter has its own shape (a top-level ticket.md).
func FrontmatterYAML(raw string) (yamlPart string, ok bool) {
	yamlPart, _, ok = splitFrontmatter(raw)
	return yamlPart, ok
}

// SplitFrontmatter is the exported splitFrontmatter, for callers that edit a
// frontmatter block in place and must keep the body byte-for-byte.
func SplitFrontmatter(raw string) (yamlPart, body string, hasFM bool) {
	return splitFrontmatter(raw)
}

// MarshalTicket writes t back out as a "---" delimited YAML frontmatter
// block followed by body, unchanged, the same shape ParseTicket reads. It
// writes only the new pause form: an old needs-answer / needs-repair status is
// written as paused with a reason, and park_kind is never written.
func MarshalTicket(t Ticket, body string) ([]byte, error) {
	return marshalTicket(ShimLegacyPause(t), body)
}

// MarshalTicketUnshimmed is MarshalTicket without the pause shim, for a map-epic
// ticket: it is never Paused, so an old status stays as stored.
func MarshalTicketUnshimmed(t Ticket, body string) ([]byte, error) {
	return marshalTicket(t, body)
}

func marshalTicket(t Ticket, body string) ([]byte, error) {
	yamlBytes, err := yaml.Marshal(ticketToYAML(t))
	if err != nil {
		return nil, fmt.Errorf("marshaling ticket frontmatter: %w", err)
	}

	var buf bytes.Buffer
	buf.WriteString("---\n")
	buf.Write(yamlBytes)
	buf.WriteString("---\n")
	buf.WriteString(body)
	return buf.Bytes(), nil
}
