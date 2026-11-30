// Package machine reads how busy this machine is.
package machine

import (
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/elentok/gx/syshealth"
)

// Sample is how busy the machine is at one moment.
type Sample struct {
	// Load is the 1-minute load average; 0 when unknown.
	Load float64
	// Procs is the number of processes owned by the current user; 0 when unknown.
	Procs int
}

// SampleFunc reads a Sample. brief.Options.Sample defaults to SystemSample;
// tests inject a fake.
type SampleFunc func() Sample

// SystemSample reads the real machine.
func SystemSample() Sample {
	return Sample{Load: SystemLoad(), Procs: userProcs()}
}

// SystemLoad is the 1-minute load average of the machine; 0 when unknown.
func SystemLoad() float64 {
	if data, err := os.ReadFile("/proc/loadavg"); err == nil {
		return firstFloat(string(data))
	}
	out, err := exec.Command("sysctl", "-n", "vm.loadavg").Output()
	if err != nil {
		return 0
	}
	return firstFloat(strings.Trim(string(out), "{} \n"))
}

func firstFloat(s string) float64 {
	f, _ := strconv.ParseFloat(strings.Fields(s + " ")[0], 64)
	return f
}

// userProcs counts the current user's processes, the number scripts/proc-cap
// caps against.
func userProcs() int {
	table, err := syshealth.DefaultProcess().Read()
	if err != nil {
		return 0
	}
	uid := os.Getuid()
	n := 0
	for _, p := range table.Processes {
		if !p.Unreadable && p.UID == uid {
			n++
		}
	}
	return n
}
