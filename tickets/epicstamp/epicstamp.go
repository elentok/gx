// Package epicstamp writes the frontmatter of an epic's ticket.md: it creates
// the file and stamps, overwrites and clears its keys.
package epicstamp

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/projectlock"
	"github.com/elentok/gx/tickets/schema"
	"gopkg.in/yaml.v3"
)

// WriteEpicTicketMD writes a minimal ticket.md for the epic at epicPath, with
// the given status and the directory name as its heading. An existing
// ticket.md is left alone: it carries the epic's own fields and body.
func WriteEpicTicketMD(epicPath string, status schema.Status) error {
	unlockProject, err := projectlock.Shared(epicPath)
	if err != nil {
		return err
	}
	defer unlockProject()
	f, err := os.OpenFile(filepath.Join(epicPath, "ticket.md"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(f, "---\nstatus: %s\n---\n\n# %s\n", status, filepath.Base(epicPath))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// EpicTiming is an epic's optional started_at/completed_at pair, as stored in
// ticket.md's frontmatter (and in migrate's old-shape epic.yaml sidecar).
type EpicTiming struct {
	StartedAt   *time.Time `yaml:"started_at,omitempty"`
	CompletedAt *time.Time `yaml:"completed_at,omitempty"`
}

// StampEpicStarted writes started_at into scratchDir/epicName's ticket.md
// frontmatter. It is idempotent:
// if started_at is already set, it leaves the file untouched, so calling it
// on every ticket claim — not just the epic's first — never overwrites an
// already-recorded start time across a resumed or reattached run.
func StampEpicStarted(scratchDir, epicName string, now time.Time) error {
	return stampEpicTiming(scratchDir, epicName, func(wire *EpicTiming) bool {
		if wire.StartedAt != nil {
			return false
		}
		wire.StartedAt = &now
		return true
	})
}

// StampEpicCompleted writes completed_at into scratchDir/epicName's
// ticket.md frontmatter. It is idempotent the same way StampEpicStarted is: a
// completed_at already on disk is left alone, so completion is only ever
// recorded once, at genuine completion.
func StampEpicCompleted(scratchDir, epicName string, now time.Time) error {
	return StampEpicFields(filepath.Join(scratchDir, epicName), map[string]any{"completed_at": now})
}

// StampEpicDesignStarted writes design_started_at into epicPath's ticket.md
// frontmatter, once: the first design session on a map sets it and later ones
// leave it.
func StampEpicDesignStarted(epicPath string, now time.Time) error {
	return StampEpicFields(epicPath, map[string]any{"design_started_at": now})
}

// StampEpicMerged writes merged_at into epicPath's ticket.md frontmatter,
// once: a merged_at already on disk is left alone.
func StampEpicMerged(epicPath string, now time.Time) error {
	return StampEpicFields(epicPath, map[string]any{"merged_at": now})
}

// StampEpicFields sets each key in fields on the epic's ticket.md frontmatter
// unless the key is already there: an existing stamp is never overwritten, and
// every other key and the body are kept. Retro stamping and `gx evolve skip`
// reuse it for their own keys.
func StampEpicFields(epicPath string, fields map[string]any) error {
	return stampEpicFields(editEpicFrontmatter, epicPath, fields, false)
}

// StampEpicFieldsInner is StampEpicFields without the project's migration lock,
// for migration steps, which run while their migration holds it exclusive.
func StampEpicFieldsInner(epicPath string, fields map[string]any) error {
	return stampEpicFields(EditEpicFrontmatterInner, epicPath, fields, false)
}

// OverwriteEpicFields is StampEpicFields for keys a later run legitimately
// replaces (a forced re-run's evolve_ticket): an existing value is rewritten.
func OverwriteEpicFields(epicPath string, fields map[string]any) error {
	return stampEpicFields(editEpicFrontmatter, epicPath, fields, true)
}

// OverwriteEpicFieldsInner is OverwriteEpicFields without the migration lock.
func OverwriteEpicFieldsInner(epicPath string, fields map[string]any) error {
	return stampEpicFields(EditEpicFrontmatterInner, epicPath, fields, true)
}

// ClearEpicFields removes each key from the epic's ticket.md frontmatter. A key
// that is not there is skipped, and the file is untouched when none is.
func ClearEpicFields(epicPath string, keys ...string) error {
	return editEpicFrontmatter(epicPath, clearKeys(keys))
}

// ClearEpicFieldsInner is ClearEpicFields without the migration lock.
func ClearEpicFieldsInner(epicPath string, keys ...string) error {
	return EditEpicFrontmatterInner(epicPath, clearKeys(keys))
}

func clearKeys(keys []string) func(mapping *yaml.Node) (bool, error) {
	return func(mapping *yaml.Node) (bool, error) {
		changed := false
		for _, key := range keys {
			if i := MappingKeyIndex(mapping, key); i >= 0 {
				mapping.Content = append(mapping.Content[:i], mapping.Content[i+2:]...)
				changed = true
			}
		}
		return changed, nil
	}
}

func stampEpicFields(edit epicFrontmatterEditor, epicPath string, fields map[string]any, overwrite bool) error {
	return edit(epicPath, func(mapping *yaml.Node) (bool, error) {
		changed := false
		for key, value := range fields {
			idx := MappingKeyIndex(mapping, key)
			if idx >= 0 && !overwrite {
				continue
			}
			var val yaml.Node
			if err := val.Encode(value); err != nil {
				return false, fmt.Errorf("encoding %s: %w", key, err)
			}
			if idx >= 0 {
				mapping.Content[idx+1] = &val
			} else {
				mapping.Content = append(mapping.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: key}, &val)
			}
			changed = true
		}
		return changed, nil
	})
}

// epicFrontmatterEditor is editEpicFrontmatter or its Inner variant.
type epicFrontmatterEditor func(epicPath string, edit func(mapping *yaml.Node) (bool, error)) error

// editEpicFrontmatter is editEpicFrontmatterInner under the project's shared
// migration lock. Every public epic stamp goes through it.
func editEpicFrontmatter(epicPath string, edit func(mapping *yaml.Node) (bool, error)) error {
	unlock, err := projectlock.Shared(epicPath)
	if err != nil {
		return err
	}
	defer unlock()
	return EditEpicFrontmatterInner(epicPath, edit)
}

// EditEpicFrontmatterInner runs edit on the epic's ticket.md frontmatter mapping
// under the ticket lock, and writes the file back only when edit reports a
// change. Migration steps call it directly: they hold the migration lock.
func EditEpicFrontmatterInner(epicPath string, edit func(mapping *yaml.Node) (bool, error)) error {
	ticketPath := filepath.Join(epicPath, "ticket.md")
	if _, err := os.Stat(ticketPath); err != nil {
		return fmt.Errorf("epic %s has no ticket.md: %w", epicPath, err)
	}
	unlock, err := schema.LockTicket(ticketPath)
	if err != nil {
		return err
	}
	defer unlock()
	raw, err := os.ReadFile(ticketPath)
	if err != nil {
		return err
	}
	fm, body, ok := schema.SplitFrontmatter(string(raw))
	if !ok {
		return fmt.Errorf("%s: no frontmatter to stamp into", ticketPath)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(fm), &doc); err != nil {
		return fmt.Errorf("parsing %s: %w", ticketPath, err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return fmt.Errorf("%s: frontmatter is not a mapping", ticketPath)
	}
	mapping := doc.Content[0]
	changed, err := edit(mapping)
	if err != nil {
		return err
	}
	if !changed {
		return nil
	}
	out, err := yaml.Marshal(mapping)
	if err != nil {
		return fmt.Errorf("marshaling %s: %w", ticketPath, err)
	}
	return fsutil.WriteFileAtomic(ticketPath, []byte("---\n"+string(out)+"---\n"+body))
}

// MappingKeyIndex returns the index of key in mapping.Content, or -1 when absent.
// The value node sits at the returned index + 1.
func MappingKeyIndex(mapping *yaml.Node, key string) int {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			return i
		}
	}
	return -1
}

// stampEpicTiming reads scratchDir/epicName's ticket.md timing, hands it to
// mutate, and writes it back only when mutate reports a change — the shared
// idempotency check both StampEpicStarted and StampEpicCompleted rely on.
func stampEpicTiming(scratchDir, epicName string, mutate func(*EpicTiming) bool) error {
	epicPath := filepath.Join(scratchDir, epicName)
	ticketPath := filepath.Join(epicPath, "ticket.md")
	if _, err := os.Stat(ticketPath); err != nil {
		return fmt.Errorf("epic %s has no ticket.md: %w", epicPath, err)
	}
	unlockProject, err := projectlock.Shared(epicPath)
	if err != nil {
		return err
	}
	defer unlockProject()
	// The lock spans the read inside stampTicketMDTiming too, or a
	// concurrent `set`/`section` write between read and write is lost.
	unlock, err := schema.LockTicket(ticketPath)
	if err != nil {
		return err
	}
	defer unlock()
	raw, err := os.ReadFile(ticketPath)
	if err != nil {
		return err
	}
	return stampTicketMDTiming(ticketPath, string(raw), mutate)
}

// stampTicketMDTiming applies mutate to the timing fields of ticket.md's
// frontmatter. It edits the YAML node tree rather than re-marshaling a struct,
// so the epic's other frontmatter keys and its body survive untouched.
func stampTicketMDTiming(path, raw string, mutate func(*EpicTiming) bool) error {
	fm, body, ok := schema.SplitFrontmatter(raw)
	if !ok {
		return fmt.Errorf("%s: no frontmatter to stamp timing into", path)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(fm), &doc); err != nil {
		return fmt.Errorf("parsing %s: %w", path, err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return fmt.Errorf("%s: frontmatter is not a mapping", path)
	}
	var wire EpicTiming
	if err := doc.Content[0].Decode(&wire); err != nil {
		return fmt.Errorf("parsing %s: %w", path, err)
	}
	before := wire
	if !mutate(&wire) {
		return nil
	}
	if wire.StartedAt != before.StartedAt {
		setMappingTime(doc.Content[0], "started_at", *wire.StartedAt)
	}
	if wire.CompletedAt != before.CompletedAt {
		setMappingTime(doc.Content[0], "completed_at", *wire.CompletedAt)
	}
	out, err := yaml.Marshal(doc.Content[0])
	if err != nil {
		return fmt.Errorf("marshaling %s: %w", path, err)
	}
	return fsutil.WriteFileAtomic(path, []byte("---\n"+string(out)+"---\n"+body))
}

// setMappingTime sets key to t in mapping, appending the key when absent.
func setMappingTime(mapping *yaml.Node, key string, t time.Time) {
	var val yaml.Node
	_ = val.Encode(t)
	if i := MappingKeyIndex(mapping, key); i >= 0 {
		mapping.Content[i+1] = &val
		return
	}
	mapping.Content = append(mapping.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: key}, &val)
}
