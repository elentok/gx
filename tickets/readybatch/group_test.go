package readybatch_test

import (
	"testing"
	"time"

	"github.com/elentok/gx/tickets/readybatch"
)

var day0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// cand is a ticket made age days after day0, holding one follow-up of 10K.
func cand(name string, age int, files ...string) readybatch.Candidate {
	return readybatch.Candidate{
		Addresses: []string{"p:ready/" + name}, Created: day0.AddDate(0, 0, age),
		FollowUps: 1, Work: 10_000, Harness: "claude", Files: files,
	}
}

func TestChoose(t *testing.T) {
	lim := readybatch.Limits{MaxFollowUps: 4, MaxWork: 77_000}
	follow := readybatch.Follow{Files: []string{"a/x.go"}, Work: 10_000, Harness: "claude"}

	with := func(c readybatch.Candidate, edit func(*readybatch.Candidate)) readybatch.Candidate {
		edit(&c)
		return c
	}
	for name, c := range map[string]struct {
		follow readybatch.Follow
		lim    readybatch.Limits
		cands  []readybatch.Candidate
		want   int // -1 for a new ticket
	}{
		"unrelated gets a new ticket": {follow, lim, []readybatch.Candidate{cand("01", 0, "b/y.go")}, -1},
		"no candidates":               {follow, lim, nil, -1},
		"a shared file joins":         {follow, lim, []readybatch.Candidate{cand("01", 0, "b/y.go"), cand("02", 1, "a/x.go")}, 1},
		"a shared folder joins":       {follow, lim, []readybatch.Candidate{cand("01", 0, "a/z.go")}, 0},
		"root files share no folder": {
			readybatch.Follow{Files: []string{"go.mod"}, Work: 1, Harness: "claude"}, lim,
			[]readybatch.Candidate{cand("01", 0, "main.go")}, -1,
		},
		"cause beats a file": {
			readybatch.Follow{Cause: "p:ready/02", Files: follow.Files, Work: 1, Harness: "claude"}, lim,
			[]readybatch.Candidate{cand("01", 0, "a/x.go"), cand("02", 1, "b/y.go")}, 1,
		},
		"a cause that names a member follow-up": {
			readybatch.Follow{Cause: "p:follow-ups/09", Work: 1, Harness: "claude"}, lim,
			[]readybatch.Candidate{with(cand("01", 0), func(c *readybatch.Candidate) { c.Addresses = append(c.Addresses, "p:follow-ups/09") })}, 0,
		},
		"file beats folder, though the folder ticket is older": {
			follow, lim, []readybatch.Candidate{cand("01", 0, "a/z.go"), cand("02", 1, "a/x.go")}, 1,
		},
		"oldest first in a step": {
			follow, lim, []readybatch.Candidate{cand("02", 5, "a/z.go"), cand("01", 1, "a/w.go")}, 1,
		},
		"four follow-ups is full": {
			follow, lim, []readybatch.Candidate{with(cand("01", 0, "a/x.go"), func(c *readybatch.Candidate) { c.FollowUps = 4 })}, -1,
		},
		"three follow-ups still take one": {
			follow, lim, []readybatch.Candidate{with(cand("01", 0, "a/x.go"), func(c *readybatch.Candidate) { c.FollowUps = 3 })}, 0,
		},
		"exactly at the work limit joins": {
			follow, lim, []readybatch.Candidate{with(cand("01", 0, "a/x.go"), func(c *readybatch.Candidate) { c.Work = 67_000 })}, 0,
		},
		"one over the work limit does not": {
			follow, lim, []readybatch.Candidate{with(cand("01", 0, "a/x.go"), func(c *readybatch.Candidate) { c.Work = 67_001 })}, -1,
		},
		"a project override of the follow-up limit": {
			follow, readybatch.Limits{MaxFollowUps: 2, MaxWork: 77_000},
			[]readybatch.Candidate{with(cand("01", 0, "a/x.go"), func(c *readybatch.Candidate) { c.FollowUps = 2 })}, -1,
		},
		"a project override of the work limit": {
			follow, readybatch.Limits{MaxFollowUps: 4, MaxWork: 15_000},
			[]readybatch.Candidate{cand("01", 0, "a/x.go")}, -1,
		},
		"claude and codex never mix": {
			follow, lim, []readybatch.Candidate{with(cand("01", 0, "a/x.go"), func(c *readybatch.Candidate) { c.Harness = "codex" })}, -1,
		},
		"a ticket that takes none": {
			follow, lim, []readybatch.Candidate{with(cand("01", 0, "a/x.go"), func(c *readybatch.Candidate) { c.NoJoin = true })}, -1,
		},
		"a newer ticket that shares a file blocks the older folder batch": {
			follow, lim, []readybatch.Candidate{
				cand("01", 0, "a/z.go"),
				with(cand("02", 1, "a/x.go"), func(c *readybatch.Candidate) { c.FollowUps = 4 }),
			}, -1,
		},
		"a newer ticket that shares a cause blocks the older file batch": {
			readybatch.Follow{Cause: "p:ready/02", Files: follow.Files, Work: 10_000, Harness: "claude"}, lim,
			[]readybatch.Candidate{
				cand("01", 0, "a/x.go"),
				with(cand("02", 1, "b/y.go"), func(c *readybatch.Candidate) { c.FollowUps = 4 }),
			}, -1,
		},
		"a newer ticket that shares only a folder does not block": {
			follow, lim, []readybatch.Candidate{
				cand("01", 0, "a/w.go"),
				with(cand("02", 1, "a/z.go"), func(c *readybatch.Candidate) { c.FollowUps = 4 }),
			}, 0,
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, ok := readybatch.Choose(c.follow, c.lim, c.cands)
			if c.want < 0 {
				if ok {
					t.Fatalf("Choose = %d, want a new ticket", got)
				}
				return
			}
			if !ok || got != c.want {
				t.Fatalf("Choose = %d, %v; want %d", got, ok, c.want)
			}
		})
	}
}
