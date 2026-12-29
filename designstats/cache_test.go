package designstats_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/elentok/gx/designstats"
)

// reads sums the bytes a cache took from each transcript, by file name.
type reads map[string]int64

func countingCache() (*designstats.Cache, reads) {
	got := reads{}
	return &designstats.Cache{OnRead: func(path string, n int64) { got[filepath.Base(path)] += n }}, got
}

// jsonl is lines as a transcript holds them.
func jsonl(t *testing.T, lines ...line) string {
	t.Helper()
	var b strings.Builder
	for _, l := range lines {
		b.Write(marshal(t, l))
		b.WriteByte('\n')
	}
	return b.String()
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

func requested(l line, id string) line {
	l["requestId"] = id
	return l
}

// assertSameAsFullRead compares what cache gives with what a new one does.
func assertSameAsFullRead(t *testing.T, cache *designstats.Cache, homes designstats.Homes, main string) {
	t.Helper()
	got, err := cache.SessionSteps(main)
	if err != nil {
		t.Fatal(err)
	}
	want, err := designstats.SessionSteps(main)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("steps = %+v, full read gives %+v", got, want)
	}
	stats, err := cache.Scanner(homes).Measure("demo", "shiny", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if full := measureDesign(t, homes); !reflect.DeepEqual(stats, full) {
		t.Errorf("stats = %+v, full read gives %+v", stats, full)
	}
}

func TestTranscriptCache_AppendedLinesMatchAFullRead(t *testing.T) {
	t.Parallel()
	homes := newHomes(t)
	main := designMain(t, homes, "main", prompt(0), response(10, "m1", bash("c1", "gx agent step spec")))
	writeSubagent(t, main, "agent-claim", "claim check pass 1", requested(response(15, "s1"), "r1"))
	sub := filepath.Join(strings.TrimSuffix(main, ".jsonl"), "subagents", "agent-claim.jsonl")
	cache, got := countingCache()
	assertSameAsFullRead(t, cache, homes, main)

	clear(got)
	assertSameAsFullRead(t, cache, homes, main)
	if len(got) != 0 {
		t.Errorf("unchanged transcripts read %v, want none", got)
	}

	repeated := jsonl(t, result(20, "c1"), response(30, "m1", bash("c2", "ls")))
	later := jsonl(t, response(40, "m2", bash("c3", "gx agent step create-tickets")))
	torn, rest := later[:len(later)/2], later[len(later)/2:]
	appendText(t, main, repeated+torn)
	subLines := jsonl(t, requested(response(35, "s2"), "r2"))
	appendText(t, sub, subLines)
	clear(got)
	if _, err := cache.SessionSteps(main); err != nil {
		t.Fatal(err)
	}
	want := reads{"main.jsonl": int64(len(repeated + torn)), "agent-claim.jsonl": int64(len(subLines))}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("read %v after an append, want %v", got, want)
	}
	assertSameAsFullRead(t, cache, homes, main)

	appendText(t, main, rest)
	clear(got)
	if _, err := cache.SessionSteps(main); err != nil {
		t.Fatal(err)
	}
	// The torn line is read again, from its start.
	if want := (reads{"main.jsonl": int64(len(later))}); !reflect.DeepEqual(got, want) {
		t.Errorf("read %v after the torn line was completed, want %v", got, want)
	}
	assertSameAsFullRead(t, cache, homes, main)
}

func TestTranscriptCache_TruncatedFileIsReadFromTheStart(t *testing.T) {
	t.Parallel()
	homes := newHomes(t)
	main := designMain(t, homes, "main", prompt(0), response(10, "m1", bash("c1", "gx agent step spec")))
	cache, got := countingCache()
	assertSameAsFullRead(t, cache, homes, main)

	shorter := jsonl(t, prompt(5))
	writeFile(t, main, []byte(shorter))
	clear(got)
	if _, err := cache.SessionSteps(main); err != nil {
		t.Fatal(err)
	}
	if want := (reads{"main.jsonl": int64(len(shorter))}); !reflect.DeepEqual(got, want) {
		t.Errorf("read %v of a truncated file, want %v", got, want)
	}
	assertSameAsFullRead(t, cache, homes, main)
}
