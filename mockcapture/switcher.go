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
	// keys holds the variant keys in the order they first appear.
	keys []string
	// labels maps each variant key to its label, empty while none is given.
	labels map[string]string
}

// variantName is one variant of a switcher mock.
type variantName struct{ key, label string }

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
	label, seen := c.labels[v.Variant]
	if !seen {
		c.keys = append(c.keys, v.Variant)
	}
	if label != "" && v.VariantLabel != "" && label != v.VariantLabel {
		return fmt.Errorf("variant %q has two labels: %q and %q", v.Variant, label, v.VariantLabel)
	}
	if label == "" {
		c.labels[v.Variant] = v.VariantLabel
	}
	return nil
}

// done checks what only the whole list can say, and returns the variants; a
// variant that no state labels has its key as the label.
func (c *variantCheck) done() ([]variantName, error) {
	if c.switcher && len(c.keys) < 2 {
		return nil, errors.New("--switcher needs at least two variants")
	}
	var names []variantName
	for _, key := range c.keys {
		label := c.labels[key]
		if label == "" {
			label = key
		}
		names = append(names, variantName{key, label})
	}
	return names, nil
}

// switcherPage is the body of a switcher mock: one group per variant, in the
// order of variants, then the standard switcher.
func switcherPage(sections []section, variants []variantName) (string, error) {
	snippet, err := skills.Bundle.ReadFile("gx-prototype/switcher-snippet.html")
	if err != nil {
		return "", err
	}
	groups := map[string]string{}
	for _, s := range sections {
		groups[s.variant.Variant] += s.text
	}
	var b strings.Builder
	for _, v := range variants {
		fmt.Fprintf(&b, "<div data-v=\"%s\" data-name=\"%s\">\n%s</div>\n",
			html.EscapeString(v.key), html.EscapeString(v.label), groups[v.key])
	}
	b.Write(snippet)
	return b.String(), nil
}
