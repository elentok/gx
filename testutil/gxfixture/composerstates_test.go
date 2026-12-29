package main

import (
	"image/png"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/gxfixture/catalog"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

func TestComposerStates(t *testing.T) {
	t.Parallel()
	r := sharedComposer(t)
	list := r.Sessions(t)
	pages := r.Pages()
	for name, m := range map[string]string{
		"design_demo_composer_idle":     spec.ComposerIdleMap,
		"design_demo_composer_continue": spec.ComposerContinueMap,
		"design_demo_composer_working":  spec.ComposerWorkingMap,
	} {
		if !strings.HasSuffix(pages[name], "#/d/"+m) {
			t.Errorf("pages[%q] = %q, want the Design page of %s", name, pages[name], m)
		}
	}
	idle := slices.IndexFunc(list, func(s wire.SessionInfo) bool { return s.Name == "idle chat" })
	if idle < 0 || !strings.HasSuffix(pages["session_idle_chat"], "#/agents/"+list[idle].ID) {
		t.Errorf("pages[session_idle_chat] = %q, want the idle chat's agent page", pages["session_idle_chat"])
	}
	var chats, designs int
	var withImages []wire.SessionInfo
	for _, s := range list {
		if s.Design {
			designs++
			continue
		}
		chats++
		for _, m := range r.Chat(t, s.ID).Messages {
			if len(m.Images) > 0 {
				withImages = append(withImages, s)
				if len(m.Images) == 3 {
					// Seam 3: the failed upload is the last image, a placeholder with no saved file.
					if got := m.Images[2]; !got.Placeholder || m.Images[0].Placeholder || m.Images[1].Placeholder {
						t.Errorf("three-image message = %+v, want only the last a placeholder", m.Images)
					}
				}
			}
		}
	}
	if designs == 0 || chats == 0 {
		t.Fatalf("sessions = %+v, want a Chat and a Design session", list)
	}
	if len(withImages) != 2 {
		t.Fatalf("sessions with images = %d, want 2", len(withImages))
	}
	// Seam 2: one saved image is taller than twice its width.
	tall := false
	for _, s := range withImages {
		for _, name := range r.ImageFiles(t, s.ID) {
			f, err := os.Open(name)
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := png.DecodeConfig(f)
			_ = f.Close()
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Height > 2*cfg.Width {
				tall = true
			}
		}
	}
	if !tall {
		t.Error("no saved image is taller than twice its width")
	}
}

func byDesign(list []wire.SessionInfo, flowKey string) wire.SessionInfo {
	for _, s := range list {
		if s.Design && s.FlowKey == flowKey {
			return s
		}
	}
	return wire.SessionInfo{}
}

// Seam 1: the usage Designs, the priced idle Chat and the working Design with a queued note.
func TestComposerStates_UsageStates(t *testing.T) {
	t.Parallel()
	r := sharedComposer(t)
	byName := map[string]wire.SessionInfo{}
	testutil.WaitFor(t, 30*time.Second, "the working Design to show its queued note", func() bool {
		byName = map[string]wire.SessionInfo{}
		for _, s := range r.Sessions(t) {
			byName[s.Name] = s
		}
		return byName["working design"].Next != nil
	})
	cost := func(name string) float64 {
		s := byName[name]
		if s.Usage == nil || s.Usage.EstimatedCost == nil {
			t.Fatalf("%s usage = %+v, want an estimated cost", name, s.Usage)
		}
		return *s.Usage.EstimatedCost
	}
	if c := cost("cost orange"); c <= 5 || c >= 15 {
		t.Errorf("orange Design cost = %v, want over the $5 limit and under $15", c)
	}
	if c := cost("cost red"); c <= 15 {
		t.Errorf("red Design cost = %v, want over the $15 limit", c)
	}
	if c := cost("idle chat"); c <= 0 || byName["idle chat"].ContextTokens == nil {
		t.Errorf("idle chat cost = %v context %v, want a cost and a context reading", c, byName["idle chat"].ContextTokens)
	}
	for _, name := range []string{"cost orange", "cost red", "working design"} {
		if s := byName[name]; !s.Design {
			t.Errorf("%s = %+v, want a Design session", name, s)
		}
	}
	w := byName["working design"]
	if w.Status.State != wire.SessionWorking || w.Next.Text != spec.ComposerQueuedNote {
		t.Errorf("working Design = state %v next %+v, want Working with the queued note", w.Status.State, w.Next)
	}
	if len(w.Next.Images) != 1 || w.Usage == nil || w.ContextTokens == nil {
		t.Errorf("working Design = images %v usage %+v context %v, want a queued thumbnail and usage", w.Next.Images, w.Usage, w.ContextTokens)
	}
	// The long-model chat and the Continue Design show a ring and a cost near $6.40.
	for _, name := range []string{"long model"} {
		if c := cost(name); c < 6 || c > 7 || byName[name].ContextTokens == nil {
			t.Errorf("%s cost = %v context %v, want near $6.40 and a ring", name, c, byName[name].ContextTokens)
		}
	}
	if s := byName["working no usage"]; s.Status.State != wire.SessionWorking || s.Usage != nil || s.Next == nil || s.Next.Text != spec.ComposerQueuedNote || len(s.Next.Images) == 0 {
		t.Errorf("working no-usage chat = state %v usage %+v next %+v, want Working, no usage and a queued note with an image", s.Status.State, s.Usage, s.Next)
	}
	// The idle and Continue Designs show a Sonnet cost near $1.84 and an amber ring.
	all := r.Sessions(t)
	for _, m := range []string{spec.ComposerIdleMap, spec.ComposerContinueMap} {
		d := byDesign(all, m)
		if d.Usage == nil || d.Usage.EstimatedCost == nil || d.ContextTokens == nil {
			t.Fatalf("Design %s usage = %+v context %v, want a cost and a ring", m, d.Usage, d.ContextTokens)
		}
		if c := *d.Usage.EstimatedCost; c < 1.8 || c > 1.9 {
			t.Errorf("Design %s cost = %v, want near $1.84", m, c)
		}
		if *d.ContextTokens < 110_000 {
			t.Errorf("Design %s context = %v, want an amber ring near 128K", m, *d.ContextTokens)
		}
	}
	if d := byDesign(all, spec.ComposerWorkingMap); d.FlowKey == "" || d.Status.State != wire.SessionWorking {
		t.Errorf("working Design = %+v, want a Working Design linked to its map", d.Status)
	}
	// The old sessions are unchanged.
	if s := byName["no usage"]; s.Usage != nil {
		t.Errorf("no-usage chat usage = %+v, want none", s.Usage)
	}
}

// Seam 1 and 2: each core state is visible through the session API.
func TestComposerStates_CoreStates(t *testing.T) {
	t.Parallel()
	r := sharedComposer(t)
	byName := map[string]wire.SessionInfo{}
	byMap := map[string]wire.SessionInfo{}
	// Each Design gets its card on its own, after its turn: wait for the countdown and for Continue.
	testutil.WaitFor(t, 30*time.Second, "countdown Design with a countdown and Continue Design with Continue", func() bool {
		byName, byMap = map[string]wire.SessionInfo{}, map[string]wire.SessionInfo{}
		for _, s := range r.Sessions(t) {
			byName[s.Name] = s
			if s.Design {
				byMap[s.FlowKey] = s
			}
		}
		return byMap[spec.ComposerCountdownMap].AutoAdvanceAt != nil && byMap[spec.ComposerContinueMap].Actionable.DesignContinue
	})
	for _, m := range []string{spec.ComposerIdleMap, spec.ComposerContinueMap, spec.ComposerCountdownMap, spec.ComposerNoticeMap} {
		s, ok := byMap[m]
		if !ok || !s.Design || s.Status.State != wire.SessionIdle {
			t.Errorf("Design %s = %+v (found %v), want an idle Design session", m, s.Status, ok)
		}
	}
	idle, cont := byMap[spec.ComposerIdleMap], byMap[spec.ComposerContinueMap]
	if idle.Actionable.DesignContinue || idle.AutoAdvanceAt != nil {
		t.Errorf("idle Design offers Continue or a countdown: %+v", idle.Actionable)
	}
	if !cont.Actionable.DesignContinue || cont.AutoAdvance || cont.AutoAdvanceAt != nil {
		t.Errorf("Continue Design: continue=%v auto=%v at=%v, want Continue offered with no countdown", cont.Actionable.DesignContinue, cont.AutoAdvance, cont.AutoAdvanceAt)
	}
	// Seam 2: the countdown is running. The shared fixture has aged by an
	// unknown time, so only the full delay bounds what is left.
	cd := byMap[spec.ComposerCountdownMap]
	want, _ := time.ParseDuration(spec.ComposerAutoAdvanceDelay)
	if left := time.Until(*cd.AutoAdvanceAt); !cd.AutoAdvance || left <= 0 || left > want {
		t.Errorf("countdown Design: auto=%v, %v left, want a running countdown of up to %v", cd.AutoAdvance, left, want)
	}
	// The notice Design's countdown was stopped by a model switch.
	if n := byMap[spec.ComposerNoticeMap]; n.AutoAdvanceAt != nil || !n.ModelSwitched {
		t.Errorf("notice Design: at=%v switched=%v, want no countdown after a model switch", n.AutoAdvanceAt, n.ModelSwitched)
	}
	// Locked: the Agents page locks every gx-driven session, a Design among them.
	if !cd.Design || cd.Queue {
		t.Errorf("countdown Design = design %v queue %v, want a Design session", cd.Design, cd.Queue)
	}
	if s := byName["idle chat"]; s.Design || s.Status.State != wire.SessionIdle || !s.OffersHistory || s.Usage == nil {
		t.Errorf("idle chat = %+v, want an idle Chat with History and a usage reading", s)
	}
	if s := byName["no usage"]; s.Design || s.Usage != nil {
		t.Errorf("no-usage chat usage = %+v, want none", s.Usage)
	}
	if s := byName["long model"]; len(s.Model) < 40 || s.Model != catalog.ComposerLongModel {
		t.Errorf("long-model chat model = %q, want %q", s.Model, catalog.ComposerLongModel)
	}
	if s := byName["fix chat"]; s.FixOf == "" || s.OffersHistory {
		t.Errorf("fix chat = fix_of %q history %v, want a Fix chat with no History", s.FixOf, s.OffersHistory)
	}
}

// Every session of composer-states reads a header ring and a cost, but the four
// that stand for a missing reading or only hold images.
func TestComposerStates_UsageReadings(t *testing.T) {
	t.Parallel()
	r := sharedComposer(t)
	var missing []string
	testutil.WaitFor(t, 60*time.Second, "every session to read its usage", func() bool {
		missing = nil
		for _, s := range r.Sessions(t) {
			if s.Usage == nil || s.Usage.EstimatedCost == nil || s.ContextTokens == nil {
				missing = append(missing, s.Name)
			}
		}
		slices.Sort(missing)
		return slices.Equal(missing, []string{"Claude Code", "no usage", "tall image", "working no usage"})
	})
}

// The failure, held-queue and question states of the mock checks.
func TestComposerStates_FailureStates(t *testing.T) {
	t.Parallel()
	r := sharedComposer(t)
	byName := map[string]wire.SessionInfo{}
	testutil.WaitFor(t, 60*time.Second, "the failure sessions to settle", func() bool {
		byName = map[string]wire.SessionInfo{}
		for _, s := range r.Sessions(t) {
			byName[s.Name] = s
		}
		return byName["waiting idle design"].Actionable.Grilling && byName["held working"].Next != nil
	})
	if s := byName["delivery uncertain"]; s.Actionable.Kind != wire.DeliveryMaybeSent || s.Status.State != wire.SessionIdle {
		t.Errorf("delivery uncertain = %v %+v, want an idle session with the maybe-sent card", s.Status.State, s.Actionable)
	}
	if s := byName["failed session"]; s.Status.State != wire.SessionExited || s.Failure == nil || s.Failure.Kind != wire.FailureKindCrashed {
		t.Errorf("failed session = %v %+v, want Exited with a crashed failure", s.Status.State, s.Failure)
	}
	if s := byName["held idle"]; s.Status.State != wire.SessionIdle || s.Next == nil || !s.Next.Held || s.Next.Text != spec.ComposerHeldNote {
		t.Errorf("held idle = %v %+v, want an idle session with a held Next prompt", s.Status.State, s.Next)
	}
	if s := byName["held working"]; s.Status.State != wire.SessionWorking || !s.Next.Held {
		t.Errorf("held working = %v %+v, want a Working session with a held Next prompt", s.Status.State, s.Next)
	}
	for name, want := range map[string]string{
		"waiting idle chat": wire.SessionIdle, "waiting idle design": wire.SessionIdle,
		"waiting busy chat": wire.SessionWorking, "waiting busy design": wire.SessionWorking, "failed task chat": wire.SessionWorking,
	} {
		if got := byName[name].Status.State; got != want {
			t.Errorf("%s = %v, want %v", name, got, want)
		}
	}
	for _, name := range []string{"waiting idle design", "waiting busy design"} {
		if !byName[name].Design {
			t.Errorf("%s is not a Design session", name)
		}
	}
	for _, name := range []string{"waiting idle chat", "waiting busy chat", "waiting idle design", "waiting busy design"} {
		if chat := r.Chat(t, byName[name].ID); len(chat.Questions) == 0 {
			t.Errorf("%s shows no open question card", name)
		}
	}
	if s := byName["working long model"]; s.Model != catalog.ComposerLongModel || s.Next == nil || s.Status.State != wire.SessionWorking {
		t.Errorf("working long model = model %q next %+v state %v, want the long model, a queued note and Working", s.Model, s.Next, s.Status.State)
	}
}
