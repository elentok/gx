package agentskill

import (
	"testing"

	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/tickets"
)

func TestLaunchSkill_CIFixTicketsRunGxCIFix(t *testing.T) {
	if got := LaunchSkill(tickets.Ticket{Type: "ci-fix"}, agent.DefaultWorkerSkill); got != "gx-ci-fix" {
		t.Fatalf("LaunchSkill(ci-fix) = %q, want gx-ci-fix", got)
	}
}

func TestLaunchSkill_MergeTicketsRunGxMerge(t *testing.T) {
	if got := LaunchSkill(tickets.Ticket{Type: "merge"}, agent.DefaultWorkerSkill); got != "gx-merge --ticket" {
		t.Fatalf("LaunchSkill(merge) = %q, want gx-merge --ticket", got)
	}
}

func TestLaunchSkill_PRTextTicketsRunGxPRText(t *testing.T) {
	if got := LaunchSkill(tickets.Ticket{Type: "pr-text"}, agent.DefaultWorkerSkill); got != "gx-pr-text" {
		t.Fatalf("LaunchSkill(pr-text) = %q, want gx-pr-text", got)
	}
	if got := LaunchSkill(tickets.Ticket{Type: "mock-review"}, agent.DefaultWorkerSkill); got != "gx-mock-review" {
		t.Fatalf("LaunchSkill(mock-review) = %q, want gx-mock-review", got)
	}
	if got := LaunchSkill(tickets.Ticket{Type: "implement"}, agent.DefaultWorkerSkill); got != agent.DefaultWorkerSkill {
		t.Fatalf("LaunchSkill(implement) = %q, want the worker skill", got)
	}
}

func TestSkillPrompt_MatchesTheHarnessSkillCommand(t *testing.T) {
	t.Parallel()
	for _, kind := range []agent.AgentKind{agent.AgentClaude, agent.AgentCodex, "fake"} {
		for _, addr := range []string{"", "gx:epic/01"} {
			want := harness.SkillCommand(string(kind), "gx-implement", addr)
			if got := SkillPrompt(kind, "gx-implement", addr); got != want {
				t.Errorf("SkillPrompt(%q, %q) = %q, want %q", kind, addr, got, want)
			}
		}
	}
	if got := SkillPrompt(agent.AgentCodex, "gx-implement", "gx:epic/01"); got != "$gx-implement gx:epic/01" {
		t.Errorf("codex prompt = %q", got)
	}
}
