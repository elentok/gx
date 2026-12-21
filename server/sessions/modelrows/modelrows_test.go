package modelrows

import (
	"testing"

	"github.com/elentok/gx/commandlist"
)

func TestSkippedEfforts(t *testing.T) {
	t.Parallel()
	list := []commandlist.Model{
		{Value: "opus", ID: "claude-opus-5-5", Efforts: []string{"low"}},
		{Value: "default", ID: "claude-sonnet-5-5", Efforts: []string{"low", "medium", "high"}},
	}
	got, _ := skippedEfforts(list, "claude-sonnet-5-5")
	if len(got) != 3 {
		t.Fatalf("default row efforts = %v, want low, medium, high", got)
	}
	if got, _ := skippedEfforts(list, "unknown"); got != nil {
		t.Fatalf("unknown efforts = %v, want none", got)
	}
}

func TestDefaultModel(t *testing.T) {
	t.Parallel()
	claude := []commandlist.Model{{Value: "opus", ID: "claude-opus-4-5"}, {Value: "default", ID: "claude-sonnet-4-5"}}
	if id, eff := defaultModel(claude, false); id != "claude-sonnet-4-5" || eff != "" {
		t.Fatalf("claude = %q, %q", id, eff)
	}
	codex := []commandlist.Model{{Value: "a", ID: "gpt-a"}, {Value: "b", ID: "gpt-b", IsDefault: true, DefaultEffort: "medium"}}
	if id, eff := defaultModel(codex, true); id != "gpt-b" || eff != "medium" {
		t.Fatalf("codex = %q, %q", id, eff)
	}
	if id, eff := defaultModel(nil, false); id != "" || eff != "" {
		t.Fatalf("none = %q, %q", id, eff)
	}
}
