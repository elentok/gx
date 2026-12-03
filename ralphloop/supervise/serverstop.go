package supervise

import "errors"

// ErrServerStopping ends a wait that the server's stop cut short. Settling such
// a run writes nothing and keeps it tracked, for the next server to reattach.
var ErrServerStopping = errors.New("server stopping")

// ErrRunStopped ends a wait of a run gx is stopping. The stop pauses the run, so
// no agent starts.
var ErrRunStopped = errors.New("gx is stopping the run")
