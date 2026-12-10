package cpuwatch

import (
	"os"
	"strings"

	"github.com/google/pprof/profile"
)

const (
	gxFramePrefix = "github.com/elentok/gx/"
	judgeFrame    = gxFramePrefix + "server/sched.(*Scheduler).claimJudge"
	resolveFrame  = gxFramePrefix + "server/harness.(*Labeler).ResolveTicket"
)

func profileHotFrame(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	p, err := profile.Parse(f)
	if err != nil {
		return ""
	}
	for i, typ := range p.SampleType {
		if typ.Type == "cpu" {
			return hotFrame(p, i)
		}
	}
	return ""
}

func hotFrame(p *profile.Profile, cpuIndex int) string {
	weights := map[string]int64{}
	var total int64
	for _, sample := range p.Sample {
		weight := sample.Value[cpuIndex]
		if weight <= 0 {
			continue
		}
		total += weight
		weights[sampleFrame(sample)] += weight
	}
	for frame, weight := range weights {
		if frame != "" && weight > total/2 {
			return frame
		}
	}
	return ""
}

// sampleFrame attributes CPU to the nearest gx caller. Judge harness
// resolution spreads its work across config checks and run-log reads; group
// those samples by their common call path before comparing weights.
func sampleFrame(sample *profile.Sample) string {
	var nearest string
	var resolving bool
	for _, loc := range sample.Location {
		for _, line := range loc.Line {
			if line.Function == nil {
				continue
			}
			name := line.Function.Name
			if nearest == "" && strings.HasPrefix(name, gxFramePrefix) {
				nearest = name
			}
			if name == resolveFrame {
				resolving = true
			}
			if name == judgeFrame && resolving {
				return judgeFrame + " → " + resolveFrame
			}
		}
	}
	return nearest
}
