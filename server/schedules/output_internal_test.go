package schedules

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRunLimit_PauseThenResumeShiftsStarted(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	l := &runLimit{started: start}

	l.Resume(start.Add(time.Hour))
	if !l.started.Equal(start) {
		t.Errorf("started = %v after Resume with no pause, want %v", l.started, start)
	}

	l.Pause(start.Add(time.Minute))
	if !l.Paused() {
		t.Error("Paused() = false after Pause, want true")
	}
	l.Resume(start.Add(11 * time.Minute))
	if want := start.Add(10 * time.Minute); !l.started.Equal(want) {
		t.Errorf("started = %v, want %v", l.started, want)
	}
	if l.Paused() {
		t.Error("Paused() = true after Resume, want false")
	}
}

func TestOutputRead(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := st.OutputPath("run-7")
	if err := os.MkdirAll(filepath.Dir(out), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, []byte("all green\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "secret.log"), []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := &Schedules{State: st}
	for _, tc := range []struct {
		name, path string
		code       int
		body       string
	}{
		{"known run", outputPrefix + "run-7", http.StatusOK, "all green\n"},
		{"unknown run", outputPrefix + "run-8", http.StatusNotFound, ""},
		{"path parts", outputPrefix + "..%2Fsecret", http.StatusNotFound, ""},
		{"nested", outputPrefix + "run-7/../../secret", http.StatusNotFound, ""},
		{"not a run id", outputPrefix + "secret", http.StatusNotFound, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			s.outputRead(rec, req)
			if rec.Code != tc.code {
				t.Fatalf("status = %d, want %d", rec.Code, tc.code)
			}
			if tc.body != "" && rec.Body.String() != tc.body {
				t.Errorf("body = %q, want %q", rec.Body.String(), tc.body)
			}
		})
	}
}

func TestOutputLink(t *testing.T) {
	t.Parallel()
	for path, want := range map[string]string{
		"/state/schedules/shell-output/run-3.log": "/v1/schedules/output/run-3",
		"":        "",
		"/runs/1": "",
	} {
		if got := outputLink(path); got != want {
			t.Errorf("outputLink(%q) = %q, want %q", path, got, want)
		}
	}
}
