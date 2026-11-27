package deliver

import (
	"cmp"
	"errors"
	"time"

	"github.com/elentok/gx/agentrunner/claudeui"
)

// LaunchCaps are the retype window of a launch prompt. A fresh agent may not
// list a skill yet and draws the unknown-command marker; the command did not
// run, so typing it again cannot run it twice.
type LaunchCaps struct {
	// Marker is the pane text for an unknown command; empty is claude's.
	Marker string
	// Window is how long the marker may stay on screen, counted from its first
	// sighting, before the send fails with ErrUnknownSkill.
	Window time.Duration
	// RetypeEvery is the wait between retypes; Poll is the wait between reads.
	RetypeEvery, Poll time.Duration
}

// DefaultLaunchCaps retype for about 30 seconds.
var DefaultLaunchCaps = LaunchCaps{Window: 30 * time.Second, RetypeEvery: 3 * time.Second, Poll: 500 * time.Millisecond}

// LaunchTimings are the set-fields-win overrides of a launch prompt's timings:
// the retype window and interval, plus the landed check's grace and poll. A
// zero field keeps the default. It is the one test override of both.
type LaunchTimings struct {
	Grace, Window, RetypeEvery, Poll time.Duration
}

// Caps is DefaultLaunchCaps with the set fields applied.
func (o LaunchTimings) Caps() LaunchCaps {
	lc := DefaultLaunchCaps
	lc.Window = cmp.Or(o.Window, lc.Window)
	lc.RetypeEvery = cmp.Or(o.RetypeEvery, lc.RetypeEvery)
	lc.Poll = cmp.Or(o.Poll, lc.Poll)
	return lc
}

// ProofCaps is the landed check's caps with the set fields applied.
func (o LaunchTimings) ProofCaps() claudeui.LaunchProofCaps {
	c := claudeui.DefaultLaunchProofCaps
	c.Grace = cmp.Or(o.Grace, c.Grace)
	c.UnknownGrace = cmp.Or(o.Window, DefaultLaunchCaps.Window)
	c.Poll = cmp.Or(o.Poll, c.Poll)
	return c
}

// retypable is a send result that leaves the text unsent, so a retype is safe.
func retypable(err error) bool {
	return err == nil || errors.Is(err, claudeui.ErrStartTimeout) || errors.Is(err, claudeui.ErrStuckSubmission)
}

// deliverLaunch sends once with the policy's shape, then types again while the
// pane shows the unknown-command marker, up to the window.
func deliverLaunch(t Input, text string, p Policy) error {
	lc := *p.Launch
	marker := cmp.Or(lc.Marker, claudeui.UnknownCommandMarker)
	send := func() error {
		if p.Slash != nil {
			caps := *p.Slash
			caps.IgnoreUnknown = true
			return deliverSlash(t, text, caps, p.Report)
		}
		return deliverTurn(t, text, p)
	}
	now := p.Now
	if now == nil {
		now = time.Now
	}
	err := send()
	// The window runs on the clock from the first marker sighting, so time
	// spent inside send() counts.
	var firstSeen time.Time
	lastSend := now()
	for retypable(err) {
		rows, _, rerr := t.ReadRows()
		if rerr != nil {
			return rerr
		}
		if !screenHas(rows, marker) {
			return err
		}
		if firstSeen.IsZero() {
			firstSeen = now()
		}
		if now().Sub(firstSeen) >= lc.Window {
			return errUnknown(text, marker)
		}
		if started, werr := t.WaitStart(lc.Poll); werr != nil || started {
			return werr
		}
		if now().Sub(lastSend) >= lc.RetypeEvery {
			if p.Report != nil {
				p.Report(claudeui.NudgePrompt)
			}
			err = send()
			lastSend = now()
		}
	}
	return err
}
