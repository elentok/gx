package agentfake

import (
	"bufio"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestSendControlWhenReady_RetriesWhenTheFifoIsNotThereYet(t *testing.T) {
	path := filepath.Join(t.TempDir(), "late.ctl")
	got := make(chan string, 1)
	calls := 0
	// ready says yes every time, but the resumed program only replaces the
	// stale FIFO after the first send found nothing there.
	ready := func() (string, bool) {
		calls++
		if calls == 2 {
			if err := syscall.Mkfifo(path, 0o600); err != nil {
				t.Errorf("mkfifo: %v", err)
				return path, true
			}
			f, err := os.OpenFile(path, os.O_RDWR, 0)
			if err != nil {
				t.Errorf("open: %v", err)
				return path, true
			}
			go func() {
				defer f.Close()
				line, _ := bufio.NewReader(f).ReadString('\n')
				got <- line
			}()
		}
		return path, true
	}

	if err := SendControlWhenReady(ready, Control{}); err != nil {
		t.Fatalf("SendControlWhenReady = %v, want nil", err)
	}
	select {
	case line := <-got:
		if line == "" || line[0] != '{' {
			t.Fatalf("control line = %q, want a JSON control", line)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("control never arrived")
	}
}
