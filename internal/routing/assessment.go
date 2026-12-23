package routing

// This projection belongs to one Rank call. No stored policy, availability,
// user preference or metered cost is changed by observations. The latency
// feature already represents the deepest *comparable* waiting milestone.
type deliveryAssessment struct {
	phase        deliveryPhase
	measured     bool
	burst        bool
	partialBurst bool
}

func (d deliveryAssessment) weights(w PolicyWeights) PolicyWeights {
	if w != tuningForStrategy("balanced").weights {
		return w
	}
	switch {
	case d.burst || d.measured && d.phase == shortExchange:
		// For small interactive exchanges, a throughput record from an older
		// transfer should have less influence than the comparable response.
		move := w.Throughput / 2
		w.ConnectLatency += move
		w.Throughput -= move
	case d.measured && d.phase == initialPayload:
		// Repeated delivered segments have both startup and sustained costs.
		// Keep the priority of latency but reserve more weight for steady flow.
		move := w.ConnectLatency / 4
		w.ConnectLatency -= move
		w.Throughput += move / 2
		w.Stability += move - move/2
	}
	return w
}
