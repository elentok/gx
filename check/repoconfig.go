package check

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
)

const (
	// MainConfigPath is the repo-relative main project config; a save of the
	// repo checks goes to its checks key.
	MainConfigPath = ".gx/config.json"
	// LegacyChecksPath is the repo-relative old checks file, still read when the
	// main file holds no checks.
	LegacyChecksPath = ".gx/checks.json"
)

const (
	mainChecksKey = "checks"
	// mainSizeLimitsKey is read by SizeLimitsAt alone; the checks ignore it.
	mainSizeLimitsKey = "size-limits"
	mainChecksWhere   = "the " + mainChecksKey + " key of " + MainConfigPath
)

// parseMainFile returns the top-level keys of the main file.
func parseMainFile(data []byte) (map[string]json.RawMessage, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		return nil, fmt.Errorf("%s: invalid JSON: %v", MainConfigPath, err)
	}
	// `null` unmarshals cleanly into a nil map, which a save cannot write to.
	if top == nil {
		return nil, fmt.Errorf("%s: want a JSON object; %s", MainConfigPath, RebuildHint)
	}
	for _, key := range slices.Sorted(maps.Keys(top)) {
		switch key {
		case "$schema", mainChecksKey, mainSizeLimitsKey:
		default:
			return nil, fmt.Errorf("%s: unknown key %q (want $schema, %s, %s); %s", MainConfigPath, key, mainChecksKey, mainSizeLimitsKey, RebuildHint)
		}
	}
	return top, nil
}

// RepoChecks finds the repo's checks in root: the checks key of the main file,
// else the old file. path is the file in force, or "" when the repo has none.
func RepoChecks(root string) (path string, checks json.RawMessage, err error) {
	legacy, err := os.ReadFile(filepath.Join(root, LegacyChecksPath))
	hasLegacy := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", nil, err
	}
	main, err := os.ReadFile(filepath.Join(root, MainConfigPath))
	switch {
	case err == nil:
		top, err := parseMainFile(main)
		if err != nil {
			return "", nil, err
		}
		if raw, ok := top[mainChecksKey]; ok {
			if hasLegacy {
				return "", nil, fmt.Errorf("%s has checks and %s also exists; keep only one", MainConfigPath, LegacyChecksPath)
			}
			return MainConfigPath, raw, nil
		}
	case !errors.Is(err, os.ErrNotExist):
		return "", nil, err
	}
	if hasLegacy {
		return LegacyChecksPath, legacy, nil
	}
	return "", nil, nil
}

// MainFileWithChecks returns the main file prev (nil when there is none) with
// its checks key set to checks and its other keys kept. changed is false when
// prev already holds these checks, whatever its layout.
func MainFileWithChecks(prev []byte, checks json.RawMessage) (body []byte, changed bool, err error) {
	top := map[string]json.RawMessage{}
	if prev != nil {
		if top, err = parseMainFile(prev); err != nil {
			return nil, false, err
		}
	}
	var want, have bytes.Buffer
	if err := json.Compact(&want, checks); err != nil {
		return nil, false, err
	}
	if old, ok := top[mainChecksKey]; ok && json.Compact(&have, old) == nil && bytes.Equal(have.Bytes(), want.Bytes()) {
		return prev, false, nil
	}
	top[mainChecksKey] = checks
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	// Commands hold && and >, which must stay readable.
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(top); err != nil {
		return nil, false, err
	}
	return out.Bytes(), true, nil
}
