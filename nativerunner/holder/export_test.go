package holder

import (
	"encoding/binary"
	"net"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/harness"
)

// AnswerClaude and AnswerCodex run the shared answer logic over a holder alone.
func AnswerClaude(c *HolderClient, dir string, a agentrunner.Answer) error {
	return HolderAnswerer{Holder: c, Dir: dir, Poll: 20 * time.Millisecond, Grace: time.Second}.AnswerClaude(a)
}

func AnswerCodex(c *HolderClient, dir string, a agentrunner.Answer, unreadableDeny bool) error {
	h := HolderAnswerer{Holder: c, Dir: dir, Poll: 20 * time.Millisecond, Grace: time.Second}
	if unreadableDeny {
		h.gate = allowGate
	}
	return h.AnswerCodex(a)
}

// RunTestHolder runs a holder with h as its harness.
func RunTestHolder(dir string, h harness.Harness, argv []string) error {
	return runHolder(dir, h, HolderOptions{}, argv)
}

// RunTestSessionHolder runs a holder for the gx session gxSession.
func RunTestSessionHolder(dir string, h harness.Harness, gxSession string, argv []string) error {
	return runHolder(dir, h, HolderOptions{GXSession: gxSession}, argv)
}

// RunTestHolderWith is RunTestHolder with options.
func RunTestHolderWith(dir string, h harness.Harness, opts HolderOptions, argv []string) error {
	return runHolder(dir, h, opts, argv)
}

// SetBatchTimeout shortens the batch safety timeout for the test.
func SetBatchTimeout(t *testing.T, d time.Duration) {
	old := batchTimeout
	batchTimeout = d
	t.Cleanup(func() { batchTimeout = old })
}

// SetHolderOptionalOps makes holders started by the test advertise ops.
func SetHolderOptionalOps(t *testing.T, ops []string) {
	old := holderOptionalOps
	holderOptionalOps = ops
	t.Cleanup(func() { holderOptionalOps = old })
}

// SetHolderAfterExit runs fn in a holder started by the test once its child
// has exited, before the holder winds down and closes holder.sock.
func SetHolderAfterExit(t *testing.T, fn func()) {
	old := holderAfterExit
	holderAfterExit = fn
	t.Cleanup(func() { holderAfterExit = old })
}

// SetHolderDenyTimeout shortens deny-reason's waits for the test.
func SetHolderDenyTimeout(t *testing.T, d time.Duration) {
	old := holderDenyTimeout
	holderDenyTimeout = d
	t.Cleanup(func() { holderDenyTimeout = old })
}

// SetHolderDial swaps the dial the client calls make and shortens the backoff.
func SetHolderDial(t *testing.T, dial func(network, addr string, timeout time.Duration) (net.Conn, error)) {
	oldDial, oldBackoff := holderDial, dialBackoff
	holderDial, dialBackoff = dial, time.Millisecond
	t.Cleanup(func() { holderDial, dialBackoff = oldDial, oldBackoff })
}

// ResetUnreachableStatusDials restarts the count the env knob works from and
// disarms it.
func ResetUnreachableStatusDials(t *testing.T) {
	reset := func() {
		unreachableStatusDials.Store(0)
		unreachableArmed.Store(false)
	}
	reset()
	t.Cleanup(reset)
}

const FrameInterval = defaultFrameInterval

// SetFramePacing sets the attach pacing for the test, so a check can use
// intervals far above any load delay. Call it before attaching.
func SetFramePacing(t *testing.T, interval, echoWindow time.Duration) {
	oldInterval, oldWindow := frameInterval, keyEchoWindow
	frameInterval, keyEchoWindow = interval, echoWindow
	t.Cleanup(func() { frameInterval, keyEchoWindow = oldInterval, oldWindow })
}

// ArmedFrameTimers is how many attach pacing timers are armed.
func ArmedFrameTimers() int64 { return armedFrameTimers.Load() }

// SendOversizedHeader writes the header of a message one byte over the
// stream limit, which writeStreamMessage itself refuses to send.
func SendOversizedHeader(a *HolderAttach) error {
	head := binary.BigEndian.AppendUint32(nil, maxStreamPayload+1)
	_, err := a.conn.Write(append(head, byte(StreamInput)))
	return err
}
