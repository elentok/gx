package spendlimit

import wire "github.com/elentok/gx/server/wire/spendlimit"

// MoreRoom reports whether a reading shows more room than the numbers a hold
// began with. start is nil for a hold that began with no stored limit, which a
// reading never releases. now is nil when the reading removed the limit.
// A reading with the same numbers shows no more room, so a gateway that refuses
// just below its limit causes no refuse-and-release loop.
func MoreRoom(start, now *wire.SpendLimit) bool {
	if start == nil {
		return false
	}
	if now == nil {
		return true
	}
	if now.Reached {
		return false
	}
	return now.Limit > start.Limit || now.PeriodKey > start.PeriodKey || now.Used < start.Used
}
