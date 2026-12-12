package codexsession

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"time"
)

// Row is one token_count line of a rollout, with the model of the last
// turn_context line before it.
type Row struct {
	At    time.Time
	Model string
	// Prompt is the line's last-usage input tokens.
	Prompt int
	// Total is the cumulative usage. Its Total field is the record id suffix.
	Total TokenBreakdown
	// Last is the usage the line reports for its own request.
	Last [4]int64
}

// Rows is the token_count lines of one rollout, plain or .zst.
type Rows struct {
	// Start is the time of the first line of the rollout.
	Start time.Time
	Rows  []Row
}

// Same reports equal totals and equal last usage, the test for a replayed row.
func (r Row) Same(o Row) bool {
	return r.Last == o.Last && r.Prompt == o.Prompt && r.Total.Total == o.Total.Total &&
		orZero(r.Total.Input) == orZero(o.Total.Input) &&
		orZero(r.Total.Cached) == orZero(o.Total.Cached) &&
		orZero(r.Total.Written) == orZero(o.Total.Written) &&
		orZero(r.Total.Output) == orZero(o.Total.Output)
}

func orZero(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

// Since is the request between prev and r, false when nothing grew. A drop
// counts as 0. The zero Row is the start of a rollout.
func (r Row) Since(prev Row) (Request, bool) {
	req, grew := requestSince(prev.Total, r.Total)
	req.At, req.Model, req.Prompt = r.At, r.Model, r.Prompt
	return req, grew
}

// ReadRows reads every token_count line of the rollout at path that reports an
// input total. A truncated .zst file yields the rows before the cut.
func ReadRows(path string) (Rows, error) {
	f, err := OpenRollout(path)
	if err != nil {
		return Rows{}, err
	}
	defer f.Close()
	var out Rows
	var model string
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), maxLineBytes)
	for first := true; scanner.Scan(); first = false {
		var line sessionLine
		if json.Unmarshal(scanner.Bytes(), &line) != nil {
			continue
		}
		if first {
			out.Start = line.Timestamp
		}
		if line.Type == "turn_context" {
			model = line.Payload.Model
			continue
		}
		info := line.Payload.Info
		if !line.isTokenCount() || info.TotalTokenUsage.Input == nil {
			continue
		}
		last := info.LastTokenUsage
		out.Rows = append(out.Rows, Row{
			At: line.Timestamp, Model: model, Prompt: last.InputTokens, Total: info.TotalTokenUsage,
			Last: [4]int64{int64(last.InputTokens), orZero(last.Cached), orZero(last.Written), orZero(last.Output) + last.Total},
		})
	}
	if err := scanner.Err(); err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return Rows{}, err
	}
	return out, nil
}
