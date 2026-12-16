// Package epicslice is the wire types of a Design's Slice list and of the Retros
// shown beside it.
package epicslice

// RetroState is what became of an epic's Retro.
type RetroState string

const (
	RetroStateQueued   RetroState = "queued"
	RetroStateRunning  RetroState = "running"
	RetroStateNeedsYou RetroState = "needs-you"
	RetroStateDone     RetroState = "done"
	RetroStateSkipped  RetroState = "skipped"
)

// Retro is an epic's Retro. A skipped one has no Address.
type Retro struct {
	State   RetroState `json:"state"`
	Address string     `json:"address,omitempty"`
}

// SliceState is the one word for where a Slice is.
type SliceState string

const (
	SliceStateMerged   SliceState = "merged"
	SliceStateNeedsYou SliceState = "needs-you"
	SliceStateRunning  SliceState = "running"
	SliceStatePROpen   SliceState = "pr-open"
	SliceStateQueued   SliceState = "queued"
	SliceStateWaiting  SliceState = "waiting"
)

// EpicSlice is one Slice a Design lists. Exists is false only for a listed epic
// missing from the store. Archived is set on an archived Design's detail, which
// reads archived epics only and sends no State or Queued. Needs are the addresses
// of the Slices this one depends on. Retro is the Slice's own Retro, absent when
// it has none. Arrows says the row has move buttons; UpLive and DownLive say
// which of them the page offers. A live button can still be refused by the
// server, which gives the reason.
type EpicSlice struct {
	Address  string     `json:"address"`
	Exists   bool       `json:"exists"`
	Archived bool       `json:"archived"`
	Title    string     `json:"title,omitempty"`
	Needs    []string   `json:"needs,omitempty"`
	State    SliceState `json:"state,omitempty"`
	Done     int        `json:"done,omitempty"`
	Total    int        `json:"total,omitempty"`
	Queued   bool       `json:"queued,omitempty"`
	Retro    *Retro     `json:"retro,omitempty"`
	Arrows   bool       `json:"arrows,omitempty"`
	UpLive   bool       `json:"up_live,omitempty"`
	DownLive bool       `json:"down_live,omitempty"`
}

// SliceRef points at a neighbouring Slice.
type SliceRef struct {
	Address  string `json:"address"`
	Archived bool   `json:"archived"`
}

// SlicePlace is where a Slice sits in its Design's list. A neighbour missing from
// the store is absent.
type SlicePlace struct {
	Number int       `json:"number"`
	Of     int       `json:"of"`
	Prev   *SliceRef `json:"prev,omitempty"`
	Next   *SliceRef `json:"next,omitempty"`
	// QueueAfter is the address of the Slice to queue first, set only on a
	// Slice that is queueable and that the queue refuses for its order.
	QueueAfter string `json:"queue_after,omitempty"`
	// RemoveAfter is the address of the last queued later Slice, set only on a
	// queued Slice that the queue refuses to remove before that one.
	RemoveAfter string `json:"remove_after,omitempty"`
}

// SliceMembership is what an epic's detail says about the Design it is a Slice of.
type SliceMembership struct {
	// SliceOf is the Design's address, on a Slice epic only.
	SliceOf string `json:"slice_of,omitempty"`
	// SlicePlace is sent when the Design lists 2 or more Slices.
	SlicePlace *SlicePlace `json:"slice_place,omitempty"`
}
