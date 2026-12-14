package check

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// The values of SizeRule.Per.
const (
	SizePerFile = "file"
	SizePerDir  = "dir"
)

// DefaultWarnBelow is the headroom a project warns under when it names none.
const DefaultWarnBelow = 100

// SizeRule is one declared line limit. Per says whether MaxLines holds for one
// file or for the matching files directly in one directory.
type SizeRule struct {
	Per      string   `json:"per"`
	Files    []string `json:"files"`
	Exclude  []string `json:"exclude"`
	MaxLines int      `json:"max-lines"`
}

// SizeLimits is the size-limits key of the main file.
type SizeLimits struct {
	WarnBelow int
	Rules     []SizeRule
}

// SizeLimitsAt reads the limits of the repo at root, or nil when it declares
// none.
func SizeLimitsAt(root string) (*SizeLimits, error) {
	data, err := os.ReadFile(filepath.Join(root, MainConfigPath))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	top, _, err := parseMainFile(data)
	if err != nil {
		return nil, err
	}
	raw, ok := top[mainSizeLimitsKey]
	if !ok {
		return nil, nil
	}
	limits, err := parseSizeLimits(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %s: %w", MainConfigPath, mainSizeLimitsKey, err)
	}
	return limits, nil
}

func parseSizeLimits(raw json.RawMessage) (*SizeLimits, error) {
	if string(raw) == "null" {
		return nil, errors.New("want an object")
	}
	var in struct {
		WarnBelow *int       `json:"warn-below"`
		Rules     []SizeRule `json:"rules"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return nil, err
	}
	out := &SizeLimits{WarnBelow: DefaultWarnBelow, Rules: in.Rules}
	if in.WarnBelow != nil {
		out.WarnBelow = *in.WarnBelow
	}
	if out.WarnBelow < 0 {
		return nil, errors.New("warn-below is negative")
	}
	if len(out.Rules) == 0 {
		return nil, errors.New("rules is empty")
	}
	for i, r := range out.Rules {
		var problem string
		switch {
		case r.Per != SizePerFile && r.Per != SizePerDir:
			problem = fmt.Sprintf("per is %q, want %s or %s", r.Per, SizePerFile, SizePerDir)
		case len(r.Files) == 0:
			problem = "files is empty"
		case slices.Contains(r.Files, "") || slices.Contains(r.Exclude, ""):
			problem = "empty glob"
		case r.MaxLines < 1:
			problem = "max-lines must be at least 1"
		default:
			continue
		}
		return nil, fmt.Errorf("rules[%d]: %s", i, problem)
	}
	return out, nil
}
