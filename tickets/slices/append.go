package slices

import (
	"fmt"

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

// Rename changes the epic name of the entry for oldEpic to newEpic, under the
// locked frontmatter editor. Its branch and its position stay. An epic the list
// does not hold changes nothing.
func Rename(designPath, oldEpic, newEpic string) error {
	return epicstamp.EditEpicFrontmatter(designPath, func(mapping *yaml.Node) (bool, error) {
		i := epicstamp.MappingKeyIndex(mapping, frontmatterKey)
		if i < 0 || mapping.Content[i+1].Kind != yaml.SequenceNode {
			return false, nil
		}
		for _, n := range mapping.Content[i+1].Content {
			var e Entry
			if err := n.Decode(&e); err != nil {
				return false, fmt.Errorf("%s: %w", frontmatterKey, err)
			}
			if e.Epic != oldEpic {
				continue
			}
			k := epicstamp.MappingKeyIndex(n, "epic")
			if k < 0 {
				return false, nil
			}
			n.Content[k+1].Value = newEpic
			return true, nil
		}
		return false, nil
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
