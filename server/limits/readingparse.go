package limits

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/elentok/gx/server/wire"
)

// The parsers read what a provider printed for one reading. An error is a
// failed reading; a report with no window and no error is a successful one that
// clears every window. Rows and windows gx does not know are classified before
// the rest of them is decoded, so their contents can never fail a reading.

const (
	codexFiveHourMins = 300
	codexWeeklyMins   = 10080
)

func validLimitWindow(name string, w *wire.LimitWindow) error {
	if w == nil {
		return nil
	}
	if math.IsNaN(w.UsedPercentage) || math.IsInf(w.UsedPercentage, 0) || w.UsedPercentage < 0 || w.UsedPercentage > 100 {
		return fmt.Errorf("%s used_percentage %v is outside 0 to 100", name, w.UsedPercentage)
	}
	if w.ResetsAt <= 0 {
		return fmt.Errorf("%s resets_at %d is not positive", name, w.ResetsAt)
	}
	return nil
}

// parseClaudeUsage reads the stream-json output of `claude -p /usage`.
func parseClaudeUsage(stream []byte) (wire.LimitsReport, error) {
	var none wire.LimitsReport
	raw := claudeUsageReport(stream)
	if raw == nil {
		return none, errors.New("claude: no usage_report")
	}
	var usage struct {
		RateLimits *struct {
			Limits []json.RawMessage `json:"limits"`
		} `json:"rate_limits"`
	}
	if err := json.Unmarshal(raw, &usage); err != nil {
		return none, fmt.Errorf("claude usage_report: %w", err)
	}
	if usage.RateLimits == nil || usage.RateLimits.Limits == nil {
		return none, errors.New("claude usage_report: no rate limits")
	}

	var report wire.LimitsReport
	var rowErrors []error
	for _, row := range usage.RateLimits.Limits {
		var head struct {
			Kind string `json:"kind"`
		}
		if err := json.Unmarshal(row, &head); err != nil {
			rowErrors = append(rowErrors, fmt.Errorf("claude limit row: %w", err))
			continue
		}
		var dst **wire.LimitWindow
		switch head.Kind {
		case "session":
			dst = &report.FiveHour
		case "weekly_all":
			dst = &report.SevenDay
		default:
			continue
		}
		w, err := claudeWindow(head.Kind, row)
		if err != nil {
			rowErrors = append(rowErrors, err)
			continue
		}
		*dst = w
	}
	// Keep a valid window even if Claude cannot report the other one.
	if report == (wire.LimitsReport{}) {
		return none, errors.Join(rowErrors...)
	}
	return report, nil
}

// claudeUsageReport returns the usage_report of the assistant line, or nil.
func claudeUsageReport(stream []byte) json.RawMessage {
	for line := range bytes.SplitSeq(stream, []byte("\n")) {
		var msg struct {
			Type        string          `json:"type"`
			UsageReport json.RawMessage `json:"usage_report"`
		}
		if json.Unmarshal(line, &msg) == nil && msg.Type == "assistant" && msg.UsageReport != nil {
			return msg.UsageReport
		}
	}
	return nil
}

func claudeWindow(kind string, row json.RawMessage) (*wire.LimitWindow, error) {
	var r struct {
		Percent  *float64 `json:"percent"`
		ResetsAt string   `json:"resets_at"`
	}
	if err := json.Unmarshal(row, &r); err != nil {
		return nil, fmt.Errorf("claude %s row: %w", kind, err)
	}
	if r.Percent == nil {
		return nil, fmt.Errorf("claude %s row: no percent", kind)
	}
	resets, err := time.Parse(time.RFC3339, r.ResetsAt)
	if err != nil {
		return nil, fmt.Errorf("claude %s row resets_at: %w", kind, err)
	}
	w := &wire.LimitWindow{UsedPercentage: *r.Percent, ResetsAt: resets.Unix()}
	return w, validLimitWindow("claude "+kind, w)
}

// parseCodexRateLimits reads the reply to account/rateLimits/read.
func parseCodexRateLimits(reply []byte) (wire.LimitsReport, error) {
	var none wire.LimitsReport
	var msg struct {
		Error  json.RawMessage `json:"error"`
		Result struct {
			RateLimits *struct {
				Primary   json.RawMessage `json:"primary"`
				Secondary json.RawMessage `json:"secondary"`
			} `json:"rateLimits"`
		} `json:"result"`
	}
	if err := json.Unmarshal(reply, &msg); err != nil {
		return none, fmt.Errorf("codex rate limits: %w", err)
	}
	if msg.Error != nil {
		return none, fmt.Errorf("codex rate limits: error %s", msg.Error)
	}
	limits := msg.Result.RateLimits
	if limits == nil {
		return none, errors.New("codex rate limits: no result.rateLimits")
	}

	var report wire.LimitsReport
	for _, raw := range []json.RawMessage{limits.Primary, limits.Secondary} {
		if raw == nil {
			continue
		}
		var head struct {
			Mins *int `json:"windowDurationMins"`
		}
		if err := json.Unmarshal(raw, &head); err != nil {
			return none, fmt.Errorf("codex window: %w", err)
		}
		if head.Mins == nil {
			continue
		}
		var dst **wire.LimitWindow
		switch *head.Mins {
		case codexFiveHourMins:
			dst = &report.FiveHour
		case codexWeeklyMins:
			dst = &report.SevenDay
		default:
			continue
		}
		w, err := codexReadingWindow(*head.Mins, raw)
		if err != nil {
			return none, err
		}
		*dst = w
	}
	return report, nil
}

func codexReadingWindow(mins int, raw json.RawMessage) (*wire.LimitWindow, error) {
	var r struct {
		UsedPercent *float64 `json:"usedPercent"`
		ResetsAt    int64    `json:"resetsAt"`
	}
	name := fmt.Sprintf("codex %d-minute window", mins)
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if r.UsedPercent == nil {
		return nil, fmt.Errorf("%s: no usedPercent", name)
	}
	w := &wire.LimitWindow{UsedPercentage: *r.UsedPercent, ResetsAt: r.ResetsAt}
	return w, validLimitWindow(name, w)
}
