// Package mockcheck validates a mock check's result lines. A `pass` must cite
// two viewable PNGs or a look report with clean rows for the cited scope.
package mockcheck

import (
	"fmt"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// StaleBuild returns a problem line when a pass cannot rest on the web build:
// the built index.html is missing, or a non-test file under webuiDir/src is
// strictly newer than it. It returns "" when the build is fresh.
func StaleBuild(webuiDir string) string {
	if reason := StaleBuildReason(webuiDir); reason != "" {
		return reason + ": run `gx brief web-build`, then shoot the built page again"
	}
	return ""
}

// IsWebTestFile reports whether the file at path, under the web source folder, is
// only for tests. Such a file is not in the built app, so a change to it neither
// makes the build stale nor unbinds a Mock result.
func IsWebTestFile(path string) bool {
	name := filepath.Base(path)
	return strings.Contains(name, ".test.") || strings.Contains(name, ".testutil.") ||
		strings.HasSuffix(strings.TrimSuffix(name, filepath.Ext(name)), "TestKit") || name == "test-setup.ts"
}

// StaleBuildReason is StaleBuild without the advice on what to do next.
func StaleBuildReason(webuiDir string) string {
	built, err := os.Stat(filepath.Join(webuiDir, "dist", "index.html"))
	if err != nil {
		return "web build missing (" + filepath.Join(webuiDir, "dist", "index.html") + ")"
	}
	var newest string
	var newestTime time.Time
	_ = filepath.WalkDir(filepath.Join(webuiDir, "src"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() || IsWebTestFile(path) {
			return nil
		}
		if info, err := d.Info(); err == nil && info.ModTime().After(newestTime) {
			newest, newestTime = path, info.ModTime()
		}
		return nil
	})
	if newestTime.After(built.ModTime()) {
		return "web build is older than " + newest
	}
	return ""
}

// minPNGBytes is the smallest file a real part crop can be; a blank or
// failed capture encodes to less.
const minPNGBytes = 200

// Validate checks result lines of the form
//
//	<state>: pass <mock.png> <built.png> | <mock selector> | <built selector>
//	<state>: pass helper <rows file> | <mock selector> | <built selector>
//	<state>: fail <differences>
//	<state>: unchecked <reason>
//
// A mock selector that names `data-mock-part` needs a built selector naming the
// same part. One that names only `data-mock-state` allows any built selector.
//
// It returns problems and one confirmation per validated image or helper
// citation, so silence is never a pass. Blank lines are skipped, and a text
// with no other line is itself a problem.
func Validate(text string) (problems, viewed []string) {
	if strings.TrimSpace(text) == "" {
		return []string{"no result lines"}, nil
	}
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		v, lineProblems := validateLine(line)
		viewed = append(viewed, v...)
		for _, p := range lineProblems {
			problems = append(problems, fmt.Sprintf("line %d: %s", i+1, p))
		}
	}
	return problems, viewed
}

// Summary counts the result lines by verdict. Lines with no known verdict are
// not counted; Validate reports them.
func Summary(text string) (pass, fail, unchecked int) {
	for line := range strings.SplitSeq(text, "\n") {
		_, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		switch v, _, _ := strings.Cut(strings.TrimSpace(rest), " "); v {
		case "pass":
			pass++
		case "fail":
			fail++
		case "unchecked":
			unchecked++
		}
	}
	return pass, fail, unchecked
}

// HasPass reports whether any result line carries a `pass` verdict.
func HasPass(text string) bool {
	pass, _, _ := Summary(text)
	return pass > 0
}

func validateLine(line string) (viewed, problems []string) {
	state, rest, ok := strings.Cut(line, ":")
	state = strings.TrimSpace(state)
	if !ok || state == "" {
		return nil, []string{"want `<state>: pass|fail|unchecked ...`"}
	}
	verdict, detail, _ := strings.Cut(strings.TrimSpace(rest), " ")
	switch verdict {
	case "fail", "unchecked":
		return nil, nil
	case "pass":
		parts := strings.Split(detail, "|")
		paths := strings.Fields(parts[0])
		helper := len(paths) > 0 && paths[0] == "helper"
		if len(paths) > 2 && slices.Contains(paths, "helper") {
			return nil, []string{"pass cannot mix PNG paths and a helper citation"}
		}
		if helper && len(paths) == 1 {
			return nil, []string{"pass helper needs a rows file"}
		}
		if len(paths) != 2 {
			return nil, []string{"pass needs the mock and built PNG paths"}
		}
		if len(parts) != 3 {
			if helper {
				return nil, []string{"pass needs `| <mock selector> | <built selector>` after the helper citation"}
			}
			return nil, []string{"pass needs `| <mock selector> | <built selector>` after the PNG paths"}
		}
		mockSel, builtSel := strings.TrimSpace(parts[1]), strings.TrimSpace(parts[2])
		if p := compareSelectors(mockSel, builtSel); p != "" {
			return nil, []string{p}
		}
		if helper {
			return checkLook(paths[1], state, lastPart(mockSel))
		}
		if p := checkLookBeside(paths, state); p != "" {
			return nil, []string{p}
		}
		for _, p := range paths {
			info, err := CheckPNG(p)
			if err != nil {
				return viewed, []string{fmt.Sprintf("pass names an unviewable PNG: %v", err)}
			}
			viewed = append(viewed, fmt.Sprintf("%s: %s ok (%s, %d bytes)", state, p, mockSel, info))
		}
		return viewed, nil
	}
	return nil, []string{fmt.Sprintf("unknown verdict %q", verdict)}
}

// partName captures the value of a `data-mock-part` attribute selector, in
// any of its quoting forms.
var partName = regexp.MustCompile(`data-mock-part\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\]\s"']+))`)

// compareSelectors says why the two selectors of a `pass` do not show the same
// thing. A part must be found by its hook on both sides. A whole state has no
// shared hook, because built pages carry no `data-mock-state`.
func compareSelectors(mockSel, builtSel string) string {
	switch {
	case strings.Contains(mockSel, "data-mock-part"):
		if name := lastPart(mockSel); name == "" || name != lastPart(builtSel) {
			return fmt.Sprintf("pass compares different parts: %q vs %q", mockSel, builtSel)
		}
	case strings.Contains(mockSel, "data-mock-state"):
		if builtSel == "" {
			return fmt.Sprintf("pass of the whole state %q needs a built selector", mockSel)
		}
	default:
		return fmt.Sprintf("pass mock selector %q names neither data-mock-part nor data-mock-state", mockSel)
	}
	return ""
}

// lastPart is the name of the innermost part a selector names, or "".
func lastPart(sel string) string {
	m := partName.FindAllStringSubmatch(sel, -1)
	if len(m) == 0 {
		return ""
	}
	last := m[len(m)-1]
	return last[1] + last[2] + last[3]
}

// CheckPNG returns the size of the PNG at path, or why it is not a viewable
// image: unreadable, too small to be a real crop, undecodable or empty.
func CheckPNG(path string) (int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return 0, err
	}
	if st.Size() < minPNGBytes {
		return 0, fmt.Errorf("%s: only %d bytes, a blank capture", path, st.Size())
	}
	cfg, err := png.DecodeConfig(f)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", path, err)
	}
	if cfg.Width == 0 || cfg.Height == 0 {
		return 0, fmt.Errorf("%s: empty image", path)
	}
	return st.Size(), nil
}
