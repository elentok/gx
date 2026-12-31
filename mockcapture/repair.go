package mockcapture

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/schema"
)

// RepairRequest says which stored state to take again. Mock is absolute.
type RepairRequest struct {
	Mock, State string
	// StateHash is the state's mockmisses.StateHashes entry that the repair's
	// differences were read against. The repair refuses a state that has another
	// one by the time it writes.
	StateHash string
	// StartFixture is as SaveRequest.StartFixture.
	StartFixture FixtureStarter
	// MayDrop says whether the new picture may lack a part the stored state has.
	// Nil lets none go.
	MayDrop func(part string) bool
	// Record keeps what the repair replaced. It runs once the new state passed
	// its render check and before Mock changes, so its error leaves Mock as it was.
	Record func(Repaired) error
}

// Repaired is what one repair replaces and shows.
type Repaired struct {
	Width      int
	OldSection string
	Commit     string
	Time       time.Time
	// The pictures are files that are gone once Record returns.
	BeforePicture, AfterPicture string
	// The boxes are where each part of the state sits on each picture.
	BeforeBoxes, AfterBoxes map[string]mockreview.Box
}

// Repair replaces one full state of a stored mock with a capture of the built
// page at b.Dir. Every other byte stays as the mock has it at the time of the
// write, so only this state's results go stale. Mock is untouched on any error.
func Repair(ctx context.Context, b Browser, req RepairRequest, w io.Writer) error {
	src, err := os.ReadFile(req.Mock)
	if err != nil {
		return err
	}
	states, err := Parse(src)
	if err != nil {
		return fmt.Errorf("%s: %w", req.Mock, err)
	}
	i := slices.IndexFunc(states, func(s State) bool { return s.Name == req.State })
	if i < 0 || states[i].Scenario == "" {
		return fmt.Errorf("%s holds no state %q with a fixture scenario", req.Mock, req.State)
	}
	old := states[i]
	now := time.Now()
	// Only for its refusal of a stale build: the file's own stamp stays.
	if _, err := saveStamp(b.Dir, now); err != nil {
		return err
	}
	root, err := git.Toplevel(b.Dir)
	if err != nil {
		return err
	}
	commit, err := git.RevParse(root, "HEAD")
	if err != nil {
		return err
	}
	branch, err := git.CurrentBranch(root)
	if err != nil {
		return err
	}
	// An absent list means the mock clicks; an empty one would be stored as none.
	build := old.BuildClicks
	if build == nil {
		build = old.Clicks
	}
	open := fixtureState{
		Name: old.Name, Width: old.Width, Height: old.Height, Scenario: old.Scenario, Page: old.Page,
		Clicks: build, SizeReason: old.SizeReason, Highlight: old.Highlight,
		keep: keptParts(old, req.MayDrop),
	}
	start := req.StartFixture
	if start == nil {
		start = StartGxFixture
	}
	got, err := captureFixtureState(ctx, b, start, open, nil)
	if err != nil {
		return fmt.Errorf("state %q: %w", req.State, err)
	}
	open.Clicks, open.BuildClicks = old.Clicks, build
	attrs, err := openFieldAttrs(open, []string{
		"branch", branch, "commit", strings.TrimSpace(commit), "time", now.UTC().Format(time.RFC3339),
	})
	if err != nil {
		return err
	}
	var saved savedStates
	saved.add(old.Name, old.Width, old.Height, attrs, variantFields{}, nil, got)

	head, _, tail, err := splitState(req.Mock, src, req.State)
	if err != nil {
		return err
	}
	// Only for the checks of the new state: replaceState writes the mock.
	page := head + strings.TrimSuffix(saved.sections[0].text, "\n") + tail
	if err := checkKeptParts(old, []byte(page), req.MayDrop); err != nil {
		return err
	}
	shots, err := os.MkdirTemp("", "gx-mock-repair-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(shots)
	// The screenshots need an open session.
	if b.Session == "" {
		own, closeSession, err := openOwnSession(b)
		// A failed close is dropped: an error here would deny a write that happened.
		defer func() { _ = closeSession() }()
		if err != nil {
			return err
		}
		b = own
	}
	before := filepath.Join(shots, "before")
	var beforeBoxes, afterBoxes map[string]mockreview.Box
	first := ShootRequest{File: req.Mock, Out: before, States: []string{req.State},
		Boxes: func(_ string, parts map[string]mockreview.Box) { beforeBoxes = parts }}
	if err := Shoot(b, first, io.Discard); err != nil {
		return fmt.Errorf("state %q before the repair: %w", req.State, err)
	}
	after := filepath.Join(shots, "after")
	save := SaveRequest{Out: req.Mock, Shots: after, replace: func() error {
		return replaceState(req, strings.TrimSuffix(saved.sections[0].text, "\n"), Repaired{
			Width: old.Width, Commit: strings.TrimSpace(commit), Time: now.UTC(),
			BeforePicture: stateImage(before, req.State), AfterPicture: stateImage(after, req.State),
			BeforeBoxes: beforeBoxes, AfterBoxes: afterBoxes,
		})
	}}
	return writeChecked(b, save, page, page, ShootRequest{States: []string{req.State},
		Boxes: func(_ string, parts map[string]mockreview.Box) { afterBoxes = parts }}, w)
}

// StateChanged refuses a repair of a state that was edited after it was read.
func StateChanged(state string) error {
	return fmt.Errorf("repair refused: state %q changed in the stored mock during this run: run the command again", state)
}

// replaceState puts section in place of the state in the mock as it is now, not
// as the capture found it, so that a write made meanwhile stays.
func replaceState(req RepairRequest, section string, done Repaired) error {
	unlock, err := schema.LockTicket(req.Mock)
	if err != nil {
		return err
	}
	defer unlock()
	split := func() (head, old, tail string, err error) {
		src, err := os.ReadFile(req.Mock)
		if err != nil {
			return "", "", "", err
		}
		if mockmisses.StateHashesOf(src)[req.State] != req.StateHash {
			return "", "", "", StateChanged(req.State)
		}
		return splitState(req.Mock, src, req.State)
	}
	// Before Record, so that a refusal leaves no record.
	_, old, _, err := split()
	if err != nil {
		return err
	}
	if req.Record != nil {
		done.OldSection = old
		if err := req.Record(done); err != nil {
			return err
		}
	}
	// Again, as Record takes time and a hand edit holds no lock.
	head, _, tail, err := split()
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(req.Mock, []byte(head+section+tail))
}

// splitState cuts src around the element of a full state of the mock.
func splitState(mock string, src []byte, state string) (head, element, tail string, err error) {
	spans, err := stateSpans(src)
	if err != nil {
		return "", "", "", err
	}
	i := slices.IndexFunc(spans, func(s stateSpan) bool { return s.name == state && !s.variant })
	if i < 0 {
		return "", "", "", fmt.Errorf("%s: no element of state %q", mock, state)
	}
	return string(src[:spans[i].start]), string(src[spans[i].start:spans[i].end]), string(src[spans[i].end:]), nil
}

// RestoreState puts section back as the element of a full state of mock. It has
// no render check: section is what the mock held before a repair.
func RestoreState(mock, state, section string) error {
	unlock, err := schema.LockTicket(mock)
	if err != nil {
		return err
	}
	defer unlock()
	src, err := os.ReadFile(mock)
	if err != nil {
		return err
	}
	head, _, tail, err := splitState(mock, src, state)
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(mock, []byte(head+section+tail))
}

// checkKeptParts refuses a page whose state lacks a part of old.
func checkKeptParts(old State, page []byte, mayDrop func(part string) bool) error {
	states, err := Parse(page)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(states, func(s State) bool { return s.Name == old.Name })
	if i < 0 {
		return fmt.Errorf("the new picture has no state %q", old.Name)
	}
	for _, part := range old.Parts {
		if !slices.Contains(states[i].Parts, part) && (mayDrop == nil || !mayDrop(part)) {
			return fmt.Errorf("repair refused: the new picture of state %q drops part %q, and no answer from the Person removes it", old.Name, part)
		}
	}
	return nil
}
