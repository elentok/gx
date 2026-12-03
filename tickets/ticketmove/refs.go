package ticketmove

import (
	"bytes"
	"fmt"
	"os"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/projectlock"
	"github.com/elentok/gx/tickets/schema"
	"gopkg.in/yaml.v3"
)

// RewriteFrontmatterRefs returns raw with fn applied to every blocked_by entry
// and to base, and whether any value changed. Other keys, their order and the
// body are kept; raw is returned untouched when nothing changed.
func RewriteFrontmatterRefs(raw string, fn func(ref string) string) (string, bool, error) {
	fm, body, ok := schema.SplitFrontmatter(raw)
	if !ok {
		return raw, false, nil
	}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(fm), &doc); err != nil {
		return raw, false, err
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return raw, false, nil
	}
	mapping := doc.Content[0]
	changed := false
	apply := func(n *yaml.Node) {
		if n.Kind != yaml.ScalarNode {
			return
		}
		if next := fn(n.Value); next != n.Value {
			n.Value, changed = next, true
		}
	}
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		switch val := mapping.Content[i+1]; mapping.Content[i].Value {
		case "base":
			apply(val)
		case "blocked_by":
			for _, item := range val.Content {
				apply(item)
			}
		}
	}
	if !changed {
		return raw, false, nil
	}
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := enc.Encode(mapping); err != nil {
		return raw, false, err
	}
	return "---\n" + out.String() + "---\n" + body, true, nil
}

// RewriteRefsInFile applies RewriteFrontmatterRefs to the file at path, under
// the project's shared migration lock and its ticket lock, and reports whether
// it wrote. path is a ticket or an epic's ticket.md.
func RewriteRefsInFile(path string, fn func(ref string) string) (bool, error) {
	unlockProject, err := projectlock.Shared(path)
	if err != nil {
		return false, err
	}
	defer unlockProject()
	before, err := rewriteRefsInFileInner(path, fn)
	return before != nil, err
}

// rewriteRefsInFileInner is RewriteRefsInFile without the migration lock, for
// a caller that already holds it (ApplyMove). It returns the bytes the file had
// before, or nil when it did not write it.
func rewriteRefsInFileInner(path string, fn func(ref string) string) ([]byte, error) {
	unlock, err := schema.LockTicket(path)
	if err != nil {
		return nil, err
	}
	defer unlock()
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	next, changed, err := RewriteFrontmatterRefs(string(raw), fn)
	if err != nil {
		return nil, fmt.Errorf("rewriting refs in %s: %w", path, err)
	}
	if !changed {
		return nil, nil
	}
	if err := fsutil.WriteFileAtomic(path, []byte(next)); err != nil {
		return nil, err
	}
	return raw, nil
}

// restoreFile puts data back into path under its ticket lock.
func restoreFile(path string, data []byte) error {
	unlock, err := schema.LockTicket(path)
	if err != nil {
		return err
	}
	defer unlock()
	return fsutil.WriteFileAtomic(path, data)
}
