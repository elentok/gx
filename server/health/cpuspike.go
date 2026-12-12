package health

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/cpuwatch"
	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets/oneoff"
	"github.com/elentok/gx/tickets/schema"
)

// CPUSpikeDir is where the server and every TUI write CPU spike evidence.
func CPUSpikeDir(stateDir string) string { return filepath.Join(stateDir, "cpu-spikes") }

// CPUWatchConfig maps cpu-watchdog to a watcher's trigger; off is the zero
// Config.
func CPUWatchConfig(c config.CPUWatchdogConfig) cpuwatch.Config {
	if !c.Enabled {
		return cpuwatch.Config{}
	}
	return cpuwatch.Config{Threshold: c.ThresholdPercent, Sustain: c.Sustain, Cooldown: c.Cooldown}
}

// diagnosisTTL is how long a filed diagnosis covers repeats of its hot frame.
// After that a repeat files again: the fix may have shipped and failed.
const diagnosisTTL = 7 * 24 * time.Hour

// ignoredHotFrames are profiles an agent can't act on: the CPU went to work
// with no gx frame on the stack (GC, scheduler), so there is no code to
// read. They are logged with their evidence and file no ticket. Add a frame
// here once a diagnosis shows it is benign.
var ignoredHotFrames = map[string]bool{cpuwatch.RuntimeOnlyFrame: true}

// cpuSpikes holds when the last CPU ticket was filed, for the cooldown. It
// lives in memory: a restart lets one more through.
type cpuSpikes struct {
	mu        sync.Mutex
	lastFiled time.Time
}

// keepCPUWatched watches the server's own CPU use until ctx ends.
func (s *Health) KeepCPUWatched(ctx context.Context) {
	w := &cpuwatch.Watcher{
		Source:   "server",
		Build:    s.cfg.Build,
		Dir:      CPUSpikeDir(s.cfg.StateDir),
		Settings: func() cpuwatch.Config { return CPUWatchConfig(s.settings.Load().CPUWatchdog) },
		Report:   func(sp cpuwatch.Spike) { s.cpuSpike(sp, time.Now()) },
	}
	w.Run(ctx)
}

// cpuSpike logs every capture and files a diagnose ticket for a new hot frame
// in maintainer mode. The cooldown also covers captures without a hot frame.
func (s *Health) cpuSpike(sp cpuwatch.Spike, now time.Time) wire.CPUSpikeResult {
	s.log.Warn("cpu spike", "source", sp.Source, "pid", sp.PID, "avg_percent", avgCPU(sp.Samples), "evidence", sp.Dir)
	set := s.settings.Load()
	if !set.CPUWatchdog.Enabled {
		return wire.CPUSpikeResult{Message: "cpu-watchdog is off"}
	}
	if set.Evolve != config.EvolveMaintainer {
		return wire.CPUSpikeResult{Message: "filing a ticket needs evolve maintainer mode"}
	}
	if _, err := s.projects.Dir(projects.OutboxProject); err != nil {
		return wire.CPUSpikeResult{Message: "filing a ticket needs a gx project: " + err.Error()}
	}
	if ignoredHotFrames[sp.HotFrame] {
		s.log.Info("cpu spike: known noise, no ticket", "hot_frame", sp.HotFrame, "evidence", sp.Dir)
		return wire.CPUSpikeResult{Message: "known noise, no ticket: " + sp.HotFrame}
	}
	s.cpuSpikes.mu.Lock()
	defer s.cpuSpikes.mu.Unlock()
	var receipt string
	if sp.HotFrame != "" {
		key := sha256.Sum256([]byte(sp.Source + "\x00" + sp.HotFrame))
		receipt = filepath.Join(s.cfg.StateDir, "cpu-spike-diagnoses", fmt.Sprintf("%x", key))
		address, err := os.ReadFile(receipt)
		if info, statErr := os.Stat(receipt); err == nil && statErr == nil && now.Sub(info.ModTime()) > diagnosisTTL {
			address = nil
		}
		switch {
		case err == nil && len(address) > 0:
			s.log.Info("cpu spike: matched previous diagnosis", "hot_frame", sp.HotFrame, "first_filed_as", string(address), "evidence", sp.Dir)
			return wire.CPUSpikeResult{Message: "matching CPU spike first filed as " + string(address)}
		case err != nil && !errors.Is(err, os.ErrNotExist):
			s.log.Warn("cpu spike: read diagnosis receipt", "err", err)
		}
	}
	if last := s.cpuSpikes.lastFiled; !last.IsZero() && now.Sub(last) < set.CPUWatchdog.Cooldown {
		return wire.CPUSpikeResult{Message: fmt.Sprintf("cooling down: last ticket filed %s ago", now.Sub(last).Round(time.Second))}
	}
	res, err := s.oneOffs.Submit(wire.OneOffRequest{
		Prompt:  cpuSpikePrompt(sp, set.CPUWatchdog),
		Project: projects.OutboxProject,
		Type:    string(schema.TypeDiagnose),
		Name:    oneoff.Slug("cpu-spike-" + sp.Source + "-" + now.Format("20060102-1504")),
		Unique:  "cpu-spike:" + sp.Source,
		Front:   true,
		Notify:  true,
	})
	switch {
	case err != nil:
		s.log.Warn("cpu spike: file ticket", "err", err)
		return wire.CPUSpikeResult{Message: err.Error()}
	case res.Refused:
		s.log.Info("cpu spike: ticket refused", "reason", res.Reason, "message", res.Message)
		return wire.CPUSpikeResult{Message: res.Message}
	}
	s.cpuSpikes.lastFiled = now
	if receipt != "" {
		if err := saveCPUSpikeDiagnosis(receipt, res.Address); err != nil {
			s.log.Warn("cpu spike: save diagnosis receipt", "address", res.Address, "err", err)
		}
	}
	s.log.Info("cpu spike: ticket filed", "address", res.Address)
	return wire.CPUSpikeResult{Address: res.Address}
}

func saveCPUSpikeDiagnosis(path, address string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(path, []byte(address))
}

func cpuSpikePrompt(sp cpuwatch.Spike, c config.CPUWatchdogConfig) string {
	var b strings.Builder
	self, children := 0.0, 0.0
	for _, x := range sp.Samples {
		self += x.Self
		children += x.Children
	}
	if n := float64(len(sp.Samples)); n > 0 {
		self, children = self/n, children/n
	}
	fmt.Fprintf(&b, "CPU spike in gx %s (pid %d", sp.Source, sp.PID)
	if sp.Build != "" {
		fmt.Fprintf(&b, ", build %s", sp.Build)
	}
	fmt.Fprintf(&b, "). It used %.0f%% of a core on average for %s, above the cpu-watchdog threshold of %.0f%%. Separately, %.0f%% lifetime CPU of exited children was credited in those intervals; that is accounting, not load.\n\n",
		self, spikeLength(sp.Samples), c.ThresholdPercent, children)
	if sp.HotFrame != "" {
		fmt.Fprintf(&b, "Hot frame: %s\n\n", sp.HotFrame)
	}
	if sp.Dir == "" {
		b.WriteString("No evidence was captured; reproduce the load and profile it.\n\n")
	} else {
		fmt.Fprintf(&b, "Evidence in %s:\n\n", sp.Dir)
		fmt.Fprintf(&b, "- summary.md: the samples\n- cpu.pprof: a CPU profile (`go tool pprof -top %s`)\n- goroutines.txt: every goroutine's stack during the spike\n\n", filepath.Join(sp.Dir, "cpu.pprof"))
		if top, err := os.ReadFile(filepath.Join(sp.Dir, cpuwatch.TopFile)); err == nil && len(top) > 0 {
			fmt.Fprintf(&b, "Profile digest (already computed, don't rerun pprof for it):\n\n%s\n", top)
		}
	}
	b.WriteString("Follow the skill's \"CPU spikes\" section. Keep it short: start from the digest, read only the few source files it points at, and stop after about 10 tool calls.")
	return b.String()
}

// spikeLength is the time the samples cover, counting the first interval.
func spikeLength(samples []cpuwatch.Sample) time.Duration {
	if len(samples) < 2 {
		return cpuwatch.DefaultInterval
	}
	step := samples[1].At.Sub(samples[0].At)
	return (samples[len(samples)-1].At.Sub(samples[0].At) + step).Round(time.Second)
}

func avgCPU(samples []cpuwatch.Sample) float64 {
	if len(samples) == 0 {
		return 0
	}
	sum := 0.0
	for _, x := range samples {
		sum += x.Self
	}
	return sum / float64(len(samples))
}

// cpuSpikeWrite takes a TUI's spike report.
func (s *Health) cpuSpikeWrite(w http.ResponseWriter, r *http.Request) {
	var sp cpuwatch.Spike
	if err := json.NewDecoder(r.Body).Decode(&sp); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if sp.Source == "" {
		http.Error(w, "a spike needs a source", http.StatusBadRequest)
		return
	}
	wire.WriteJSON(w, s.cpuSpike(sp, time.Now()))
}
