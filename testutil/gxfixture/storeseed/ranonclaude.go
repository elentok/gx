package storeseed

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/runlog"
)

// SeedRanOnClaude leaves the ticket open with an earlier Claude run: an
// iteration-started event in the epic's run log and a transcript for its session
// in the fixture home, which is all server.earlierRunHarness reads. A live
// worker would race the server's adoption of its question and hold a slot.
func SeedRanOnClaude(storeDir, root, addr string) error {
	project, rest, _ := strings.Cut(addr, ":")
	epicName, id, _ := strings.Cut(rest, "/")
	const session = "00000000-0000-4000-8000-0000000000c1"
	ev := runlog.Event{
		Time:         time.Now(),
		Type:         string(events.IterationStarted),
		Ticket:       id,
		Agent:        agent.AgentClaude,
		AgentSession: session,
		Cwd:          filepath.Join(root, "repo"),
	}
	if err := runlog.AppendEvent(filepath.Join(storeDir, project), epicName, ev); err != nil {
		return fmt.Errorf("run log for %s: %w", addr, err)
	}
	dir := filepath.Join(root, "home", ".claude", "projects", "fixture")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, session+".jsonl"), []byte("{}\n"), 0o644)
}
