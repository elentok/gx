package slices

import (
	"fmt"
	stdslices "slices"

	"github.com/elentok/gx/tickets/epicstamp"
	"gopkg.in/yaml.v3"
)

const frontmatterKey = "slices"

// Append inserts entry at position pos (0..len) of the Design's list, which
// lives in the entry file under designPath. It runs under the locked
// frontmatter editor, keeps every other key and the body, and refuses an epic
// the list already holds.
func Append(designPath string, pos int, entry Entry) error {
	return insert(epicstamp.EditEpicFrontmatter, designPath, pos, entry)
}

// AppendInner is Append without the project lock, for a migration step that
// already holds it exclusive.
func AppendInner(designPath string, pos int, entry Entry) error {
	return insert(epicstamp.EditEpicFrontmatterInner, designPath, pos, entry)
}

func insert(edit func(string, func(*yaml.Node) (bool, error)) error, designPath string, pos int, entry Entry) error {
	if entry.Epic == "" {
		return fmt.Errorf("slice entry has no epic")
	}
	return edit(designPath, func(mapping *yaml.Node) (bool, error) {
		var node yaml.Node
		if err := node.Encode(entry); err != nil {
			return false, err
		}
		i := epicstamp.MappingKeyIndex(mapping, frontmatterKey)
		if i < 0 {
			mapping.Content = append(mapping.Content,
				&yaml.Node{Kind: yaml.ScalarNode, Value: frontmatterKey},
				&yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"})
			i = len(mapping.Content) - 2
		}
		seq := mapping.Content[i+1]
		if seq.Kind != yaml.SequenceNode {
			return false, fmt.Errorf("%s is not a list", frontmatterKey)
		}
		var existing []Entry
		if err := seq.Decode(&existing); err != nil {
			return false, fmt.Errorf("%s: %w", frontmatterKey, err)
		}
		for _, e := range existing {
			if e.Epic == entry.Epic {
				return false, fmt.Errorf("%s already lists %q", frontmatterKey, entry.Epic)
			}
		}
		if pos < 0 || pos > len(seq.Content) {
			return false, fmt.Errorf("position %d outside the list of %d", pos, len(seq.Content))
		}
		seq.Content = append(seq.Content, nil)
		copy(seq.Content[pos+1:], seq.Content[pos:])
		seq.Content[pos] = &node
		return true, nil
	})
}

// Put lists entry: it sets the spec fields of the entry that already holds the
// epic, keeping its branch and position, else inserts it at pos, or at the end
// of a shorter list.
func Put(designPath string, pos int, entry Entry) error {
	listed, length := false, 0
	err := epicstamp.EditEpicFrontmatter(designPath, func(mapping *yaml.Node) (bool, error) {
		i := epicstamp.MappingKeyIndex(mapping, frontmatterKey)
		if i < 0 || mapping.Content[i+1].Kind != yaml.SequenceNode {
			return false, nil
		}
		length = len(mapping.Content[i+1].Content)
		for _, n := range mapping.Content[i+1].Content {
			var e Entry
			if err := n.Decode(&e); err != nil {
				return false, fmt.Errorf("%s: %w", frontmatterKey, err)
			}
			if e.Epic != entry.Epic {
				continue
			}
			listed = true
			filled := entry
			filled.Branch = e.Branch
			return true, n.Encode(filled)
		}
		return false, nil
	})
	if err != nil || listed {
		return err
	}
	return Append(designPath, min(pos, length), entry)
}

// Rename changes the epic name oldEpic to newEpic, in its entry and in every
// `needs` list, under the locked frontmatter editor. Branches and positions
// stay. An epic the list does not name changes nothing.
func Rename(designPath, oldEpic, newEpic string) error {
	return epicstamp.EditEpicFrontmatter(designPath, func(mapping *yaml.Node) (bool, error) {
		i := epicstamp.MappingKeyIndex(mapping, frontmatterKey)
		if i < 0 || mapping.Content[i+1].Kind != yaml.SequenceNode {
			return false, nil
		}
		changed := false
		rename := func(n *yaml.Node) {
			if n.Value == oldEpic {
				n.Value, changed = newEpic, true
			}
		}
		for _, n := range mapping.Content[i+1].Content {
			if k := epicstamp.MappingKeyIndex(n, "epic"); k >= 0 {
				rename(n.Content[k+1])
			}
			if k := epicstamp.MappingKeyIndex(n, "needs"); k >= 0 {
				for _, need := range n.Content[k+1].Content {
					rename(need)
				}
			}
		}
		return changed, nil
	})
}

// NeedAllEarlierInner records every Slice of the Design's list as needing all
// the earlier ones. Like AppendInner it is for a migration step. No entry may
// have `needs` yet.
func NeedAllEarlierInner(designPath string) error {
	return epicstamp.EditEpicFrontmatterInner(designPath, func(mapping *yaml.Node) (bool, error) {
		i := epicstamp.MappingKeyIndex(mapping, frontmatterKey)
		if i < 0 || mapping.Content[i+1].Kind != yaml.SequenceNode {
			return false, nil
		}
		var earlier []string
		changed := false
		for _, n := range mapping.Content[i+1].Content {
			var e Entry
			if err := n.Decode(&e); err != nil {
				return false, fmt.Errorf("%s: %w", frontmatterKey, err)
			}
			if len(earlier) > 0 {
				var needs yaml.Node
				if err := needs.Encode(earlier); err != nil {
					return false, err
				}
				n.Content = append(n.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: "needs"}, &needs)
				changed = true
			}
			earlier = append(earlier, e.Epic)
		}
		return changed, nil
	})
}

// Reorder puts the list's entries in the order of epics, which must name each
// listed epic once. It moves the YAML nodes, so every entry keeps its content,
// unknown keys included. An order equal to the current one writes nothing.
func Reorder(designPath string, epics []string) error {
	return epicstamp.EditEpicFrontmatter(designPath, func(mapping *yaml.Node) (bool, error) {
		i := epicstamp.MappingKeyIndex(mapping, frontmatterKey)
		if i < 0 || mapping.Content[i+1].Kind != yaml.SequenceNode {
			return false, fmt.Errorf("%s is not a list", frontmatterKey)
		}
		seq := mapping.Content[i+1]
		byEpic := map[string]*yaml.Node{}
		for _, n := range seq.Content {
			var e Entry
			if err := n.Decode(&e); err != nil {
				return false, fmt.Errorf("%s: %w", frontmatterKey, err)
			}
			byEpic[e.Epic] = n
		}
		next := make([]*yaml.Node, 0, len(epics))
		for _, epic := range epics {
			n, ok := byEpic[epic]
			if !ok {
				return false, fmt.Errorf("%s does not list %q", frontmatterKey, epic)
			}
			delete(byEpic, epic)
			next = append(next, n)
		}
		if len(byEpic) > 0 {
			return false, fmt.Errorf("the new order leaves out %d listed epics", len(byEpic))
		}
		changed := !stdslices.Equal(next, seq.Content)
		seq.Content = next
		return changed, nil
	})
}

// Remove deletes the entry for epic from the Design's list, under the locked
// frontmatter editor. An epic the list does not hold changes nothing.
func Remove(designPath, epic string) error {
	return epicstamp.EditEpicFrontmatter(designPath, func(mapping *yaml.Node) (bool, error) {
		i := epicstamp.MappingKeyIndex(mapping, frontmatterKey)
		if i < 0 || mapping.Content[i+1].Kind != yaml.SequenceNode {
			return false, nil
		}
		seq := mapping.Content[i+1]
		for j, n := range seq.Content {
			var e Entry
			if err := n.Decode(&e); err != nil {
				return false, fmt.Errorf("%s: %w", frontmatterKey, err)
			}
			if e.Epic == epic {
				seq.Content = append(seq.Content[:j], seq.Content[j+1:]...)
				return true, nil
			}
		}
		return false, nil
	})
}
