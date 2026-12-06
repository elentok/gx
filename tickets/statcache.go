package tickets

import "github.com/elentok/gx/tickets/statcache"

// StatCache lives in its own package to keep this one under its size limit.
type StatCache[T any] = statcache.StatCache[T]

// NewStatCache builds an empty cache.
func NewStatCache[T any](clone func(T) T) *StatCache[T] { return statcache.New(clone) }
