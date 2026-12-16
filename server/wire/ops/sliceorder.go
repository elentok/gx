package ops

// Refusal reasons of POST /v1/epics/slices-order. The answer is a
// wire.QueueResult.
const (
	// ReasonSliceReorderDesign: this Design cannot be reordered.
	ReasonSliceReorderDesign = "slice-reorder-design"
	// ReasonSliceReorderSet: the order is the wrong set of Slices.
	ReasonSliceReorderSet = "slice-reorder-set"
	// ReasonSliceReorderPlace: a Slice keeps its place; the message names it.
	ReasonSliceReorderPlace = "slice-reorder-place"
	// ReasonSliceReorderNeeds: a Slice would come before one it needs.
	ReasonSliceReorderNeeds = "slice-reorder-needs"
	// ReasonSliceReorderQueue: a queued Slice would follow one that is not
	// queued, merged or finished.
	ReasonSliceReorderQueue = "slice-reorder-queue"
	// ReasonSliceReorderBase: a ticket's base: would name a ticket of a later Slice.
	ReasonSliceReorderBase = "slice-reorder-base"
)

// SliceOrderRequest is the body of POST /v1/epics/slices-order. Design is the
// Design's address ("project:epic"). Epics is the full new order of its Slice
// epics, as bare names.
type SliceOrderRequest struct {
	Design string   `json:"design"`
	Epics  []string `json:"epics"`
}
