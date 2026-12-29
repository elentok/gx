package schema

import (
	"reflect"
	"strings"
	"testing"
)

func TestIsPartBody(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		body string
		want bool
	}{
		{"role alone", "Role: part", true},
		{"role among other lines", "Round: 2\nRole: part\n\n## Results\n", true},
		{"surrounding blanks", "  Role: part  ", true},
		{"collect", "Role: collect", false},
		{"partial", "Role: partial", false},
		{"empty", "", false},
		{"inside a sentence", "The line Role: part marks a verify part.", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsPartBody(tc.body); got != tc.want {
				t.Errorf("IsPartBody(%q) = %v, want %v", tc.body, got, tc.want)
			}
		})
	}
}

func TestStatus_DraftIsValid(t *testing.T) {
	if !StatusDraft.Valid() {
		t.Error("draft is not accepted as a status")
	}
	if err := Validate(Ticket{ID: "01", Status: StatusDraft, Type: TypeImplement}); err != nil {
		t.Errorf("Validate() = %v, want nil for a draft ticket", err)
	}
}

func TestType_LegacyTaskIsRejectedWithMigrateHint(t *testing.T) {
	err := Validate(Ticket{ID: "01", Status: StatusDraft, Type: TypeTask})
	if err == nil {
		t.Fatal("Validate(type task) = nil, want an error")
	}
	if !strings.Contains(err.Error(), `"implement"`) || !strings.Contains(err.Error(), "gx tickets migrate") {
		t.Errorf("Validate(type task) = %v, want a pointer to implement and migrate", err)
	}
}

func validTicket() Ticket {
	return Ticket{
		ID:                    "04b",
		Status:                StatusOpen,
		BlockedBy:             []TicketID{"01", "03"},
		Type:                  TypeImplement,
		ExpectedContextWindow: 20000,
		ActualContextWindow:   45230,
		ElapsedTime:           3612,
	}
}

func TestValidate_CommitlessIsValidRegardlessOfValue(t *testing.T) {
	tk := validTicket()
	tk.Commitless = true
	if err := Validate(tk); err != nil {
		t.Fatalf("unexpected error for commitless=true: %v", err)
	}
}

func TestIsCommitless(t *testing.T) {
	tests := []struct {
		name string
		tk   Ticket
		want bool
	}{
		{"implement, no flag", Ticket{Type: TypeImplement}, false},
		{"implement, flagged", Ticket{Type: TypeImplement, Commitless: true}, true},
		{"grilling, no flag", Ticket{Type: TypeGrilling}, true},
		{"prototype, no flag", Ticket{Type: TypePrototype}, false},
		{"prototype, flagged", Ticket{Type: TypePrototype, Commitless: true}, true},
		{"research, no flag", Ticket{Type: TypeResearch}, true},
		{"code-review, no flag", Ticket{Type: TypeCodeReview}, true},
		{"prompt, no flag", Ticket{Type: TypePrompt}, true},
		{"merge, no flag", Ticket{Type: TypeMerge}, true},
		{"ci-fix, no flag", Ticket{Type: TypeCIFix}, true},
		{"pr-text, no flag", Ticket{Type: TypePRText}, true},
		{"judge, no flag", Ticket{Type: TypeJudge}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.tk.IsCommitless(); got != tt.want {
				t.Errorf("IsCommitless() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestValidate_JudgeType(t *testing.T) {
	if err := Validate(Ticket{ID: "01", Status: StatusOpen, Type: TypeJudge}); err != nil {
		t.Errorf("Validate(judge) = %v, want nil", err)
	}
}

func TestMockReviewType(t *testing.T) {
	ticket := Ticket{ID: "01", Status: StatusOpen, Type: TypeMockReview}
	if err := Validate(ticket); err != nil {
		t.Errorf("Validate(mock-review) = %v, want nil", err)
	}
	if !ticket.IsCommitless() {
		t.Error("a mock-review ticket is not commitless")
	}
}

func TestBehaviourChanged(t *testing.T) {
	for _, value := range []string{"", "yes", "no"} {
		want := Ticket{ID: "01", Status: StatusOpen, Type: TypeImplement, BehaviourChanged: value}
		raw, err := MarshalTicket(want, "body\n")
		if err != nil {
			t.Fatalf("MarshalTicket(%q): %v", value, err)
		}
		if has := strings.Contains(string(raw), "behaviour_changed:"); has != (value != "") {
			t.Errorf("%q: key written = %v:\n%s", value, has, raw)
		}
		got, err := ParseTicketFromRaw(string(raw), "01-t.md")
		if err != nil {
			t.Fatalf("parse %q: %v", value, err)
		}
		if got.BehaviourChanged != value {
			t.Errorf("BehaviourChanged = %q, want %q", got.BehaviourChanged, value)
		}
	}
	err := Validate(Ticket{ID: "01", Status: StatusOpen, Type: TypeImplement, BehaviourChanged: "maybe"})
	if err == nil || !strings.Contains(err.Error(), "behaviour_changed") {
		t.Errorf("Validate(maybe) = %v, want a behaviour_changed error", err)
	}
}

var judgeKeys = []string{
	"judge_state", "judge_result", "judge_commit", "plain_estimate", "converted_size",
	"files", "source_epics", "current_judge", "judge_harness", "urgent_mark",
}

func TestMarshalTicket_JudgeFields(t *testing.T) {
	followUp := Ticket{
		ID: "01", Status: StatusOpen, Type: TypeGrilling,
		JudgeState:    JudgeStateResult,
		JudgeResult:   JudgeResultReady,
		JudgeCommit:   "abc123",
		PlainEstimate: 12000,
		ConvertedSize: 18000,
		Files:         []string{"a/b.go", "c.go"},
		SourceEpics:   []string{"proj:one", "proj:two"},
		CurrentJudge:  "proj:one-offs/07",
	}
	made := Ticket{
		ID: "02", Status: StatusOpen, Type: TypeImplement,
		PlainEstimate: 12000,
		Files:         []string{"a/b.go"},
		JudgeHarness:  "codex",
	}
	marked := func(mark UrgentMark) Ticket {
		return Ticket{ID: "03", Status: StatusOpen, Type: TypeGrilling, UrgentMark: mark}
	}
	for name, want := range map[string]Ticket{
		"follow-up": followUp, "made ticket": made,
		"agent mark":  marked(AgentUrgentMark("blocks the release")),
		"person mark": marked(PersonUrgentMark()),
		"person off":  marked(PersonOffMark()),
	} {
		t.Run(name, func(t *testing.T) {
			raw, err := MarshalTicket(want, "body\n")
			if err != nil {
				t.Fatal(err)
			}
			got, err := ParseTicketFromRaw(string(raw), "01-t.md")
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("round trip = %+v, want %+v\n%s", got, want, raw)
			}
		})
	}
	t.Run("unset", func(t *testing.T) {
		raw, err := MarshalTicket(validTicket(), "body\n")
		if err != nil {
			t.Fatal(err)
		}
		for _, key := range judgeKeys {
			if strings.Contains(string(raw), key+":") {
				t.Errorf("unset ticket marshals %q:\n%s", key, raw)
			}
		}
	})
}

func TestTicket_UrgentAccessors(t *testing.T) {
	tests := []struct {
		name   string
		mark   UrgentMark
		urgent bool
		off    bool
		setBy  UrgentSetter
		reason string
	}{
		{name: "never marked"},
		{name: "agent mark", mark: AgentUrgentMark("blocks the release"), urgent: true, setBy: UrgentByAgent, reason: "blocks the release"},
		{name: "person mark", mark: PersonUrgentMark(), urgent: true, setBy: UrgentByPerson},
		{name: "person off", mark: PersonOffMark(), off: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tk := Ticket{UrgentMark: tt.mark}
			if got := tk.Urgent(); got != tt.urgent {
				t.Errorf("Urgent() = %v, want %v", got, tt.urgent)
			}
			if got := tk.UrgentOffByPerson(); got != tt.off {
				t.Errorf("UrgentOffByPerson() = %v, want %v", got, tt.off)
			}
			if got := tk.UrgentSetBy(); got != tt.setBy {
				t.Errorf("UrgentSetBy() = %q, want %q", got, tt.setBy)
			}
			if got := tk.UrgentReason(); got != tt.reason {
				t.Errorf("UrgentReason() = %q, want %q", got, tt.reason)
			}
		})
	}
}

func TestCompareUrgent(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		a, b bool
		want int
	}{{false, false, 0}, {true, true, 0}, {true, false, -1}, {false, true, 1}} {
		if got := CompareUrgent(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareUrgent(%v, %v) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestNewAgentUrgentMark(t *testing.T) {
	t.Parallel()
	mark, ok := NewAgentUrgentMark(" blocks the release \n")
	if want := (UrgentMark{State: UrgentStateUrgent, By: UrgentByAgent, Reason: "blocks the release"}); !ok || mark != want {
		t.Errorf("padded reason = %+v, %v, want %+v", mark, ok, want)
	}
	for _, blank := range []string{"", " \n "} {
		if mark, ok := NewAgentUrgentMark(blank); ok || mark != (UrgentMark{}) {
			t.Errorf("NewAgentUrgentMark(%q) = %+v, %v, want the zero mark and false", blank, mark, ok)
		}
	}
}

func TestAgentUrgentMark_PanicsOnABlankReason(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Error("AgentUrgentMark did not panic")
		}
	}()
	AgentUrgentMark(" ")
}

func TestValidate_UrgentMark(t *testing.T) {
	for _, mark := range []UrgentMark{{State: "maybe"}, {State: UrgentStateUrgent, By: "robot"}} {
		tk := validTicket()
		tk.UrgentMark = mark
		if err := Validate(tk); err == nil {
			t.Errorf("Validate(%+v) = nil, want an urgent_mark error", mark)
		}
	}
}

func TestReportedFinished(t *testing.T) {
	tests := []struct {
		name string
		tk   Ticket
		want bool
	}{
		{"claimed, finished", Ticket{Status: StatusClaimed, IterationStatus: IterationStatusFinished}, true},
		{"claimed, blocked", Ticket{Status: StatusClaimed, IterationStatus: IterationStatusBlocked}, false},
		{"claimed, no report", Ticket{Status: StatusClaimed}, false},
		{"done, finished", Ticket{Status: StatusDone, IterationStatus: IterationStatusFinished}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.tk.ReportedFinished(); got != tt.want {
				t.Errorf("ReportedFinished() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestTicketID_Valid(t *testing.T) {
	tests := []struct {
		id   TicketID
		want bool
	}{
		{"04", true},
		{"06b", true},
		{"12b1", true},
		{"4", false},
		{"4bb", false},
		{"04-", false},
		{"12ab", false},
		{"12b1a", false},
	}
	for _, tt := range tests {
		if got := tt.id.Valid(); got != tt.want {
			t.Errorf("TicketID(%q).Valid() = %v, want %v", tt.id, got, tt.want)
		}
	}
}

func TestStatus_Valid(t *testing.T) {
	canonical := []Status{
		StatusDraft, StatusOpen, StatusClaimed,
		StatusLegacyAnswer, StatusLegacyRepair, StatusDone, StatusCancelled,
	}
	if len(canonical) != 7 {
		t.Fatalf("expected exactly 7 canonical statuses, got %d", len(canonical))
	}
	for _, s := range canonical {
		if !s.Valid() {
			t.Errorf("Status(%q).Valid() = false, want true", s)
		}
	}
	for _, s := range []Status{"error", "", "needs-triage", "ready-for-agent", "ready-for-human"} {
		if s.Valid() {
			t.Errorf("Status(%q).Valid() = true, want false", s)
		}
	}
}

func TestIterationStatus_Valid(t *testing.T) {
	for _, s := range []IterationStatus{"", IterationStatusWorking, IterationStatusAsking, IterationStatusFinished} {
		if !s.Valid() {
			t.Errorf("IterationStatus(%q).Valid() = false, want true", s)
		}
	}
	for _, s := range []IterationStatus{"bogus", "Working", "needs-info"} {
		if s.Valid() {
			t.Errorf("IterationStatus(%q).Valid() = true, want false", s)
		}
	}
}

func TestValidate_Valid(t *testing.T) {
	if err := Validate(validTicket()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidate_DoesNotRejectUnrecognizedIterationStatus(t *testing.T) {
	tk := validTicket()
	tk.IterationStatus = "bogus"
	if err := Validate(tk); err != nil {
		t.Fatalf("unexpected error: %v, want no rejection (enum enforcement is write-conditional)", err)
	}
}

func TestValidate_BadID(t *testing.T) {
	tk := validTicket()
	tk.ID = "4"
	if err := Validate(tk); err == nil {
		t.Fatal("expected error for bad id, got nil")
	}
}

func TestValidate_BadStatus(t *testing.T) {
	tk := validTicket()
	tk.Status = "error"
	if err := Validate(tk); err == nil {
		t.Fatal("expected error for bad status, got nil")
	}
}

func TestValidate_BadType(t *testing.T) {
	tk := validTicket()
	tk.Type = "bogus"
	if err := Validate(tk); err == nil {
		t.Fatal("expected error for bad type, got nil")
	}
}

func TestValidate_CodeReviewIsValidType(t *testing.T) {
	tk := validTicket()
	tk.Type = TypeCodeReview
	if err := Validate(tk); err != nil {
		t.Fatalf("unexpected error for type=code-review: %v", err)
	}
}

func TestValidate_NegativeExpectedContextWindow(t *testing.T) {
	tk := validTicket()
	tk.ExpectedContextWindow = -1
	if err := Validate(tk); err == nil {
		t.Fatal("expected error for negative expected_context_window, got nil")
	}
}

func TestValidate_ExpectedContextWindowUnit(t *testing.T) {
	for _, n := range []int{1, 20, 57, 999} {
		tk := validTicket()
		tk.ExpectedContextWindow = n
		if err := Validate(tk); err == nil {
			t.Errorf("expected_context_window %d: want error (looks like K, not tokens), got nil", n)
		}
	}
	for _, n := range []int{0, 1000, 35000} {
		tk := validTicket()
		tk.ExpectedContextWindow = n
		if err := Validate(tk); err != nil {
			t.Errorf("expected_context_window %d: unexpected error: %v", n, err)
		}
	}
}

func TestValidate_NegativeActualContextWindow(t *testing.T) {
	tk := validTicket()
	tk.ActualContextWindow = -1
	if err := Validate(tk); err == nil {
		t.Fatal("expected error for negative actual_context_window, got nil")
	}
}

func TestValidate_NegativePrefixTokens(t *testing.T) {
	tk := validTicket()
	tk.PrefixTokens = -1
	if err := Validate(tk); err == nil {
		t.Fatal("expected error for negative prefix_tokens, got nil")
	}
}

func TestValidate_NegativeElapsedTime(t *testing.T) {
	tk := validTicket()
	tk.ElapsedTime = -1
	if err := Validate(tk); err == nil {
		t.Fatal("expected error for negative elapsed_time, got nil")
	}
}

func TestValidate_SelfReferencingBlockedBy(t *testing.T) {
	tk := validTicket()
	tk.BlockedBy = []TicketID{tk.ID}
	if err := Validate(tk); err == nil {
		t.Fatal("expected error for self-referencing blocked_by, got nil")
	}
}

func TestValidate_SelfReferencingParent(t *testing.T) {
	tk := validTicket()
	self := tk.ID
	tk.Parent = &self
	if err := Validate(tk); err == nil {
		t.Fatal("expected error for self-referencing parent, got nil")
	}
}

func TestValidate_NonSelfReferencingParentIsValid(t *testing.T) {
	tk := validTicket()
	parent := TicketID("04")
	tk.Parent = &parent
	if err := Validate(tk); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidate_DiagnoseIsTopLevelAndCommitless(t *testing.T) {
	tk := validTicket()
	tk.Type = TypeDiagnose
	if err := Validate(tk); err != nil {
		t.Fatalf("top-level diagnose: %v", err)
	}
	if !tk.IsCommitless() {
		t.Error("IsCommitless = false, want true")
	}
	parent := TicketID("01")
	tk.Parent = &parent
	if err := Validate(tk); err == nil {
		t.Fatal("diagnose with a parent validated, want an error")
	}
}
