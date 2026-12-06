package nativerunner

import (
	"time"

	"github.com/elentok/gx/harness"
)

// LaunchProbe runs the claude launch against the holder in dir, whose process
// is pid and whose exit closes exited. Tests outside this package use it to
// drive the launch with a fake holder socket; nothing else calls it.
func LaunchProbe(poll time.Duration, dir string, pid int, exited chan struct{}) error {
	l := ptyLauncher{poll: poll, startTimeout: 10 * time.Second}
	ss := &ptySession{holderPID: pid, exited: exited}
	return l.launch(ss, dir, dir, harness.Claude, nil)
}
