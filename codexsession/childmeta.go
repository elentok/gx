package codexsession

import (
	"bufio"
	"cmp"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"

	"github.com/klauspost/compress/zstd"
)

// ChildMeta is what a Codex rollout says about itself in its session_meta
// line, mostly for a subagent's.
type ChildMeta struct {
	// ID is the thread id.
	ID  string
	Cwd string
	// ParentThreadID is empty for a rollout that is not a subagent's.
	ParentThreadID string
	// AgentPath is /root/<task_name> for a subagent.
	AgentPath string
	// AgentRole is the agent_type the spawn call passed; empty when it passed none.
	AgentRole string
	// HistoryStartOrdinal is where the child's own lines start: the lines
	// before it are a copy of the parent's history.
	HistoryStartOrdinal int
	// CLIVersion is the Codex version that wrote the rollout.
	CLIVersion string
}

// OpenRollout opens the rollout at path, decompressing a .jsonl.zst one.
func OpenRollout(path string) (io.ReadCloser, error) {
	f, err := os.Open(path)
	if err != nil || !strings.HasSuffix(path, ".zst") {
		return f, err
	}
	dec, err := zstd.NewReader(f, zstd.WithDecoderConcurrency(1))
	if err != nil {
		f.Close()
		return nil, err
	}
	return zstdFile{dec, f}, nil
}

type zstdFile struct {
	*zstd.Decoder
	file *os.File
}

func (z zstdFile) Close() error {
	z.Decoder.Close()
	return z.file.Close()
}

// ReadChildMeta reads the session_meta line of the rollout at path, which is
// its first line.
func ReadChildMeta(path string) (ChildMeta, error) {
	f, err := OpenRollout(path)
	if err != nil {
		return ChildMeta{}, err
	}
	defer f.Close()
	raw, err := bufio.NewReader(f).ReadBytes('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return ChildMeta{}, err
	}
	var line struct {
		Type    string `json:"type"`
		Payload struct {
			ID             string `json:"id"`
			Cwd            string `json:"cwd"`
			ParentThreadID string `json:"parent_thread_id"`
			AgentPath      string `json:"agent_path"`
			CLIVersion     string `json:"cli_version"`
			StartOrdinal   int    `json:"subagent_history_start_ordinal"`
			// Source is a plain string on a rollout that is not a subagent's.
			Source json.RawMessage `json:"source"`
		} `json:"payload"`
	}
	if json.Unmarshal(raw, &line) != nil || line.Type != "session_meta" {
		return ChildMeta{}, nil
	}
	var source struct {
		Subagent struct {
			ThreadSpawn struct {
				AgentRole      *string `json:"agent_role"`
				ParentThreadID string  `json:"parent_thread_id"`
			} `json:"thread_spawn"`
		} `json:"subagent"`
	}
	_ = json.Unmarshal(line.Payload.Source, &source)
	spawn := source.Subagent.ThreadSpawn
	p := line.Payload
	m := ChildMeta{
		ID: p.ID, Cwd: p.Cwd, AgentPath: p.AgentPath,
		ParentThreadID:      cmp.Or(p.ParentThreadID, spawn.ParentThreadID),
		HistoryStartOrdinal: p.StartOrdinal, CLIVersion: p.CLIVersion,
	}
	if spawn.AgentRole != nil {
		m.AgentRole = *spawn.AgentRole
	}
	return m, nil
}
