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

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/config/registry"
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
	// AffectedVerifyKey is the toggle's name in .gx/config.json and project.json.
	AffectedVerifyKey = "affected-verify"
)

// AffectedVerifyAt reads the affected-verify key of the main file in root:
// "" when the file or the key is absent, an error naming the key for a value
// other than full or affected.
func AffectedVerifyAt(root string) (string, error) {
	data, err := os.ReadFile(filepath.Join(root, MainConfigPath))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	top, _, err := parseMainFile(data)
	if err != nil {
		return "", err
	}
	raw, ok := top[AffectedVerifyKey]
	if !ok {
		return "", nil
	}
	var v string
	if err := json.Unmarshal(raw, &v); err != nil || !slices.Contains(registry.AffectedVerifyChoices, v) {
		return "", fmt.Errorf("%s: %s: want %q or %q", MainConfigPath, AffectedVerifyKey, "full", "affected")
	}
	return v, nil
}

// EffectiveAffectedVerify is the toggle in force: project.json, else the check
// config at root, else full. A project with no repo gx file passes root "".
func EffectiveAffectedVerify(root string, pf config.ProjectFile) (string, error) {
	if err := config.ValidateProjectFile(pf); err != nil {
		return "", err
	}
	if pf.AffectedVerify != nil {
		return *pf.AffectedVerify, nil
	}
	if root != "" {
		if v, err := AffectedVerifyAt(root); err != nil || v != "" {
			return v, err
		}
	}
	return "full", nil
}

// parseMainFile returns the top-level keys of the main file. A key this gx does
// not know is a warning, not an error: the file may come from a newer gx.
func parseMainFile(data []byte) (map[string]json.RawMessage, warnings, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		return nil, nil, fmt.Errorf("%s: invalid JSON: %v", MainConfigPath, err)
	}
	// `null` unmarshals cleanly into a nil map, which a save cannot write to.
	if top == nil {
		return nil, nil, fmt.Errorf("%s: want a JSON object; %s", MainConfigPath, RebuildHint)
	}
	var w warnings
	for _, key := range slices.Sorted(maps.Keys(top)) {
		switch key {
		case "$schema", mainChecksKey, mainSizeLimitsKey, AffectedVerifyKey:
		default:
			w = append(w, fmt.Sprintf("%s: unknown key %q (want $schema, %s, %s, %s); %s", MainConfigPath, key, mainChecksKey, mainSizeLimitsKey, AffectedVerifyKey, RebuildHint))
		}
	}
	return top, w, nil
}

// RepoChecks finds the repo's checks in root: the checks key of the main file,
// else the old file. path is the file in force, or "" when the repo has none.
func RepoChecks(root string) (path string, checks json.RawMessage, err error) {
	path, checks, _, err = repoChecks(root)
	return path, checks, err
}

// repoChecks is RepoChecks plus the warnings of the main file.
func repoChecks(root string) (path string, checks json.RawMessage, w warnings, err error) {
	legacy, err := os.ReadFile(filepath.Join(root, LegacyChecksPath))
	hasLegacy := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", nil, nil, err
	}
	main, err := os.ReadFile(filepath.Join(root, MainConfigPath))
	switch {
	case err == nil:
		var top map[string]json.RawMessage
		if top, w, err = parseMainFile(main); err != nil {
			return "", nil, nil, err
		}
		if raw, ok := top[mainChecksKey]; ok {
			if hasLegacy {
				return "", nil, nil, fmt.Errorf("%s has checks and %s also exists; keep only one", MainConfigPath, LegacyChecksPath)
			}
			return MainConfigPath, raw, w, nil
		}
	case !errors.Is(err, os.ErrNotExist):
		return "", nil, nil, err
	}
	if hasLegacy {
		return LegacyChecksPath, legacy, w, nil
	}
	return "", nil, w, nil
}

// MainFileWithChecks returns the main file prev (nil when there is none) with
// its checks key set to checks and its other keys kept. changed is false when
// prev already holds these checks, whatever its layout.
func MainFileWithChecks(prev []byte, checks json.RawMessage) (body []byte, changed bool, err error) {
	top := map[string]json.RawMessage{}
	if prev != nil {
		var w warnings
		if top, w, err = parseMainFile(prev); err != nil {
			return nil, false, err
		}
		// A save must not keep a key this gx cannot vouch for.
		if len(w) > 0 {
			return nil, false, errors.New(w[0])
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
