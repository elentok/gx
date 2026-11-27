package syshealth

import (
	"os"
	"os/exec"
	"testing"
)

func TestPidAlive(t *testing.T) {
	exited := exec.Command("true")
	if err := exited.Run(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		pid  int
		want bool
	}{
		{"own pid", os.Getpid(), true},
		{"own process group", 0, false},
		{"all processes", -1, false},
		{"waited-for child", exited.Process.Pid, false},
		{"pid 1", 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := PidAlive(tc.pid); got != tc.want {
				t.Errorf("PidAlive(%d) = %v, want %v", tc.pid, got, tc.want)
			}
		})
	}
}
