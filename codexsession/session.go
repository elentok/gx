// Package codexsession reads Codex CLI's locally persisted session data.
package codexsession

import (
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"time"
)

// RateLimit describes an exhausted Codex quota and when it becomes available.
type RateLimit struct {
	Quota   string
	ResetAt time.Time
}

// Stats are aggregate figures from one Codex session rollout.
type Stats struct {
	Start       time.Time
	End         time.Time
	PeakContext int
	// FirstContext is the context of the session's first model call, 0 when
	// the rollout has none.
	FirstContext int
	TotalTokens  int
	Requests     []Request
}

// Request is the usage of one model request: the change of the cumulative total
// between two token_count lines. Input includes Cached and Written.
type Request struct {
	// At is the time of the token_count line that reported the request.
	At    time.Time
	Model string
	// Prompt is the request's own input tokens.
	Prompt                         int
	Input, Cached, Written, Output int64
}

// ReadStatsIn returns duration endpoints, peak per-turn context, and the
// latest cumulative token usage for sessionID launched in cwd, read from the
// Codex home directory. Missing, partial, and malformed session data return
// ok=false.
func ReadStatsIn(home, cwd, sessionID string, opts ...ReadOption) (stats Stats, ok bool, err error) {
	return scanPreferred(home, cwd, sessionID, opts, readStats, lastFile)
}

// LastContextTokensIn returns the latest Codex context-token count for
// sessionID launched in cwd, read from the Codex home directory. It verifies
// the session metadata before accepting token data so a same-named rollout from
// another worktree cannot pause this iteration. Missing, partial, and malformed
// session files return ok=false.
func LastContextTokensIn(home, cwd, sessionID string, opts ...ReadOption) (tokens int, ok bool, err error) {
	return scanPreferred(home, cwd, sessionID, opts, readContextTokens, lastFile)
}

// ReadContextTokens is the latest context-token count of the rollout at path,
// for a caller that already found the file by session id, so no session_meta is
// checked. ok is false while the rollout has no token_count.
func ReadContextTokens(path string) (tokens int, ok bool, err error) {
	err = scanLines(path, func(line sessionLine) {
		if n, found := line.contextTokens(); found {
			tokens, ok = n, true
		}
	})
	if err != nil {
		return 0, false, err
	}
	return tokens, ok, nil
}

// ReadTotalTokens returns the newest cumulative total-token count in the
// rollout at path. ok is false while the rollout has no such reading.
func ReadTotalTokens(path string) (tokens int64, ok bool, err error) {
	err = scanLines(path, func(line sessionLine) {
		if !line.isTokenCount() {
			return
		}
		if total := line.Payload.Info.TotalTokenUsage.Total; total > 0 {
			tokens, ok = total, true
		}
	})
	if err != nil {
		return 0, false, err
	}
	return tokens, ok, nil
}

// VerifyIdentityIn reports whether the Codex home has rollout metadata for
// sessionID launched in cwd. Token events are not required because a live
// session may not have produced its first response yet.
func VerifyIdentityIn(home, cwd, sessionID string, opts ...ReadOption) (ok bool, err error) {
	// Not scanPreferred: a match in the caller's folder is also an any-folder
	// match, so one scan answers.
	want := rolloutMatch{cwd: cwd, sessionID: sessionID, anyFolder: orAnyFolder(opts)}
	_, ok, err = scanSession(home, want, readIdentity, lastFile)
	return ok, err
}

// LastRateLimitIn returns the latest exhausted primary or secondary quota for
// sessionID launched in cwd, read from the Codex home directory. Missing,
// partial, malformed, and non-exhausted session data return ok=false.
func LastRateLimitIn(home, cwd, sessionID string) (limit RateLimit, ok bool, err error) {
	return scanSession(home, rolloutMatch{cwd: cwd, sessionID: sessionID}, readRateLimit, lastFile)
}

// UsageWindow is one rate-limit window of a Codex sample at any percentage.
type UsageWindow struct {
	Minutes     int
	UsedPercent float64
	ResetsAt    time.Time
}

// UsageSample is the newest rate-limit reading of a rollout. A window the
// reading lacked (null) is absent from Windows.
type UsageSample struct {
	SeenAt  time.Time
	Windows []UsageWindow
}

// LatestUsageIn returns the newest rate-limit sample for sessionID launched in
// cwd, read from the Codex home directory, whatever the used percentage. Unlike
// LastRateLimitIn it is not limited to exhausted windows. Missing, partial and
// malformed session data return ok=false.
func LatestUsageIn(home, cwd, sessionID string, opts ...ReadOption) (sample UsageSample, ok bool, err error) {
	return scanPreferred(home, cwd, sessionID, opts, readUsageSample, func(prev, next UsageSample) UsageSample {
		if next.SeenAt.After(prev.SeenAt) {
			return next
		}
		return prev
	})
}

// CountCompactionsIn returns how many `compacted` items the rollout of
// sessionID launched in cwd holds. A missing rollout, or one for another cwd,
// returns ok=false.
func CountCompactionsIn(home, cwd, sessionID string) (count int, ok bool, err error) {
	return countCompactions(home, cwd, sessionID, time.Time{})
}

// CountCompactionsAfterIn counts the `compacted` items written at or after
// since. Same ok rules as CountCompactionsIn.
func CountCompactionsAfterIn(home, cwd, sessionID string, since time.Time) (count int, ok bool, err error) {
	return countCompactions(home, cwd, sessionID, since)
}

func countCompactions(home, cwd, sessionID string, since time.Time) (count int, ok bool, err error) {
	read := func(path string, want rolloutMatch) (int, bool, error) {
		return readCompactions(path, want, since)
	}
	return scanSession(home, rolloutMatch{cwd: cwd, sessionID: sessionID}, read, func(prev, next int) int { return prev + next })
}

func readCompactions(path string, want rolloutMatch, since time.Time) (count int, ok bool, err error) {
	err = scanRollout(path, want, func(line sessionLine) {
		ok = true
		if line.Type == "compacted" && !line.Timestamp.Before(since) {
			count++
		}
	})
	if err != nil {
		return 0, false, err
	}
	return count, ok, nil
}

func readUsageSample(path string, want rolloutMatch) (sample UsageSample, ok bool, err error) {
	err = scanRollout(path, want, func(line sessionLine) {
		if !line.isTokenCount() {
			return
		}
		var windows []UsageWindow
		for _, q := range []quotaWindow{line.Payload.RateLimits.Primary, line.Payload.RateLimits.Secondary} {
			if hasQuotaData(q) && q.WindowMinutes > 0 && q.ResetsAt > 0 {
				windows = append(windows, UsageWindow{Minutes: q.WindowMinutes, UsedPercent: q.UsedPercent, ResetsAt: time.Unix(q.ResetsAt, 0)})
			}
		}
		if len(windows) > 0 {
			sample, ok = UsageSample{SeenAt: line.Timestamp, Windows: windows}, true
		}
	})
	if err != nil {
		return UsageSample{}, false, err
	}
	return sample, ok, nil
}

func walkSessionFiles(home, sessionID string, visit func(path string) error) error {
	sessionsDir := filepath.Join(home, "sessions")
	err := filepath.WalkDir(sessionsDir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".jsonl") || !strings.Contains(entry.Name(), sessionID) {
			return nil
		}
		return visit(path)
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

type sessionLine struct {
	Timestamp time.Time `json:"timestamp"`
	Type      string    `json:"type"`
	Payload   struct {
		ID   string `json:"id"`
		Cwd  string `json:"cwd"`
		Type string `json:"type"`
		// Model is set on turn_context lines.
		Model string `json:"model"`
		Info  struct {
			LastTokenUsage struct {
				InputTokens int    `json:"input_tokens"`
				Cached      *int64 `json:"cached_input_tokens"`
				Written     *int64 `json:"cache_write_input_tokens"`
				Output      *int64 `json:"output_tokens"`
				Total       int64  `json:"total_tokens"`
			} `json:"last_token_usage"`
			TotalTokenUsage TokenBreakdown `json:"total_token_usage"`
		} `json:"info"`
		RateLimits struct {
			Primary   quotaWindow `json:"primary"`
			Secondary quotaWindow `json:"secondary"`
		} `json:"rate_limits"`
		Error struct {
			Message string          `json:"message"`
			Info    json.RawMessage `json:"codex_error_info"`
		} `json:"error"`
	} `json:"payload"`
}

// isMetaOf reports a session_meta line that want accepts.
func (l sessionLine) isMetaOf(want rolloutMatch) bool {
	return l.Type == "session_meta" && l.Payload.ID == want.sessionID && (want.anyFolder || sameDir(l.Payload.Cwd, want.cwd))
}

func (l sessionLine) isTokenCount() bool {
	return l.Type == "event_msg" && l.Payload.Type == "token_count"
}

// contextTokens is the input tokens of a token_count line that reports some.
func (l sessionLine) contextTokens() (int, bool) {
	n := l.Payload.Info.LastTokenUsage.InputTokens
	return n, l.isTokenCount() && n > 0
}

// sameDir compares two directories after resolving symlinks: Codex records the
// real path, while the caller may hold a symlink to it (macOS /var -> /private/var).
// A path that does not resolve compares as given.
func sameDir(a, b string) bool {
	if a == b {
		return true
	}
	return resolveDir(a) == resolveDir(b)
}

func resolveDir(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}

// requestSince is the usage between two cumulative totals, false when nothing
// grew. A drop counts as 0.
func requestSince(prev, next TokenBreakdown) (Request, bool) {
	diff := func(a, b *int64) int64 {
		var from, to int64
		if a != nil {
			from = *a
		}
		if b != nil {
			to = *b
		}
		return max(to-from, 0)
	}
	r := Request{
		Input:   diff(prev.Input, next.Input),
		Cached:  diff(prev.Cached, next.Cached),
		Written: diff(prev.Written, next.Written),
		Output:  diff(prev.Output, next.Output),
	}
	return r, r != Request{}
}

// requestCounter turns a rollout's lines, in file order, into its requests.
type requestCounter struct {
	model string
	total TokenBreakdown
}

// count returns the request line reports, false when it reports none.
func (c *requestCounter) count(line sessionLine) (Request, bool) {
	if line.Type == "turn_context" {
		c.model = line.Payload.Model
		return Request{}, false
	}
	if !line.isTokenCount() {
		return Request{}, false
	}
	r, grew := c.advance(line.Payload.Info.TotalTokenUsage, line.Payload.Info.LastTokenUsage.InputTokens)
	r.At = line.Timestamp
	return r, grew
}

func (c *requestCounter) advance(next TokenBreakdown, prompt int) (Request, bool) {
	// A total without input_tokens is skipped: taking it as zeros would make
	// the next difference the whole session.
	if next.Input == nil {
		return Request{}, false
	}
	r, grew := requestSince(c.total, next)
	c.total = next
	r.Model, r.Prompt = c.model, prompt
	return r, grew
}

func readStats(path string, want rolloutMatch) (stats Stats, ok bool, err error) {
	var requests requestCounter
	err = scanRollout(path, want, func(line sessionLine) {
		if line.Type == "session_meta" {
			if !line.Timestamp.IsZero() {
				stats.Start, stats.End, ok = line.Timestamp, line.Timestamp, true
			}
			return
		}
		if !line.Timestamp.IsZero() && (stats.End.IsZero() || line.Timestamp.After(stats.End)) {
			stats.End = line.Timestamp
		}
		if r, found := requests.count(line); found {
			stats.Requests = append(stats.Requests, r)
		}
		if !line.isTokenCount() {
			return
		}
		if stats.FirstContext == 0 {
			stats.FirstContext = line.Payload.Info.LastTokenUsage.InputTokens
		}
		if line.Payload.Info.LastTokenUsage.InputTokens > stats.PeakContext {
			stats.PeakContext = line.Payload.Info.LastTokenUsage.InputTokens
		}
		if line.Payload.Info.TotalTokenUsage.Total > 0 {
			stats.TotalTokens = int(line.Payload.Info.TotalTokenUsage.Total)
		}
	})
	if err != nil {
		return Stats{}, false, err
	}
	return stats, ok, nil
}

type quotaWindow struct {
	UsedPercent   float64 `json:"used_percent"`
	WindowMinutes int     `json:"window_minutes"`
	ResetsAt      int64   `json:"resets_at"`
}

func readContextTokens(path string, want rolloutMatch) (tokens int, ok bool, err error) {
	err = scanRollout(path, want, func(line sessionLine) {
		if n, found := line.contextTokens(); found {
			tokens, ok = n, true
		}
	})
	if err != nil {
		return 0, false, err
	}
	return tokens, ok, nil
}

// readIdentity stops at the first matching session_meta: the answer cannot
// change after it.
func readIdentity(path string, want rolloutMatch) (_ struct{}, ok bool, err error) {
	err = scanLinesUntil(path, func(line sessionLine) bool {
		ok = line.isMetaOf(want)
		return !ok
	})
	return struct{}{}, ok, err
}

func readRateLimit(path string, want rolloutMatch) (limit RateLimit, ok bool, err error) {
	err = scanRollout(path, want, func(line sessionLine) {
		if !line.isTokenCount() {
			return
		}
		primary, secondary := line.Payload.RateLimits.Primary, line.Payload.RateLimits.Secondary
		if !hasQuotaData(primary) && !hasQuotaData(secondary) {
			return
		}
		limit, ok = exhaustedQuota(primary, "primary")
		if !ok {
			limit, ok = exhaustedQuota(secondary, "secondary")
		}
	})
	if err != nil {
		return RateLimit{}, false, err
	}
	return limit, ok, nil
}

func hasQuotaData(window quotaWindow) bool {
	return window.UsedPercent != 0 || window.ResetsAt != 0
}

func exhaustedQuota(window quotaWindow, quota string) (RateLimit, bool) {
	if window.UsedPercent < 100 {
		return RateLimit{}, false
	}
	if window.ResetsAt <= 0 {
		return RateLimit{Quota: quota}, true
	}
	return RateLimit{Quota: quota, ResetAt: time.Unix(window.ResetsAt, 0)}, true
}
