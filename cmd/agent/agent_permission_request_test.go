package agent

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

const permissionPayload = `{"hook_event_name":"PermissionRequest","tool_name":"Bash","tool_input":{"command":"rg foo"}}`

func TestAgentPermissionRequest_LeavesTheDecisionToCodex(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GX_CODEX_AGENT_DIR", dir)
	c := newAgentPermissionRequestCmd()
	var stdout bytes.Buffer
	c.SetArgs(nil)
	c.SetIn(strings.NewReader(permissionPayload))
	c.SetOut(&stdout)
	c.SetErr(&stdout)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	if err := c.ExecuteContext(ctx); err != nil {
		t.Fatal(err)
	}

	if ctx.Err() != nil {
		t.Error("the command held the approval instead of returning at once")
	}
	if stdout.Len() != 0 {
		t.Errorf("output = %q, want none", stdout.String())
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Errorf("agent dir = %v, %v; want it empty", entries, err)
	}
}
