package claudedoctor

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/elentok/gx/nativerunner/holder"
)

func pass(Input) (string, bool) { return "ok", true }
func fail(Input) (string, bool) { return "broken", false }

func TestRun_DefaultTableAgainstFixtures(t *testing.T) {
	t.Parallel()
	src, err := FixtureSource()
	if err != nil {
		t.Fatalf("FixtureSource: %v", err)
	}
	results := Run(Table, "headless", src)
	if len(results) == 0 {
		t.Fatal("no headless checks ran")
	}
	for _, r := range results {
		if r.Status == Fail {
			t.Errorf("%s failed on fixtures: %s", r.Name, r.Detail)
		}
	}
}

func TestHeadlessChecks_FixtureChecksPassAndLiveChecksSkip(t *testing.T) {
	t.Parallel()
	src, err := FixtureSource()
	if err != nil {
		t.Fatalf("FixtureSource: %v", err)
	}
	modes := map[string]Mode{}
	for _, c := range Table {
		modes[c.Name] = c.Mode
	}
	for _, r := range Run(Table, "headless", src) {
		want := Pass
		if modes[r.Name] == Live {
			want = Skip
		}
		if r.Status != want {
			t.Errorf("%s (%s): status %s (%s), want %s", r.Name, modes[r.Name], r.Status, r.Detail, want)
		}
	}
	for _, name := range []string{"transcript-written", "survives-launcher-exit", "survives-launchctl-kickstart", "print-mode-hooks-blocked"} {
		if modes[name] != Live {
			t.Errorf("%s should be a live check", name)
		}
	}
}

func TestPtyChecks_OnFixtures(t *testing.T) {
	t.Parallel()
	src, err := FixtureSource()
	if err != nil {
		t.Fatalf("FixtureSource: %v", err)
	}
	want := map[string]Status{"pid-status": Pass, "trust-screen": Pass, "composer-marker": Pass, "permission-dialog": Pass, "rate-limit-transcript": Pass, "image-paste": Pass, "image-paste-slash-record": Skip, "holder-survives-kickstart": Skip,
		"question-dialog-single": Pass, "question-dialog-multi-question": Pass, "question-dialog-multi-select": Pass,
		"question-dialog-review": Pass, "question-dialog-preview": Pass, "question-dialog-panel": Pass, "permission-dialog-panel": Pass}
	got := map[string]Result{}
	for _, r := range Run(Table, "pty", src) {
		got[r.Name] = r
	}
	for name, status := range want {
		if got[name].Status != status {
			t.Errorf("%s: %+v, want %s", name, got[name], status)
		}
	}
	if d := got["holder-survives-kickstart"].Detail; d != "live only" {
		t.Errorf("holder-survives-kickstart detail = %q", d)
	}
}

func TestCheckComposerMarker_FailsOnATrustDialogDrawnWithTheMarker(t *testing.T) {
	t.Parallel()
	src, err := FixtureSource()
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct {
		session string
		ok      bool
		want    string
	}{
		"recorded startup":               {"pty-startup", true, "composer marker"},
		"trust dialog with NBSP after ❯": {"pty-startup-trust-nbsp", false, "startup menu"},
		"recording without raw output":   {"pty-trust", false, "no composer marker"},
	}
	for name, c := range cases {
		rec, err := src.Session(c.session)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		detail, ok := checkComposerMarker(Input{Recording: rec})
		if ok != c.ok || !strings.Contains(detail, c.want) {
			t.Errorf("%s: ok=%v detail=%q, want ok=%v mentioning %q", name, ok, detail, c.ok, c.want)
		}
	}
}

func TestCheckRateLimitTranscript_FailsWithoutARateLimit(t *testing.T) {
	t.Parallel()
	events := func(lines ...string) Input {
		var raw []json.RawMessage
		for _, l := range lines {
			raw = append(raw, json.RawMessage(l))
		}
		return Input{Recording: Recording{Events: raw}}
	}
	reply := `{"type":"assistant","timestamp":"2026-10-11T07:00:00.000Z","message":{"content":"Done."}}`
	serverErr := `{"type":"assistant","timestamp":"2026-10-11T07:02:00.000Z","isApiErrorMessage":true,"error":"server_error","message":{"content":"API Error"}}`
	for name, in := range map[string]Input{
		"no events":        {},
		"only a reply":     events(reply),
		"not a rate limit": events(reply, serverErr),
	} {
		if detail, ok := checkRateLimitTranscript(in); ok {
			t.Errorf("%s: passed (%s)", name, detail)
		}
	}
}

func TestCheckImagePaste_FailsWithoutChipOrImageBlock(t *testing.T) {
	t.Parallel()
	src, _ := FixtureSource()
	good, err := src.Session("pty-image-paste")
	if err != nil {
		t.Fatal(err)
	}
	textOnly := []json.RawMessage{json.RawMessage(`{"type":"user","message":{"role":"user","content":[{"type":"text","text":"[Image #1] "}]}}`)}
	jpeg := []json.RawMessage{json.RawMessage(`{"type":"user","message":{"role":"user","content":[{"type":"image","source":{"media_type":"image/jpeg"}}]}}`)}
	cases := map[string]struct {
		rec  Recording
		want string
	}{
		"no image block": {Recording{Events: textOnly, Frames: good.Frames}, "no image block"},
		"wrong type":     {Recording{Events: jpeg, Frames: good.Frames}, "image/jpeg"},
		"no chip":        {Recording{Events: good.Events, Frames: []string{"> "}}, "chip"},
	}
	for name, c := range cases {
		detail, ok := checkImagePaste(Input{Recording: c.rec})
		if ok || !strings.Contains(detail, c.want) {
			t.Errorf("%s: ok=%v detail=%q, want a failure mentioning %q", name, ok, detail, c.want)
		}
	}
	if detail, ok := checkImagePaste(Input{Recording: good}); !ok {
		t.Errorf("recorded paste failed: %s", detail)
	}
}

func TestCheckImageSlash_NeverFails(t *testing.T) {
	t.Parallel()
	for _, rec := range []Recording{{}, {Frames: []string{"[Image #1] /model"}}} {
		if detail, ok := checkImageSlash(Input{Recording: rec}); !ok {
			t.Errorf("record-only check failed: %s", detail)
		}
	}
}

func TestCheckPidStatus_FailsOnBrokenSnapshot(t *testing.T) {
	t.Parallel()
	cases := map[string][]string{
		"no snapshots":               nil,
		"not json":                   {`{"status":`},
		"waiting without waitingFor": {`{"status":"idle"}`, `{"status":"waiting"}`},
		"waitingFor while idle":      {`{"status":"idle","waitingFor":"permission prompt"}`, `{"status":"waiting","waitingFor":"input needed"}`},
		"never waiting":              {`{"status":"busy"}`, `{"status":"idle"}`},
		"no status":                  {`{"pid":1}`},
	}
	for name, lines := range cases {
		var snaps []json.RawMessage
		for _, l := range lines {
			snaps = append(snaps, json.RawMessage(l))
		}
		if detail, ok := checkPidStatus(Input{Recording: Recording{Snapshots: snaps}}); ok {
			t.Errorf("%s: passed (%s)", name, detail)
		}
	}
}

func TestCheckTrustScreen_FailsOnBrokenFrame(t *testing.T) {
	t.Parallel()
	frames := []string{"Quick safety check: Is this a project you created or one you trust?\n ❯ No, exit"}
	if _, ok := checkTrustScreen(Input{Recording: Recording{Frames: frames}}); ok {
		t.Error("a frame missing the trust option must fail")
	}
	if _, ok := checkTrustScreen(Input{}); ok {
		t.Error("no frames must fail")
	}
}

func TestCheckPermissionDialog_FailsOnMutatedFrame(t *testing.T) {
	t.Parallel()
	src, _ := FixtureSource()
	rec, err := src.Session("pty-dialog")
	if err != nil {
		t.Fatal(err)
	}
	if detail, ok := checkPermissionDialog(Input{Recording: rec}); !ok {
		t.Fatalf("golden frame failed: %s", detail)
	}
	for name, mutate := range map[string]func(string) string{
		"question moved": func(f string) string { return strings.Replace(f, "Do you want", "Shall we", 1) },
		"cursor on option 2": func(f string) string {
			return strings.Replace(strings.Replace(f, "❯ 1.", "  1.", 1), "  2.", "❯ 2.", 1)
		},
		"options unnumber": func(f string) string { return strings.Replace(f, "1. Yes", "Yes", 1) },
	} {
		frames := []string{mutate(rec.Frames[0])}
		if detail, ok := checkPermissionDialog(Input{Recording: Recording{Frames: frames}}); ok {
			t.Errorf("%s: passed (%s)", name, detail)
		}
	}
	if _, ok := checkPermissionDialog(Input{}); ok {
		t.Error("no frames must fail")
	}
}

func TestDialogChecks_FailOnBrokenFrames(t *testing.T) {
	t.Parallel()
	src, err := FixtureSource()
	if err != nil {
		t.Fatal(err)
	}
	frame := func(session string) string {
		rec, err := src.Session(session)
		if err != nil {
			t.Fatal(err)
		}
		return rec.Frames[0]
	}
	checks := map[string]Check{}
	for _, c := range Table {
		checks[c.Name] = c
	}
	replace := func(session, old, new string) string {
		f := frame(session)
		if !strings.Contains(f, old) {
			t.Fatalf("%s fixture holds no %q to break", session, old)
		}
		return strings.ReplaceAll(f, old, new)
	}
	for name, tc := range map[string]struct {
		session string
		broken  map[string]string
	}{
		"question-dialog-single": {"pty-ask-single", map[string]string{
			"footer moved":      replace("pty-ask-single", "Enter to select", "Press to select"),
			"multi-select only": frame("pty-ask-multiselect"),
		}},
		"question-dialog-multi-question": {"pty-ask-multi", map[string]string{
			"tab bar moved": replace("pty-ask-multi", "☐", "o"),
			"one question":  frame("pty-ask-single"),
		}},
		"question-dialog-multi-select": {"pty-ask-multiselect", map[string]string{
			"checkbox moved": replace("pty-ask-multiselect", "[ ]", "( )"),
			"single-select":  frame("pty-ask-single"),
		}},
		"question-dialog-review": {"pty-ask-review", map[string]string{
			"cancel renamed": replace("pty-ask-review", "2. Cancel", "2. Abort"),
			"a question":     frame("pty-ask-multi"),
		}},
		"question-dialog-preview": {"pty-ask-preview", map[string]string{
			"box moved": replace("pty-ask-preview", "┌", "+"),
			"no box":    frame("pty-ask-single"),
		}},
		"question-dialog-panel": {"pty-ask-panel", map[string]string{
			"footer moved": replace("pty-ask-panel", "Enter to select", "Press to select"),
			"no panel":     frame("pty-ask-preview"),
		}},
		"permission-dialog-panel": {"pty-permission-panel", map[string]string{
			"question moved": replace("pty-permission-panel", "Do you want", "Shall we"),
			"no panel":       frame("pty-dialog"),
		}},
	} {
		c, ok := checks[name]
		if !ok || c.Session != tc.session || !IsDialogSession(c.Session) {
			t.Errorf("%s: table entry %+v, want a driven session %s", name, c, tc.session)
			continue
		}
		if detail, ok := c.Run(Input{Recording: Recording{Frames: []string{frame(tc.session)}}}); !ok {
			t.Errorf("%s: golden frame failed: %s", name, detail)
		}
		for mutation, broken := range tc.broken {
			if detail, ok := c.Run(Input{Recording: Recording{Frames: []string{broken}}}); ok {
				t.Errorf("%s, %s: passed (%s)", name, mutation, detail)
			}
		}
		if _, ok := c.Run(Input{}); ok {
			t.Errorf("%s: no frames must fail", name)
		}
	}
}

func TestCheckPermissionRequestShape_FailsOnMutatedRequest(t *testing.T) {
	t.Parallel()
	src, _ := FixtureSource()
	rec, err := src.Session("permission")
	if err != nil {
		t.Fatal(err)
	}
	if detail, ok := checkPermissionRequestShape(Input{Recording: rec}); !ok {
		t.Fatalf("golden stream failed: %s", detail)
	}
	for name, from := range map[string]string{
		"request_id renamed": `"request_id"`,
		"tool_name renamed":  `"tool_name"`,
		"subtype renamed":    `"can_use_tool"`,
	} {
		var events []json.RawMessage
		for _, e := range rec.Events {
			events = append(events, json.RawMessage(strings.Replace(string(e), from, `"renamed"`, 1)))
		}
		if detail, ok := checkPermissionRequestShape(Input{Recording: Recording{Events: events}}); ok {
			t.Errorf("%s: passed (%s)", name, detail)
		}
	}
}

// fakeHolder answers every holder.sock request in dir with an empty response.
func fakeHolder(t *testing.T, dir string) {
	t.Helper()
	ln, err := net.Listen("unix", filepath.Join(dir, holder.HolderSocketFile))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			var req struct{ Op string }
			if json.NewDecoder(conn).Decode(&req) == nil {
				_ = json.NewEncoder(conn).Encode(struct{}{})
			}
			conn.Close()
		}
	}()
}

func TestHolderSurvives(t *testing.T) {
	for _, tc := range []struct {
		name     string
		survives bool
	}{{"holder answers", true}, {"holder gone", false}} {
		t.Run(tc.name, func(t *testing.T) {
			// Short dir: socket paths are length-capped.
			dir, err := os.MkdirTemp("", "gxd")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { os.RemoveAll(dir) })
			detail, ok := holderSurvives(dir, func() (int, error) {
				if tc.survives {
					fakeHolder(t, dir)
				}
				return 0, nil
			})
			if ok != tc.survives {
				t.Errorf("holderSurvives = %v (%s), want %v", ok, detail, tc.survives)
			}
		})
	}
}

func TestHolderSurvives_FailsWhenKickstartFails(t *testing.T) {
	detail, ok := holderSurvives(t.TempDir(), func() (int, error) { return 0, errors.New("launchctl not found") })
	if ok || detail != "launchctl not found" {
		t.Errorf("holderSurvives = %v, %q", ok, detail)
	}
}

func TestRun_SkipIfSkipsALiveCheckWithoutRunningIt(t *testing.T) {
	ran := false
	table := []Check{{Runner: "pty", Name: "s", Mode: Live, SkipIf: func() string { return "why" },
		Run: func(Input) (string, bool) { ran = true; return "", true }}}
	got := Run(table, "pty", Source{Live: true})
	if ran || got[0].Status != Skip || got[0].Detail != "why" {
		t.Errorf("ran=%v result=%+v", ran, got[0])
	}
}

func TestHolderCheck_SkipsUnderGoTest(t *testing.T) {
	if notGxExecutable() == "" {
		t.Error("the test binary was treated as gx")
	}
	if got := notGx("/usr/local/bin/gx"); got != "" {
		t.Errorf("gx binary skipped: %q", got)
	}
}

// The skip is only as good as its wiring: dropping SkipIf from the table entry
// would pass TestHolderCheck_SkipsUnderGoTest and bring the fork storm back.
func TestHolderCheck_TableEntryCarriesTheGuard(t *testing.T) {
	for _, c := range ptyChecks {
		if c.Name != "holder-survives-kickstart" {
			continue
		}
		if c.SkipIf == nil {
			t.Fatal("holder-survives-kickstart has no SkipIf; under go test it would launch the test binary as agent-holder")
		}
		if c.SkipIf() == "" {
			t.Error("holder-survives-kickstart SkipIf does not skip under go test")
		}
		return
	}
	t.Fatal("holder-survives-kickstart is not in ptyChecks")
}

func TestHolderStartCommand_SetsidOnlyWhenDetached(t *testing.T) {
	t.Parallel()
	detached := holderStartCommand("/bin/gx", "/tmp/gxd1", true)
	if !strings.HasPrefix(detached, setsid+" ") {
		t.Errorf("detached start does not run under setsid: %s", detached)
	}
	plain := holderStartCommand("/bin/gx", "/tmp/gxd1", false)
	if strings.Contains(plain, "setsid") {
		t.Errorf("non-detached start uses setsid: %s", plain)
	}
	for _, cmd := range []string{detached, plain} {
		if !strings.Contains(cmd, `"/bin/gx" agent-holder --session-id doctor --dir "/tmp/gxd1" -- sleep 600`) {
			t.Errorf("start command lost its holder invocation: %s", cmd)
		}
	}
}

// TestHolderSurvivesLaunchd_RealGx proves the setsid path on the real binary:
// the holder outlives `launchctl kickstart -k` only when detached. It builds gx
// and drives launchd, so it runs only when asked: GX_DOCTOR_LAUNCHD=1.
func TestHolderSurvivesLaunchd_RealGx(t *testing.T) {
	if os.Getenv("GX_DOCTOR_LAUNCHD") != "1" {
		t.Skip("set GX_DOCTOR_LAUNCHD=1 to run against launchd")
	}
	if _, err := exec.LookPath("launchctl"); err != nil {
		t.Skip("launchctl not found")
	}
	gx := filepath.Join(t.TempDir(), "gx")
	build := exec.Command("go", "build", "-o", gx, "github.com/elentok/gx")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build gx: %v\n%s", err, out)
	}
	if detail, ok := holderSurvivesLaunchd(os.Environ(), gx, true); !ok {
		t.Errorf("detached holder did not survive kickstart: %s", detail)
	}
	// The negative control must fail because the holder died with the job's
	// process group, not because launchctl itself errored: any failure would
	// otherwise pass it.
	detail, ok := holderSurvivesLaunchd(os.Environ(), gx, false)
	if ok {
		t.Errorf("holder without setsid survived kickstart, so the check cannot fail: %s", detail)
	} else if !strings.Contains(detail, "after kickstart -k") {
		t.Errorf("holder without setsid failed for another reason than dying on kickstart: %s", detail)
	}
}

func TestRun_SkipReasonSkipsEvenLive(t *testing.T) {
	t.Parallel()
	table := []Check{{Runner: "pty", Name: "s", Mode: Fixture, SkipReason: "not yet", Run: pass}}
	got := Run(table, "pty", Source{Live: true})
	if got[0].Status != Skip || got[0].Detail != "not yet" {
		t.Errorf("result = %+v, want SKIP not yet", got[0])
	}
}

func TestCheckPermission_CountsRequiresAction(t *testing.T) {
	t.Parallel()
	src, _ := FixtureSource()
	rec, err := src.Session("permission")
	if err != nil {
		t.Fatal(err)
	}
	events := rec.Events
	detail, ok := checkPermission(Input{Recording: Recording{Events: events}})
	if !ok || !strings.HasPrefix(detail, "1 requires_action") {
		t.Errorf("checkPermission = %q, %v", detail, ok)
	}
	if _, ok := checkPermission(Input{Recording: Recording{Events: events[:2]}}); ok {
		t.Error("a session without a permission request must fail")
	}
}

func TestCheckPermissionBlocks(t *testing.T) {
	t.Parallel()
	src, _ := FixtureSource()
	rec, err := src.Session("permission")
	if err != nil {
		t.Fatal(err)
	}
	detail, ok := checkPermissionBlocks(Input{Recording: rec})
	if !ok || detail != "blocked on Bash" {
		t.Errorf("checkPermissionBlocks = %q, %v", detail, ok)
	}
	if _, ok := checkPermissionBlocks(Input{Recording: Recording{Events: rec.Events[:2]}}); ok {
		t.Error("a session without a permission request must fail")
	}
}

func TestCheckRequiresActionBlocks(t *testing.T) {
	t.Parallel()
	src, _ := FixtureSource()
	rec, err := src.Session("requires-action")
	if err != nil {
		t.Fatal(err)
	}
	if detail, ok := checkRequiresActionBlocks(Input{Recording: rec}); !ok {
		t.Errorf("checkRequiresActionBlocks = %q, want pass", detail)
	}
	// Cut before the interrupt: still blocked, so the clear is unproven.
	if _, ok := checkRequiresActionBlocks(Input{Recording: Recording{Events: rec.Events[:3]}}); ok {
		t.Error("a requires_action never cleared must fail")
	}
	if _, ok := checkRequiresActionBlocks(Input{Recording: Recording{Events: rec.Events[:2]}}); ok {
		t.Error("a session without requires_action must fail")
	}
}

func TestCheckSessionID_FailsOnMismatch(t *testing.T) {
	t.Parallel()
	events := []json.RawMessage{
		json.RawMessage(`{"type":"system","subtype":"init","session_id":"5beba6a5-403e-4eb4-82b7-063505e30940"}`),
		json.RawMessage(`{"type":"result","session_id":"11111111-403e-4eb4-82b7-063505e30940"}`),
	}
	if _, ok := checkSessionID(Input{Recording: Recording{Events: events}}); ok {
		t.Error("a later event with a different session_id must fail")
	}
}

func TestCheckCompact_FailsWhenSessionChanges(t *testing.T) {
	t.Parallel()
	events := []json.RawMessage{
		json.RawMessage(`{"type":"system","subtype":"init","session_id":"a"}`),
		json.RawMessage(`{"type":"system","subtype":"compact_boundary","session_id":"b"}`),
	}
	if _, ok := checkCompact(Input{Recording: Recording{Events: events}}); ok {
		t.Error("compact into a new session must fail")
	}
}

func TestRun_SkipsDependentsOfFailedOrSkippedChecks(t *testing.T) {
	t.Parallel()
	table := []Check{
		{Runner: "headless", Name: "a", Mode: Fixture, Run: fail},
		{Runner: "headless", Name: "b", Mode: Fixture, DependsOn: []string{"a"}, Run: pass},
		{Runner: "headless", Name: "c", Mode: Fixture, DependsOn: []string{"b"}, Run: pass},
		{Runner: "headless", Name: "d", Mode: Fixture, Run: pass},
	}
	got := Run(table, "headless", Source{})
	want := []Status{Fail, Skip, Skip, Pass}
	for i, r := range got {
		if r.Status != want[i] {
			t.Errorf("%s: status %s, want %s", r.Name, r.Status, want[i])
		}
	}
	if got[1].Detail != "needs a" {
		t.Errorf("skip detail = %q, want %q", got[1].Detail, "needs a")
	}
}

func TestRun_LiveChecksSkipOnFixtures(t *testing.T) {
	t.Parallel()
	table := []Check{{Runner: "headless", Name: "live-one", Mode: Live, Run: pass}}

	if got := Run(table, "headless", Source{}); got[0].Status != Skip {
		t.Errorf("fixture source: status %s, want SKIP", got[0].Status)
	}
	if got := Run(table, "headless", Source{Live: true}); got[0].Status != Pass {
		t.Errorf("live source: status %s, want PASS", got[0].Status)
	}
}

func TestRun_TranscriptWrittenReadsTheHomeInEnv(t *testing.T) {
	t.Parallel()
	const id = "11111111-2222-4333-8444-555555555555"
	home := t.TempDir()
	projects := filepath.Join(home, ".claude", "projects", "p")
	if err := os.MkdirAll(projects, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projects, id+".jsonl"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	init := json.RawMessage(`{"type":"system","subtype":"init","session_id":"` + id + `"}`)
	table := []Check{{Runner: "headless", Name: "transcript", Mode: Live, Session: "turn", Run: checkTranscriptWritten}}
	run := func(env []string) Result {
		src := Source{Live: true, Env: env, Session: func(string) (Recording, error) {
			return Recording{Events: []json.RawMessage{init}}, nil
		}}
		return Run(table, "headless", src)[0]
	}

	if got := run([]string{"HOME=" + home, "CLAUDE_CONFIG_DIR="}); got.Status != Pass {
		t.Errorf("home in env: %s %q, want PASS", got.Status, got.Detail)
	}
	if got := run([]string{"PATH=/bin"}); got.Status != Fail {
		t.Errorf("no HOME in env: %s %q, want FAIL", got.Status, got.Detail)
	}
}

func TestRun_OnlyRunsTheRequestedRunner(t *testing.T) {
	t.Parallel()
	table := []Check{
		{Runner: "headless", Name: "h", Mode: Fixture, Run: pass},
		{Runner: "pty", Name: "p", Mode: Fixture, Run: pass},
	}
	got := Run(table, "pty", Source{})
	if len(got) != 1 || got[0].Name != "p" || got[0].Runner != "pty" {
		t.Fatalf("results = %+v, want only pty/p", got)
	}
}

func TestRun_PassesSessionEventsAndFailsOnSessionError(t *testing.T) {
	t.Parallel()
	var seen int
	table := []Check{
		{Runner: "headless", Name: "reads", Mode: Fixture, Session: "init", Run: func(in Input) (string, bool) {
			seen = len(in.Events)
			return "ok", true
		}},
		{Runner: "headless", Name: "missing", Mode: Fixture, Session: "nope", Run: pass},
	}
	src := Source{Session: func(name string) (Recording, error) {
		if name == "init" {
			return Recording{Events: []json.RawMessage{json.RawMessage(`{}`), json.RawMessage(`{}`)}}, nil
		}
		return Recording{}, errors.New("no such session")
	}}
	got := Run(table, "headless", src)
	if got[0].Status != Pass || seen != 2 {
		t.Errorf("reads: status %s, saw %d events", got[0].Status, seen)
	}
	if got[1].Status != Fail || !strings.Contains(got[1].Detail, "no such session") {
		t.Errorf("missing: %+v, want FAIL naming the error", got[1])
	}
}

func TestRun_SetsScreenOnlyOnAFailWithFrames(t *testing.T) {
	t.Parallel()
	drawn := Recording{Frames: []string{"first", "last drawn", "  \n "}}
	table := []Check{
		{Runner: "pty", Name: "passes", Mode: Fixture, Session: "drawn", Run: pass},
		{Runner: "pty", Name: "fails", Mode: Fixture, Session: "drawn", Run: fail},
		{Runner: "pty", Name: "errors", Mode: Fixture, Session: "timeout", Run: pass},
		{Runner: "pty", Name: "frameless", Mode: Fixture, Run: fail},
	}
	src := Source{Session: func(name string) (Recording, error) {
		if name == "timeout" {
			return drawn, errors.New("timed out")
		}
		return drawn, nil
	}}
	got := Run(table, "pty", src)
	for i, want := range []string{"", "last drawn", "last drawn", ""} {
		if got[i].Screen != want {
			t.Errorf("%s: screen = %q, want %q", got[i].Name, got[i].Screen, want)
		}
	}
}

func TestRecord_ReturnsAFailedSessionsFramesAndWritesNothing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	live := Source{ClaudeVersion: "2.1.300", Session: func(string) (Recording, error) {
		return Recording{Frames: []string{"stuck"}}, errors.New("timed out")
	}}
	rec, err := Record(live, dir).Session("pty-status")
	if err == nil || len(rec.Frames) != 1 {
		t.Errorf("Session = %q, %v, want the frames with the error", rec.Frames, err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Errorf("recorded files = %v, %v, want none", entries, err)
	}
}

func TestClaudeVersionCheck(t *testing.T) {
	t.Parallel()
	cases := []struct {
		version string
		ok      bool
	}{
		{"2.1.292", true},
		{"2.1.300", true},
		{"2.2.0", true},
		{"2.1.291", false},
		{"1.9.999", false},
		{"", false},
	}
	for _, c := range cases {
		if _, ok := checkClaudeVersion(Input{ClaudeVersion: c.version}); ok != c.ok {
			t.Errorf("version %q: ok=%v, want %v", c.version, ok, c.ok)
		}
	}
}

func TestNewerThanFixtures(t *testing.T) {
	t.Parallel()
	if !NewerThanFixtures("2.1.300", "2.1.293") {
		t.Error("2.1.300 should be newer than 2.1.293 fixtures")
	}
	if NewerThanFixtures("2.1.293", "2.1.293") || NewerThanFixtures("2.1.200", "2.1.293") {
		t.Error("same or older claude must not warn")
	}
	if NewerThanFixtures("", "2.1.293") {
		t.Error("unknown installed version must not warn")
	}
}

func TestParseVersion(t *testing.T) {
	t.Parallel()
	if got := ParseVersion("2.1.293 (Claude Code)\n"); got != "2.1.293" {
		t.Errorf("ParseVersion = %q", got)
	}
}

func TestFixtureVersionComesFromHeaders(t *testing.T) {
	t.Parallel()
	src, err := FixtureSource()
	if err != nil {
		t.Fatalf("FixtureSource: %v", err)
	}
	if src.ClaudeVersion != "2.1.293" {
		t.Errorf("fixture version = %q, want 2.1.293", src.ClaudeVersion)
	}
	rec, err := src.Session("init")
	if err != nil {
		t.Fatalf("Session(init): %v", err)
	}
	if len(rec.Events) != 1 {
		t.Errorf("init events = %d, want 1 (header excluded)", len(rec.Events))
	}
}

func TestRecord_WritesSessionsWithVersionHeaderAndRoundTrips(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	live := Source{
		Live:          true,
		ClaudeVersion: "2.1.300",
		Session: func(string) (Recording, error) {
			return Recording{Events: []json.RawMessage{json.RawMessage(`{"type":"system","subtype":"init"}`)}}, nil
		},
	}
	rec := Record(live, dir)
	if _, err := rec.Session("init"); err != nil {
		t.Fatalf("recorded Session: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dir, "init.jsonl"))
	if err != nil {
		t.Fatalf("read recording: %v", err)
	}
	want := "{\"claude_version\":\"2.1.300\"}\n{\"type\":\"system\",\"subtype\":\"init\"}\n"
	if string(data) != want {
		t.Fatalf("recording = %q, want %q", data, want)
	}

	loaded, err := LoadFixtures(os.DirFS(dir))
	if err != nil {
		t.Fatalf("LoadFixtures: %v", err)
	}
	if loaded.ClaudeVersion != "2.1.300" {
		t.Errorf("round-trip version = %q", loaded.ClaudeVersion)
	}
}

func TestRecord_FramesAndSnapshotsRoundTripIntoCheckInput(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	want := Recording{
		Events:    []json.RawMessage{json.RawMessage(`{"type":"system"}`)},
		Frames:    []string{"> hello\n  ok", "? Allow Bash\n  1. Yes"},
		Snapshots: []json.RawMessage{json.RawMessage(`{"state":"busy"}`), json.RawMessage(`{"state":"idle"}`)},
	}
	live := Source{
		Live:          true,
		ClaudeVersion: "2.1.300",
		Session:       func(string) (Recording, error) { return want, nil },
	}
	if _, err := Record(live, dir).Session("pty-turn"); err != nil {
		t.Fatalf("recorded Session: %v", err)
	}

	loaded, err := LoadFixtures(os.DirFS(dir))
	if err != nil {
		t.Fatalf("LoadFixtures: %v", err)
	}
	var got Input
	table := []Check{{Runner: "pty", Name: "reads", Mode: Fixture, Session: "pty-turn", Run: func(in Input) (string, bool) {
		got = in
		return "", true
	}}}
	if r := Run(table, "pty", loaded); r[0].Status != Pass {
		t.Fatalf("result = %+v, want PASS", r[0])
	}
	if !reflect.DeepEqual(got.Frames, want.Frames) {
		t.Errorf("frames = %q, want %q", got.Frames, want.Frames)
	}
	if len(got.Events) != 1 || len(got.Snapshots) != 2 || string(got.Snapshots[1]) != `{"state":"idle"}` {
		t.Errorf("events %d, snapshots %q", len(got.Events), got.Snapshots)
	}
}

func TestRecord_SkipsEmptySidecars(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	live := Source{ClaudeVersion: "2.1.300", Session: func(string) (Recording, error) {
		return Recording{Events: []json.RawMessage{json.RawMessage(`{}`)}}, nil
	}}
	if _, err := Record(live, dir).Session("turn"); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "turn.jsonl" {
		t.Errorf("recorded files = %v, want only turn.jsonl", entries)
	}
}

func TestLoadFixtures_RejectsMissingHeader(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "bad.jsonl"), []byte(`{"type":"system"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadFixtures(os.DirFS(dir)); err == nil {
		t.Fatal("expected an error for a fixture without a claude_version header")
	}
}
