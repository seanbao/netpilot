package appservice

import "github.com/seanbao/netpilot/internal/routing"

// Relative evidence weight, not a probability. A full unit requires
// a fourfold and 350 ms separation. Slower or noisier comparisons carry
// proportionately less information. An old response cannot regain weight.
const evidenceUnit int64 = 1000

func freshnessWeight(now, end int64) int64 {
	if end <= 0 || end > now || now-end >= responseComparisonTTLMS {
		return 0
	}
	return evidenceUnit * (responseComparisonTTLMS - (now - end)) / responseComparisonTTLMS
}

func (d *firstDelivery) weight(now int64) int64 {
	if d == nil || d.until <= now || !d.materialLead() || d.upper > promptExchangeMS {
		return 0
	}
	gap := int64(d.lower) - int64(d.upper)
	full := int64(max(3*d.upper, interactionLeadMS))
	return min(gap, full) * freshnessWeight(now, d.started) / full
}

// Live price of one actual exit in the exact route, network and grant.
// Keep extremes for the conservative delivery interval. The available
// evidence decays independently, even if neither extreme has changed.
type deliveryProfile struct {
	trialRange
	weight int64
}

func (p *deliveryProfile) includeDelivery(s trialDelivery, now int64) {
	if s.first == 0 || s.whole < s.first || s.whole > 30000 {
		return
	}
	p.include(s.first, s.whole)
	p.weight += freshnessWeight(now, s.end)
}

// Price a complete exchange including one observed spread of uncertainty.
// Positive values favour an earlier alternative dial, negative values give
// the configured path a larger head start. Incomparable ranges are neutral.
// This cannot select a path, replace a grant or supply a health observation.
func (p deliveryProfile) advantageOver(other deliveryProfile) int64 {
	if min(p.count, other.count) < 2 || p.high < p.low || other.low == 0 {
		return 0
	}
	price := 2*p.high - p.low
	if !meaningfulReplyLead(price, other.low) {
		return 0
	}
	strength := min(evidenceUnit, min(p.weight, other.weight)/shortExplorationSamples)
	return strength * int64(other.low-price) / int64(other.low)
}

func (t *runtimeScopedSelectionTicket) openingProfiles(v *runtimeEnhancementTargetLearningView, a, b routing.ScopedNativeRankCandidate, now int64) (deliveryProfile, deliveryProfile) {
	scope := trialScopeFor(t.key, t.facts.Query)
	return v.deliveryProfile(trialPath{scope, a}, t.key.Target.Value, now, t.captures[a.Identity].metadata), v.deliveryProfile(trialPath{scope, b}, t.key.Target.Value, now, t.captures[b.Identity].metadata)
}

func (p deliveryProfile) dialTerms(alternative deliveryProfile) (int64, int) {
	const standard = int64(routing.OpeningHedgeDelayMS)
	score := alternative.advantageOver(p) - p.advantageOver(alternative)
	width := 2
	if score < -evidenceUnit/2 {
		width = 1
	}
	return standard - standard*score/(2*evidenceUnit), width
}
