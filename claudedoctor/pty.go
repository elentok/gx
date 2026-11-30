package claudedoctor

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/agentrunner/claudeui"
	"github.com/elentok/gx/agentrunner/screen"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/transcript"
)

var ptyChecks = append([]Check{
	{Runner: agentrunner.ChoicePTY, Name: "pid-status", Mode: Fixture, Session: "pty-status", Run: checkPidStatus},
	{Runner: agentrunner.ChoicePTY, Name: "trust-screen", Mode: Fixture, Session: "pty-trust", Run: checkTrustScreen},
	{Runner: agentrunner.ChoicePTY, Name: "composer-marker", Mode: Fixture, Session: "pty-startup", Run: checkComposerMarker},
	{Runner: agentrunner.ChoicePTY, Name: "permission-dialog", Mode: Fixture, Session: "pty-dialog", Run: checkPermissionDialog},
	{Runner: agentrunner.ChoicePTY, Name: "rate-limit-transcript", Mode: Fixture, Session: "pty-rate-limit", Run: checkRateLimitTranscript},
	{Runner: agentrunner.ChoicePTY, Name: "image-paste", Mode: Fixture, Session: "pty-image-paste", Run: checkImagePaste},
	{Runner: agentrunner.ChoicePTY, Name: "image-paste-slash-record", Mode: Live, Session: "pty-image-slash", Run: checkImageSlash},
	{Runner: agentrunner.ChoicePTY, Name: "holder-survives-kickstart", Mode: Live, SkipIf: notGxExecutable, Run: checkHolderSurvivesKickstart},
}, dialogChecks()...)

// notGxExecutable explains why the holder check cannot run: it launches
// os.Executable() as `agent-holder`, and any binary but gx (a .test binary
// under go test) would re-run itself instead and fork without end.
func notGxExecutable() string {
	exe, err := os.Executable()
	if err != nil {
		return err.Error()
	}
	return notGx(exe)
}

func notGx(exe string) string {
	if filepath.Base(exe) == "gx" {
		return ""
	}
	return fmt.Sprintf("%s is not gx; cannot prove launchd survival", filepath.Base(exe))
}

// checkRateLimitTranscript reads the recorded transcript with the reader the
// PTY runner uses for rate limits (transcript.LastAPIError), written to a temp
// file because that reader takes a path.
func checkRateLimitTranscript(in Input) (string, bool) {
	var buf bytes.Buffer
	for _, e := range in.Events {
		buf.Write(e)
		buf.WriteByte('\n')
	}
	f, err := os.CreateTemp("", "gx-doctor-*.jsonl")
	if err != nil {
		return err.Error(), false
	}
	defer os.Remove(f.Name())
	_, err = f.Write(buf.Bytes())
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err.Error(), false
	}
	e, ok, err := transcript.LastAPIError(f.Name())
	if err != nil {
		return err.Error(), false
	}
	if !ok {
		// A live run is not rate limited, so the reader finding no error in a
		// real transcript is the expected result.
		if in.Live && len(in.Events) > 0 {
			return fmt.Sprintf("read %d live transcript lines; no API error, so not rate limited", len(in.Events)), true
		}
		return fmt.Sprintf("no API error in %d transcript lines", len(in.Events)), false
	}
	if !e.RateLimited() {
		return fmt.Sprintf("API error %q (status %d) is not a rate limit", e.Error, e.Status), false
	}
	return fmt.Sprintf("API error %q (status %d) read as a rate limit", e.Error, e.Status), true
}

// checkHolderSurvivesKickstart starts `gx agent-holder` detached from a
// launchd job that is then kickstarted; holder.sock must still answer. The
// holder runs sleep, not claude: only the holder's survival is in question.
func checkHolderSurvivesKickstart(in Input) (string, bool) {
	exe, err := os.Executable()
	if err != nil {
		return err.Error(), false
	}
	return holderSurvivesLaunchd(in.Env, exe, true)
}

// holderSurvivesLaunchd runs the kickstart check against the holder binary exe.
// detach starts it under setsid, as the real launcher does. Without it the
// holder stays in the launchd job's process group and kickstart -k must kill
// it, which is the negative control that proves the check can fail.
func holderSurvivesLaunchd(env []string, exe string, detach bool) (string, bool) {
	// Short dir: holder.sock lives in it and socket paths are length-capped.
	dir, err := os.MkdirTemp("", "gxd")
	if err != nil {
		return err.Error(), false
	}
	defer os.RemoveAll(dir)

	start := holderStartCommand(exe, dir, detach)
	return holderSurvives(dir, func() (int, error) { return kickstartJob(env, dir, start) })
}

// holderStartCommand is the shell command that starts `agent-holder` serving
// dir, under setsid when detach is set.
func holderStartCommand(exe, dir string, detach bool) string {
	prefix := ""
	if detach {
		prefix = setsid + " "
	}
	return fmt.Sprintf(`%s%q agent-holder --session-id doctor --dir %q -- sleep 600 </dev/null >/dev/null 2>&1`,
		prefix, exe, dir)
}

// holderSurvives runs kickstart, which starts a holder serving dir and
// kickstarts its launchd job, then checks dir's holder.sock still answers.
func holderSurvives(dir string, kickstart func() (int, error)) (string, bool) {
	pid, err := kickstart()
	if pid > 0 {
		defer syscall.Kill(pid, syscall.SIGKILL)
	}
	if err != nil {
		return err.Error(), false
	}
	c, err := holder.DialHolder(dir)
	if err != nil {
		return fmt.Sprintf("holder %d after kickstart -k: %v", pid, err), false
	}
	defer c.Stop()
	if _, _, err := c.Status(); err != nil {
		return fmt.Sprintf("holder %d status after kickstart -k: %v", pid, err), false
	}
	return fmt.Sprintf("holder %d survived kickstart -k and answers status", pid), true
}

// checkPidStatus reads the pid status file snapshots the PTY runner relies
// on: each has a status, and waitingFor is set exactly while waiting.
func checkPidStatus(in Input) (string, bool) {
	if len(in.Snapshots) == 0 {
		return "no pid status snapshots", false
	}
	var waitingFor []string
	for i, snap := range in.Snapshots {
		s, err := harness.ParsePidStatus(snap)
		if err != nil {
			return fmt.Sprintf("snapshot %d: %v", i, err), false
		}
		if s.Status == harness.ClaudeStarting {
			return fmt.Sprintf("snapshot %d has no status", i), false
		}
		if (s.Status == harness.ClaudeWaiting) != (s.WaitingFor != "") {
			return fmt.Sprintf("snapshot %d: status %q with waitingFor %q", i, s.Status, s.WaitingFor), false
		}
		if s.WaitingFor != "" {
			waitingFor = append(waitingFor, s.WaitingFor)
		}
	}
	if len(waitingFor) == 0 {
		return "no waiting snapshot", false
	}
	return "waitingFor: " + strings.Join(waitingFor, ", "), true
}

// checkPermissionDialog parses recorded frames with the parser the web UI
// approves through: a release that moves the dialog markers leaves no
// approvable dialog, and gx would silently stop offering approval.
func checkPermissionDialog(in Input) (string, bool) {
	for i, frame := range in.Frames {
		d := claudeui.ReadDialog(strings.Split(frame, "\n"))
		if d.Approvable() && d.ID != "" {
			return fmt.Sprintf("frame %d parses as %q dialog", i, d.Header), true
		}
	}
	return fmt.Sprintf("no approvable permission dialog in %d frames", len(in.Frames)), false
}

// checkComposerMarker feeds a startup's raw output to the harness composer
// scanner, the one the holder's Composer seen flag uses. The marker alone is
// not enough: a startup menu can draw it too, so the output replayed onto a
// screen must also be past every startup dialog.
func checkComposerMarker(in Input) (string, bool) {
	h, err := harness.Lookup(harness.Claude)
	if err != nil {
		return err.Error(), false
	}
	scanning, ok := h.(harness.ComposerScanning)
	if !ok {
		return "claude harness has no composer scanner", false
	}
	if !scanning.NewComposerScanner().Feed(in.Raw) {
		return fmt.Sprintf("no composer marker in %d bytes of startup output", len(in.Raw)), false
	}
	scr := screen.NewScreen(holder.HolderCols, holder.HolderRows)
	_, _ = scr.Write(in.Raw)
	if claudeui.ClassifyStartup(claudeui.Normalize(scr.Rows()...)) != claudeui.StartupNoSession {
		return "composer marker matched, but a startup menu is still on screen", false
	}
	return fmt.Sprintf("composer marker in %d bytes of startup output, no startup menu on screen", len(in.Raw)), true
}

// checkTrustScreen matches the trust dialog screen rule on recorded frames.
func checkTrustScreen(in Input) (string, bool) {
	for i, frame := range in.Frames {
		if claudeui.ClassifyStartup(claudeui.Normalize(strings.Split(frame, "\n")...)) == claudeui.StartupTrust {
			return fmt.Sprintf("frame %d is the trust dialog", i), true
		}
	}
	return fmt.Sprintf("no trust dialog in %d frames", len(in.Frames)), false
}
