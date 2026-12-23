package appservice

import "github.com/seanbao/netpilot/internal/routing"

// ExpiringLearningPrefix includes all earlier receipts needed by a due
// receipt. Bits index the current pending slice, never the original batch.
func ExpiringLearningPrefix(rows []RuntimeEnhancementTargetOutcomeWitness, due uint64) uint64 {
	if due == 0 || due>>len(rows) != 0 {
		return 0
	}
	return learningRetryPrefix(rows, due, false)
}

// IndependentLearningPrefix identifies receipts that may overtake a blocked
// head without overtaking any of their own causal predecessors.
func IndependentLearningPrefix(rows []RuntimeEnhancementTargetOutcomeWitness) uint64 {
	return learningRetryPrefix(rows, 1, true)
}

// Both moves preserve the order of each side of a partition. To advance
// a receipt, walk back through its predecessors. To delay it, walk forward
// through its successors. A newly linked row may carry a different target,
// attempt or flow into the rest of the walk. Missing facts prevent reordering.
// These keys are temporary scheduling hints and cannot authorize ingestion.
func learningRetryPrefix(rows []RuntimeEnhancementTargetOutcomeWitness, selected uint64, deferHead bool) uint64 {
	if len(rows) < 2 || len(rows) > 64 {
		return 0
	}
	type key struct {
		target  routing.TargetIdentity
		flow    *RuntimeEnhancementTargetFlow
		attempt string
	}
	var linked [64]key
	n := 0
	for step := range rows {
		i := step
		if !deferHead {
			i = len(rows) - 1 - step
		}
		if rows[i] == nil {
			return 0
		}
		f := rows[i].Facts()
		k := key{f.Query.Target.Identity, f.Flow, f.AttemptID}
		if k.target.Value == "" {
			return 0
		}
		bit := uint64(1) << i
		if selected&bit == 0 {
			for _, other := range linked[:n] {
				if k.target == other.target || k.flow != nil && k.flow == other.flow || k.attempt != "" && k.attempt == other.attempt {
					selected |= bit
					break
				}
			}
		}
		if selected&bit != 0 {
			linked[n] = k
			n++
		}
	}
	if deferHead {
		return (uint64(1)<<len(rows) - 1) &^ selected
	}
	return selected
}
