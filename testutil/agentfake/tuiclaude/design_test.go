package tuiclaude

import . "github.com/elentok/gx/testutil/agentfake"

import (
	"strings"
	"testing"
)

func TestDesignMessage_NoScriptKeepsTheDefault(t *testing.T) {
	var tu tui
	if got := tu.designMessage(DesignPromptPrefix+"epic", nil); !strings.Contains(got, "Q8") {
		t.Errorf("first /gx-design prompt = %q, want round one", got)
	}
	if got := tu.designMessage("an answer", nil); !strings.HasSuffix(got, DesignRunEnd) {
		t.Errorf("answer = %q, want the run-end message", got)
	}
	if got := tu.designMessage(DesignPromptPrefix+"epic", nil); !strings.Contains(got, "Q9") {
		t.Errorf("second /gx-design prompt = %q, want round two", got)
	}
}

func TestDesignMessage_TextTurnIsATextQuestion(t *testing.T) {
	var tu tui
	got := tu.designMessage("text", []string{DesignTurnText})
	if !strings.Contains(got, "Q13") || !strings.Contains(got, "type: text") {
		t.Errorf("text turn = %q, want Q13 and a type: text block", got)
	}
}

func TestDesignMessage_ScriptedTurnPlaysTheTextThenTheNextKind(t *testing.T) {
	var tu tui
	tu.design.Scripted = "Any text,\nbyte for byte. ❓"
	script := []string{DesignTurnScripted, DesignTurnPlain}
	if got := tu.designMessage("text", script); got != tu.design.Scripted {
		t.Errorf("scripted turn = %q, want %q", got, tu.design.Scripted)
	}
	if got := tu.designMessage("text", script); got != "Noted, I am thinking it over." {
		t.Errorf("turn after = %q, want the plain turn", got)
	}
}

func TestDesignMessage_ScriptedTurnWithoutTextFailsLoudly(t *testing.T) {
	var tu tui
	defer func() {
		if r := recover(); r == nil {
			t.Error("scripted turn with no text returned a message, want a panic")
		}
	}()
	tu.designMessage("text", []string{DesignTurnScripted})
}

func TestDesignMessage_ScriptPlaysInOrderThenFallsBack(t *testing.T) {
	var tu tui
	script := []string{DesignTurnRound, DesignTurnPlain, DesignTurnError, DesignTurnDefaulted, DesignTurnRunEnd}
	wants := []func(string) bool{
		func(m string) bool { return strings.Contains(m, "Q8") },
		func(m string) bool { return !strings.Contains(m, "Q8") && !strings.Contains(m, DesignRunEnd) },
		func(m string) bool { return strings.Contains(m, "Error:") && strings.HasSuffix(m, DesignRunEnd) },
		func(m string) bool { return strings.Contains(m, "Accept these defaults?") },
		func(m string) bool { return strings.HasSuffix(m, DesignRunEnd) },
	}
	for i, ok := range wants {
		if got := tu.designMessage("text", script); !ok(got) {
			t.Errorf("turn %d = %q", i, got)
		}
	}
	if got := tu.designMessage("text", script); !strings.HasSuffix(got, DesignRunEnd) {
		t.Errorf("turn past the script = %q, want the default run-end message", got)
	}
}
