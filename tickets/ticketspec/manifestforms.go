package ticketspec

import (
	"bytes"
	"errors"
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// A manifest is either the bare list of entries, or a mapping that holds the
// list under `tickets` next to the ManifestSplit keys.

// ManifestSplit is what a manifest says about the plan's Slices.
type ManifestSplit struct {
	NoSplitReason string `yaml:"no_split_reason,omitempty"`
	// Slices is in Slice order.
	Slices []SliceRecord `yaml:"slices,omitempty"`
}

// SliceRecord is one Slice of a Design's manifest. In a split, its tickets are
// the entries whose `slice` is its 1-based position. The record of a one-Slice
// Design holds only its epic.
type SliceRecord struct {
	Title    string   `yaml:"title,omitempty"`
	Delivers string   `yaml:"delivers,omitempty"`
	Stories  []string `yaml:"stories,omitempty"`
	Refactor bool     `yaml:"refactor,omitempty"`
	Reason   string   `yaml:"reason,omitempty"`
	Epic     string   `yaml:"epic,omitempty"`
	// Needs are the epics of the earlier Slices this one depends on. A split
	// records it even when empty; nil marks a manifest made before gx did.
	Needs *[]string `yaml:"needs,omitempty"`
}

const entriesKey = "tickets"

// LoadManifest reads either form as written, without checking the entries or
// reading their bodies.
func LoadManifest(path string) (Manifest, error) {
	var m Manifest
	data, err := os.ReadFile(path)
	if err != nil {
		return m, err
	}
	var node yaml.Node
	if err := yaml.Unmarshal(data, &node); err != nil {
		return m, fmt.Errorf("manifest %s: %w", path, err)
	}
	var doc struct {
		ManifestSplit `yaml:",inline"`
		Tickets       []ManifestEntry `yaml:"tickets"`
	}
	var target any = &doc.Tickets
	if len(node.Content) > 0 && node.Content[0].Kind == yaml.MappingNode {
		target = &doc
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(target); err != nil {
		return m, fmt.Errorf("manifest %s: %w", path, err)
	}
	var errs []error
	for _, e := range doc.Tickets {
		if e.Slice < 0 || e.Slice > len(doc.Slices) {
			errs = append(errs, fmt.Errorf("manifest %s: %s: slice %d: the manifest has %d Slices", path, e.Slug, e.Slice, len(doc.Slices)))
		}
	}
	return Manifest{ManifestSplit: doc.ManifestSplit, Entries: doc.Tickets}, errors.Join(errs...)
}

// parseEntryList returns the document of manifest and its entry list in either
// form, or a nil list when there is none.
func parseEntryList(manifest []byte) (doc yaml.Node, list *yaml.Node, err error) {
	if err := yaml.Unmarshal(manifest, &doc); err != nil {
		return doc, nil, err
	}
	if len(doc.Content) == 0 {
		return doc, nil, nil
	}
	root := doc.Content[0]
	if root.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(root.Content); i += 2 {
			if root.Content[i].Value == entriesKey {
				root = root.Content[i+1]
				break
			}
		}
	}
	if root.Kind != yaml.SequenceNode {
		return doc, nil, nil
	}
	return doc, root, nil
}

func isMappingForm(doc yaml.Node) bool {
	return len(doc.Content) > 0 && doc.Content[0].Kind == yaml.MappingNode
}

// setSplit puts manifest in the form split needs: the bare list when split says
// nothing, else a mapping around the same entry list.
func setSplit(manifest []byte, split ManifestSplit) ([]byte, error) {
	doc, list, err := parseEntryList(manifest)
	if err != nil || list == nil {
		return manifest, err
	}
	if split.NoSplitReason == "" && len(split.Slices) == 0 {
		if !isMappingForm(doc) {
			return manifest, nil
		}
		return yaml.Marshal(list)
	}
	var root yaml.Node
	if err := root.Encode(split); err != nil {
		return nil, err
	}
	root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: entriesKey}, list)
	return yaml.Marshal(&root)
}
