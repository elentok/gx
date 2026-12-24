package mockcapture

import (
	"errors"
	"fmt"
	"html"
	"strings"

	"github.com/elentok/gx/skills"
)

// variantFields says which version of a switcher mock a listed state is in.
type variantFields struct {
	Variant      string `json:"variant"`
	VariantLabel string `json:"variant_label"`
}

// switcherHead keeps a hidden variant laid out, because with display:none
// Chromium loses its saved scroll positions, and lets a state wider than the
// screen scroll inside its own section.
const switcherHead = `<meta name="viewport" content="width=device-width, initial-scale=1">
<style>[data-v][hidden]{display:block!important;visibility:hidden;height:0;overflow:hidden}</style>
<style>body{margin:0}[data-mock-state]{overflow-x:auto}</style>
`

// variantCheck holds what the states seen so far say about the variants.
type variantCheck struct {
	switcher bool
	// labels maps each variant key to its label, empty while none is given.
	labels map[string]string
}

func (c *variantCheck) add(state string, v variantFields) error {
	if !c.switcher {
		if v != (variantFields{}) {
			return fmt.Errorf("state %q: variant and variant_label need --switcher", state)
		}
		return nil
	}
	if v.Variant == "" {
		return fmt.Errorf("state %q: no variant", state)
	}
	if c.labels == nil {
		c.labels = map[string]string{}
	}
	label := c.labels[v.Variant]
	if label != "" && v.VariantLabel != "" && label != v.VariantLabel {
		return fmt.Errorf("variant %q has two labels: %q and %q", v.Variant, label, v.VariantLabel)
	}
	if label == "" {
		c.labels[v.Variant] = v.VariantLabel
	}
	return nil
}

// done checks what only the whole list can say.
func (c *variantCheck) done() error {
	if c.switcher && len(c.labels) < 2 {
		return errors.New("--switcher needs at least two variants")
	}
	return nil
}

// switcherPage is the body of a switcher mock: one group per variant, in the
// order the variants first appear, then the standard switcher.
func switcherPage(sections []section) (string, error) {
	snippet, err := skills.Bundle.ReadFile("gx-prototype/switcher-snippet.html")
	if err != nil {
		return "", err
	}
	var keys []string
	groups, labels := map[string]string{}, map[string]string{}
	for _, s := range sections {
		key := s.variant.Variant
		if _, seen := groups[key]; !seen {
			keys = append(keys, key)
		}
		groups[key] += s.text
		if s.variant.VariantLabel != "" {
			labels[key] = s.variant.VariantLabel
		}
	}
	var b strings.Builder
	for _, key := range keys {
		label := labels[key]
		if label == "" {
			label = key
		}
		fmt.Fprintf(&b, "<div data-v=\"%s\" data-name=\"%s\">\n%s</div>\n",
			html.EscapeString(key), html.EscapeString(label), groups[key])
	}
	b.Write(snippet)
	return b.String(), nil
}
