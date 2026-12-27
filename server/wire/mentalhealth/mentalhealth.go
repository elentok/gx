// Package mentalhealth is the wire shape of the stats Mental health section.
package mentalhealth

// StatsMentalHealth is the Mental health section. It is account-wide: the
// project filter does not change it. Every series has one entry per label in
// Days.
type StatsMentalHealth struct {
	// BreakStarts is Break starts minus dropped Breaks, on the day of the start.
	BreakStarts    []int `json:"break_starts"`
	BreakUnlocks   []int `json:"break_unlocks"`
	BedtimeUnlocks []int `json:"bedtime_unlocks"`
}
