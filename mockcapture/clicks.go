package mockcapture

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"regexp"
	"strings"
	"time"
)

// buildClicksAttr matches what openFieldAttrs writes, with the record of an
// earlier change. The list may also be single-quoted, as a hand-written mock has
// it.
var buildClicksAttr = regexp.MustCompile(`\sdata-mock-build-clicks=(?:"[^"]*"|'[^']*')(\sdata-mock-build-clicks-by="[^"]*"\sdata-mock-build-clicks-time="[^"]*")?`)

// ParseClicks reads a click list as a state list gives it: a JSON list of
// selectors.
func ParseClicks(text string) ([]string, error) {
	var clicks []string
	err := decodeStrict(strings.NewReader(text), &clicks)
	// The state list takes null as "not given", which is no new list.
	if err == nil && clicks == nil {
		err = errors.New("null is not a list")
	}
	if err != nil {
		return nil, fmt.Errorf("%w (want a JSON list of selectors)", err)
	}
	return clicks, nil
}

// SetBuildClicks returns src with the build click list of the named state
// replaced, on the full state and on its variants, and records who changed it and
// when. Every other byte is kept.
func SetBuildClicks(src []byte, state string, clicks []string, by string, at time.Time) ([]byte, error) {
	spans, err := stateSpans(src)
	if err != nil {
		return nil, err
	}
	list, err := json.Marshal(clicks)
	if err != nil {
		return nil, err
	}
	attrs := fmt.Sprintf(` data-mock-build-clicks="%s" data-mock-build-clicks-by="%s" data-mock-build-clicks-time="%s"`,
		html.EscapeString(string(list)), html.EscapeString(by), at.UTC().Format(time.RFC3339))
	var out []byte
	copied := 0
	for _, span := range spans {
		if span.name != state {
			continue
		}
		at := buildClicksAttr.FindIndex(src[span.start:span.tagEnd])
		if at == nil {
			return nil, fmt.Errorf("state %q stores no build click list", state)
		}
		out = append(out, src[copied:span.start+at[0]]...)
		out = append(out, attrs...)
		copied = span.start + at[1]
	}
	if copied == 0 {
		return nil, fmt.Errorf("the mock has no state %q", state)
	}
	return append(out, src[copied:]...), nil
}
