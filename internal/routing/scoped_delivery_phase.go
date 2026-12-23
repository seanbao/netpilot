package routing

import "slices"

// PreferRecentDelivery scopes one decision to the latest comparable
// milestone. It can remove competing evidence from a detached projection
// but never change any count, fill a missing duration or boost a score.
// Both phases must already have qualified on every measured path.
func (in *ScopedNativeRankInput) PreferRecentDelivery(payload bool) bool {
	var c responseCoverage
	for _, row := range in.Health {
		c.observe(row.Health)
	}
	if c.starts < 2 || c.exchanges != c.starts || c.payloads != c.starts {
		return false
	}
	chosen, _ := c.phase()
	if payload == (chosen == initialPayload) {
		return false
	}
	rows := slices.Clone(in.Health)
	for i := range rows {
		h := &rows[i].Health
		if payload {
			h.ShortExchangeWaitingP50MS, h.ShortExchangeSampleCount = 0, 0
		} else {
			h.Initial64KiBWaitingP50MS, h.Initial64KiBSampleCount = 0, 0
			h.Initial512KiBWaitingP50MS, h.Initial512KiBSampleCount = 0, 0
		}
	}
	in.Health = rows
	return true
}
