package migrations

import (
	"os"
	"path/filepath"
	"time"

	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/tickets"
)

// codexCwdStepName is a released name once shipped: never rename or reuse it.
const codexCwdStepName = "codex-cwd-project"

// codexCwdDoneFile marks the machine-wide fix in the state dir.
const codexCwdDoneFile = "codex-cwd-done"

// afterCodexCwd is a test seam: it runs after the records are fixed, before the
// marker is written.
var afterCodexCwd func() error

// fixCodexCwd fills cwd of old Codex records from their old project path and
// gives project the value new records get: the evidence, else the checkout
// holding the folder, else "". Records with a cwd are left alone, so a crash
// midway runs again safely; the marker is written last.
func fixCodexCwd(e Env) ([]tickets.MigrationChange, error) {
	if e.DryRun || e.StateDir == "" {
		return nil, nil
	}
	marker := filepath.Join(e.StateDir, codexCwdDoneFile)
	if _, err := os.Stat(marker); err == nil {
		return nil, nil
	}
	if err := os.MkdirAll(e.StateDir, 0o755); err != nil {
		return nil, err
	}
	spend, err := spendstore.Open(filepath.Join(e.StateDir, spendstore.FileName))
	if err != nil {
		return nil, err
	}
	defer spend.Close()

	old, err := spend.OldCodexRoots()
	if err != nil {
		return nil, err
	}
	if len(old) > 0 {
		_, evidence := CodexSpendEvidence(e.Dirs, spendRoots(e))
		for root, cwd := range old {
			project := evidence.Roots[root]
			if project == "" && cwd != "" {
				project = evidence.Checkout(cwd)
			}
			if err := spend.SetCodexCwd(root, cwd, project); err != nil {
				return nil, err
			}
		}
	}
	if afterCodexCwd != nil {
		if err := afterCodexCwd(); err != nil {
			return nil, err
		}
	}
	if err := os.WriteFile(marker, []byte(time.Now().UTC().Format(time.RFC3339)+"\n"), 0o644); err != nil {
		return nil, err
	}
	return nil, nil
}
