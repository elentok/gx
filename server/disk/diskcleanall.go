package disk

import (
	"context"
	"fmt"
	"io"
	"slices"
)

// CleanAll is the Cleanup Schedule action: the "Clean now" path for every
// watched disk, one after another, even when a disk is not low. It writes one
// line per disk to w and reports whether any command failed. onWait, when set,
// gets when each Check lock wait starts and ends. ctx ends the run between disks.
func (s *Disk) CleanAll(ctx context.Context, w io.Writer, onWait func(waiting bool)) (failed bool) {
	if onWait == nil {
		onWait = noWait
	}
	d := &s.disks
	d.mu.Lock()
	ids := make([]string, 0, len(d.disks))
	for id := range d.disks {
		ids = append(ids, id)
	}
	d.mu.Unlock()
	slices.Sort(ids)
	for _, id := range ids {
		if ctx.Err() != nil {
			fmt.Fprintln(w, "stopped: run time limit passed")
			return true
		}
		name := s.diskName(id)
		res := s.cleanDisk(ctx, id, onWait)
		switch {
		case res.Refused:
			fmt.Fprintf(w, "%s: skipped, %s\n", name, res.Message)
		case res.NoCleanupCommand:
			fmt.Fprintf(w, "%s: skipped, no cleanup command\n", name)
		case res.Failure != "":
			failed = true
			fmt.Fprintf(w, "%s: failed, command %q; freed %d bytes, %d bytes free now\n", name, res.Failure, res.FreedBytes, res.FreeBytes)
		default:
			fmt.Fprintf(w, "%s: freed %d bytes, %d bytes free now\n", name, res.FreedBytes, res.FreeBytes)
		}
	}
	return failed
}

func (s *Disk) diskName(id string) string {
	d := &s.disks
	d.mu.Lock()
	defer d.mu.Unlock()
	if st := d.disks[id]; st != nil && st.reading.Name != "" {
		return st.reading.Name
	}
	return id
}
