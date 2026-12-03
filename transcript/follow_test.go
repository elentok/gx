package transcript

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"
)

type recorded struct {
	generation int
	lines      []string
	buffers    []*byte
}

type recorder struct {
	recorded
	onAdd func(line string)
}

func (r *recorder) Add(line []byte) {
	if r.onAdd != nil {
		r.onAdd(string(line))
	}
	r.lines = append(r.lines, string(line))
	r.buffers = append(r.buffers, unsafe.SliceData(line))
}

func (r *recorder) Snapshot() recorded {
	return recorded{r.generation, slices.Clone(r.lines), slices.Clone(r.buffers)}
}

func newRecordingFollower(onAdd func(string)) *Follower[recorded] {
	var mu sync.Mutex
	generation := 0
	return NewFollower(func() FollowState[recorded] {
		mu.Lock()
		defer mu.Unlock()
		generation++
		return &recorder{recorded: recorded{generation: generation}, onAdd: onAdd}
	})
}

func appendText(t *testing.T, path, text string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
}

func follow(t *testing.T, f *Follower[recorded], path string, generation int, lines ...string) recorded {
	t.Helper()
	got, err := f.Read(path)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if got.generation != generation || !slices.Equal(got.lines, lines) {
		t.Fatalf("state = generation %d %q, want generation %d %q", got.generation, got.lines, generation, lines)
	}
	return got
}

func TestFollower_FeedsEachCompleteLineOnce(t *testing.T) {
	path := writeTranscript(t, "one")
	f := newRecordingFollower(nil)
	first := follow(t, f, path, 1, "one\n")

	appendText(t, path, "two\nthr")
	follow(t, f, path, 1, "one\n", "two\n")
	appendText(t, path, "ee\n")
	follow(t, f, path, 1, "one\n", "two\n", "three\n")
	follow(t, f, path, 1, "one\n", "two\n", "three\n")

	if !slices.Equal(first.lines, []string{"one\n"}) {
		t.Fatalf("an earlier snapshot changed: %q", first.lines)
	}
}

func TestFollower_ReusesTheLineBuffer(t *testing.T) {
	long := strings.Repeat("x", 200*1024)
	path := writeTranscript(t, long, "short")
	f := newRecordingFollower(nil)
	follow(t, f, path, 1, long+"\n", "short\n")
	appendText(t, path, "later\n")
	got := follow(t, f, path, 1, long+"\n", "short\n", "later\n")

	if got.buffers[0] != got.buffers[1] || got.buffers[0] != got.buffers[2] {
		t.Fatalf("line buffers differ: %p", got.buffers)
	}
}

func TestFollower_StartsOverAfterShrinkAndReplace(t *testing.T) {
	path := writeTranscript(t, "one", "two")
	f := newRecordingFollower(nil)
	follow(t, f, path, 1, "one\n", "two\n")

	if err := os.WriteFile(path, []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	follow(t, f, path, 2, "new\n")

	other := filepath.Join(filepath.Dir(path), "other.jsonl")
	if err := os.WriteFile(other, []byte("six\nten\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(other, path); err != nil {
		t.Fatal(err)
	}
	follow(t, f, path, 3, "six\n", "ten\n")
}

func TestFollower_DropsAnEntryNotReadWithinTheIdleLimit(t *testing.T) {
	path, other := writeTranscript(t, "one"), writeTranscript(t, "other")
	f := newRecordingFollower(nil)
	now := time.Unix(1000, 0)
	f.Clock = func() time.Time { return now }
	follow(t, f, path, 1, "one\n")

	// Each read restarts the limit.
	for range 2 {
		now = now.Add(IdleLimit)
		follow(t, f, path, 1, "one\n")
	}

	follow(t, f, other, 2, "other\n")
	now = now.Add(IdleLimit + time.Second)
	follow(t, f, path, 3, "one\n")
	if got := f.entries.Len(); got != 1 {
		t.Fatalf("entries = %d, want only the one just read", got)
	}
}

func TestMessageLines_KeepsOneLinePerMessageAtItsLatestPosition(t *testing.T) {
	var m MessageLines
	add := func(id string, input int) {
		m.Add(fmt.Appendf(nil, `{"type":"assistant","timestamp":"2026-01-01T00:00:00Z","message":{"id":%q,"usage":{"input_tokens":%d}}}`, id, input))
	}
	add("a", 1)
	add("b", 2)
	add("a", 3)
	add("c", 4)
	add("a", 5)
	add("b", 6)

	var got []int
	for line := range m.All() {
		got = append(got, line.Usage.InputTokens)
	}
	if want := []int{4, 5, 6}; !slices.Equal(got, want) {
		t.Fatalf("All() = %v, want %v", got, want)
	}
	if len(m.lines) != 3 {
		t.Fatalf("kept %d lines, want one per message", len(m.lines))
	}
}

func TestFollower_ReportsAMissingFile(t *testing.T) {
	_, err := newRecordingFollower(nil).Read(filepath.Join(t.TempDir(), "gone.jsonl"))
	if !os.IsNotExist(err) {
		t.Fatalf("err = %v, want not-exist", err)
	}
}

func TestFollower_ASlowFileDoesNotBlockAnotherAndConcurrentReadsFeedOnce(t *testing.T) {
	slow, quick := writeTranscript(t, "slow"), writeTranscript(t, "quick")
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	f := newRecordingFollower(func(line string) {
		if line == "slow\n" {
			once.Do(func() { close(entered) })
			<-release
		}
	})

	results := make(chan recorded, 4)
	read := func(path string) {
		got, err := f.Read(path)
		if err != nil {
			t.Error(err)
		}
		results <- got
	}
	await := func() recorded {
		t.Helper()
		select {
		case got := <-results:
			return got
		case <-time.After(5 * time.Second):
			t.Fatal("read did not return")
			return recorded{}
		}
	}

	go read(slow)
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the slow file's line was never fed")
	}
	go read(slow)
	go read(quick)
	if got := await(); !slices.Equal(got.lines, []string{"quick\n"}) {
		t.Errorf("quick = %q", got.lines)
	}
	close(release)
	for range 2 {
		if got := await(); !slices.Equal(got.lines, []string{"slow\n"}) {
			t.Errorf("slow = %q", got.lines)
		}
	}
}
