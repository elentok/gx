package check

import (
	"runtime"
	"testing"
)

func TestHighLoad_IsAboveHighLoadPerCoreTimesCPUs(t *testing.T) {
	t.Parallel()
	limit := HighLoadPerCore * float64(runtime.NumCPU())
	if HighLoad(limit) {
		t.Errorf("HighLoad(%v) = true at the limit, want false", limit)
	}
	if !HighLoad(limit + 1) {
		t.Errorf("HighLoad(%v) = false above the limit, want true", limit+1)
	}
}
