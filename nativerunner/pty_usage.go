package nativerunner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/agentrunner/claudeui"
	"github.com/elentok/gx/harness"
)

// RateLimit reads the limit from the transcript fact the holder reports, not
// the screen. A message without a parseable reset time gives a zero time.
func (p *Pty) RateLimit(s agentrunner.Session) (time.Time, bool, error) {
	ss, err := p.reg.live(s)
	if err != nil {
		return time.Time{}, false, err
	}
	if ss.kind == harness.Codex {
		return p.usage().codexRateLimit(ss)
	}
	message, at, limited, err := ss.holder.RateLimitMessage()
	if err != nil {
		return time.Time{}, false, p.died(ss, err)
	}
	if !limited {
		return time.Time{}, false, nil
	}
	// Resolved against the error's own time: read against now, a clock that has
	// since passed would mean tomorrow.
	if at.IsZero() {
		at = time.Now()
	}
	// Local, because a token without a zone is read in the passed time's zone.
	at = at.Local()
	if d, ok := claudeui.SecondsUntilReset(claudeui.ResetToken(message), at); ok {
		return at.Add(d), true, nil
	}
	return p.usage().usageRecordReset(ss.session.Label), true, nil
}

// ptyUsage reads a session's rate-limit facts. It reads Pty's Root and failure
// mapping through p, as ptyRelay does.
type ptyUsage struct{ p *Pty }

func (p *Pty) usage() ptyUsage { return ptyUsage{p} }

// codexRateLimit reads the limit off the watcher, which sorts a turn error by
// its rollout: only a usage-limit error reports limited, with its reset (zero
// when unknown).
func (u ptyUsage) codexRateLimit(ss *ptySession) (time.Time, bool, error) {
	w, err := ss.holder.Watched()
	if err != nil {
		return time.Time{}, false, u.p.died(ss, err)
	}
	if w == nil || w.Status.State != harness.RateLimited {
		return time.Time{}, false, nil
	}
	return w.Status.ResetAt, true, nil
}

// usageRecordReset is the latest resets_at among label's record windows at
// UsageLimitPercent or more, or zero when there is no such window. A missing
// or unreadable record gives zero: the record only refines the message.
func (u ptyUsage) usageRecordReset(label string) time.Time {
	data, err := os.ReadFile(filepath.Join(u.p.Root, label, UsageFile))
	if err != nil {
		return time.Time{}
	}
	var rec UsageRecord
	if json.Unmarshal(data, &rec) != nil {
		return time.Time{}
	}
	var latest int64
	for _, w := range []*UsageWindow{rec.FiveHour, rec.SevenDay} {
		if w != nil && w.UsedPercentage >= UsageLimitPercent {
			latest = max(latest, w.ResetsAt)
		}
	}
	if latest == 0 {
		return time.Time{}
	}
	return time.Unix(latest, 0)
}
