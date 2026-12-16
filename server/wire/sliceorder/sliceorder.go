// Package sliceorder holds the reasons the queue gives for refusing a Slice out
// of order.
package sliceorder

const (
	// ReasonSliceOrder refuses queueing a Slice before the one ahead of it.
	ReasonSliceOrder = "slice-order"
	// ReasonSliceQueuedLater refuses removing a Slice while a later one is queued.
	ReasonSliceQueuedLater = "slice-queued-later"
)
