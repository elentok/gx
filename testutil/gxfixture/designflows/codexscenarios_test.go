package designflows

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/testutil"
)

func (r *running) epicRow(t *testing.T, epic, ticket string) wire.EpicDetailRow {
	t.Helper()
	d, err := apiclient.New(r.Socket).Reads.EpicDetail(context.Background(), "demo:"+epic)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range d.Rows {
		if row.Address == "demo:"+epic+"/"+ticket {
			return row
		}
	}
	t.Fatalf("epic %s has no row %s: %+v", epic, ticket, d.Rows)
	return wire.EpicDetailRow{}
}

// Large: a codex design session could fail to link to its map or play the scripted round, which only a live codex agent behind the server shows.
func TestCodexDesignScenario_SessionOnCodexLinkedToTheMapWithTheScriptedRound(t *testing.T) {
	t.Parallel()
	r := start(t, "codex-design")
	var list []wire.SessionInfo
	if err := json.Unmarshal([]byte(r.Gx(t, "agents", "list", "--json")), &list); err != nil {
		t.Fatal(err)
	}
	var designs []wire.SessionInfo
	for _, s := range list {
		if s.Design {
			designs = append(designs, s)
		}
	}
	if len(designs) != 1 || designs[0].Harness != "codex" || designs[0].Ticket != "demo:design-epic" {
		t.Fatalf("design sessions = %+v, want one codex session on demo:design-epic", designs)
	}
	rollouts := filepath.Join(r.Root(), "home", ".codex", "sessions", "*", "*", "*", "rollout-*.jsonl")
	if !testutil.Poll(30*time.Second, 200*time.Millisecond, func() bool {
		paths, _ := filepath.Glob(rollouts)
		for _, p := range paths {
			if data, err := os.ReadFile(p); err == nil && strings.Contains(string(data), "Q8b") {
				return true
			}
		}
		return false
	}) {
		t.Errorf("no rollout under %s holds the scripted round", rollouts)
	}
	r.waitChat(t, designs[0].ID, func(c wire.SessionChatResponse) bool { return len(c.Messages) > 0 && len(c.Questions) > 0 })
	r.Stop(t)
}
