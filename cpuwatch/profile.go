package cpuwatch

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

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

// RuntimeOnlyFrame is the hot frame of a spike whose CPU went mostly to work
// with no gx caller on the stack (GC, scheduler). Giving it one key lets
// repeats of such a spike match an earlier diagnosis.
const RuntimeOnlyFrame = "(runtime only, no gx frame)"

// minHotShare is the least share of the profile a frame needs to be called
// hot. Real spikes are diffuse: most are spread over several callers, so a
// majority rule found a frame almost never.
const minHotShare = 4 // one in four

// hotFrame names the gx frame that led the profile, when it holds at least a
// quarter of the CPU and strictly beats the runner-up. Work without a gx
// frame counts as one more candidate, named RuntimeOnlyFrame.
func hotFrame(p *profile.Profile, cpuIndex int) string {
	weights := map[string]int64{}
	var total int64
	for _, sample := range p.Sample {
		weight := sample.Value[cpuIndex]
		if weight <= 0 {
			continue
		}
		total += weight
		frame := sampleFrame(sample)
		if frame == "" {
			frame = RuntimeOnlyFrame
		}
		weights[frame] += weight
	}
	var best string
	var bestWeight, second int64
	for frame, weight := range weights {
		switch {
		case weight > bestWeight:
			best, bestWeight, second = frame, weight, bestWeight
		case weight > second:
			second = weight
		}
	}
	if bestWeight*minHotShare < total || bestWeight == second {
		return ""
	}
	return best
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

// TopFile is the digest of cpu.pprof written next to it.
const TopFile = "top.txt"

// topRows is how many functions each table of the digest lists.
const topRows = 12

// profileTop digests a CPU profile into two small tables, so a diagnosing
// agent can start from the answer instead of running pprof itself: the gx
// functions with the most time including callees, and the functions with the
// most time of their own. It returns "" when the profile can't be read.
func profileTop(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	p, err := profile.Parse(f)
	if err != nil {
		return ""
	}
	idx := -1
	for i, typ := range p.SampleType {
		if typ.Type == "cpu" {
			idx = i
		}
	}
	if idx < 0 {
		return ""
	}
	flat, cum := map[string]int64{}, map[string]int64{}
	var total int64
	for _, sample := range p.Sample {
		w := sample.Value[idx]
		if w <= 0 {
			continue
		}
		total += w
		seen := map[string]bool{}
		for i, loc := range sample.Location {
			for j, line := range loc.Line {
				if line.Function == nil {
					continue
				}
				name := line.Function.Name
				if i == 0 && j == 0 {
					flat[name] += w
				}
				if !seen[name] {
					seen[name] = true
					cum[name] += w
				}
			}
		}
	}
	if total == 0 {
		return ""
	}
	gxCum := map[string]int64{}
	for name, w := range cum {
		if strings.HasPrefix(name, gxFramePrefix) {
			gxCum[strings.TrimPrefix(name, gxFramePrefix)] = w
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Profile total: %s of CPU.\n\ngx functions by time including callees:\n", time.Duration(total))
	writeTop(&b, gxCum, total)
	b.WriteString("\nfunctions by own time:\n")
	writeTop(&b, flat, total)
	return b.String()
}

func writeTop(b *strings.Builder, weights map[string]int64, total int64) {
	names := make([]string, 0, len(weights))
	for name := range weights {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		if weights[names[i]] != weights[names[j]] {
			return weights[names[i]] > weights[names[j]]
		}
		return names[i] < names[j]
	})
	for _, name := range names[:min(topRows, len(names))] {
		fmt.Fprintf(b, "  %4.1f%%  %s\n", 100*float64(weights[name])/float64(total), name)
	}
}
