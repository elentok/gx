package main

import (
	"sync"

	"github.com/elentok/gx/testutil/gxfixture/output"
)

// seedRecords is what settling a session records for the output. Sessions settle
// in parallel, so seeding writes only through these methods; readers run after it
// and take no lock. It is its own type to keep fixture under the per-type method
// limit.
type seedRecords struct {
	mu sync.Mutex
	// keyedTranscripts are the transcript paths of the sessions that set SessionSpec.Key.
	keyedTranscripts map[string]string
	// filers are the sessions that set SessionSpec.Key, by key.
	filers map[string]output.Filer
	// taskFiles are the task output files of Output.TaskFiles, by name.
	taskFiles map[string]string
	subagents *output.SubagentsOutput
}

func (r *seedRecords) setKeyedTranscript(key, path string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.keyedTranscripts == nil {
		r.keyedTranscripts = map[string]string{}
	}
	r.keyedTranscripts[key] = path
}

func (r *seedRecords) setFiler(key, session, cwd string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.filers == nil {
		r.filers = map[string]output.Filer{}
	}
	r.filers[key] = output.Filer{Session: session, Cwd: cwd}
}

func (r *seedRecords) setTaskFile(key, path string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.taskFiles == nil {
		r.taskFiles = map[string]string{}
	}
	r.taskFiles[key] = path
}

func (r *seedRecords) setSubagents(out *output.SubagentsOutput) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.subagents = out
}
