package limits

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/server/wire"
)

// SeedState writes the limits state file a server loads at start. It is for
// fixtures: the file's name and shape stay private to this package.
func SeedState(stateDir string, report wire.LimitsReport) error {
	return writeSeed(stateDir, limitsFile, report)
}

// SeedHistory is SeedState for the limit history: each limit's samples, oldest
// first, with the newest one as its latest reading. A lost limit keeps its
// samples but has no latest reading: the newest response no longer holds it.
func SeedHistory(stateDir string, samples map[string][]wire.LimitSample, lost ...string) error {
	latest := map[string]wire.LimitSample{}
	for id, s := range samples {
		if len(s) > 0 && !slices.Contains(lost, id) {
			latest[id] = s[len(s)-1]
		}
	}
	return writeSeed(stateDir, limitHistoryFile, limitHistoryState{Samples: samples, Latest: latest})
}

// SeedUsageSample is SeedState for the sample the usage gate reads, Claude's or
// Codex's.
func SeedUsageSample(stateDir string, codex bool, rec nativerunner.UsageRecord) error {
	name := usageSampleFile
	if codex {
		name = usageSampleFileCodex
	}
	return writeSeed(stateDir, name, rec)
}

// SeedReadState is SeedState for the saved read state.
func SeedReadState(stateDir string, state ReadState) error {
	return writeSeed(stateDir, limitReadsFile, state)
}

func writeSeed(stateDir, name string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return err
	}
	return fsutil.WriteFilePrivateAtomic(filepath.Join(stateDir, name), data)
}
