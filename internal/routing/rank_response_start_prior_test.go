package routing

import "testing"

func TestResponseStartPriorComparisonNeverMixesPhasesOrTreatsUnknownAsZero(t *testing.T) {
	paths := []BoundPathRef{{Type: "node", Name: "one", GraphGeneration: 1}, {Type: "node", Name: "two", GraphGeneration: 1}, {Type: "node", Name: "three", GraphGeneration: 1}}
	health := map[pathIdentity]PathHealth{}
	for _, path := range paths {
		health[pathIdentityOf(path)] = PathHealth{State: PathHealthHealthy, EvidenceCount: 3}
	}
	first := health[pathIdentityOf(paths[0])]
	first.ResponseStartWaitingP50MS, first.ResponseStartSampleCount = 42, 3
	health[pathIdentityOf(paths[0])] = first
	second := health[pathIdentityOf(paths[1])]
	second.ConnectLatencyP50MS = 1 // Different phase must remain incomparable.
	health[pathIdentityOf(paths[1])] = second
	features := normalizeRankFeaturesWithHealth(paths, health, false)
	if features[1].connectLatency != features[2].connectLatency {
		t.Fatal("target connect/unknown zero entered the full response-start phase")
	}
	second.ResponseStartWaitingP50MS, second.ResponseStartSampleCount = 160, 3
	health[pathIdentityOf(paths[1])] = second
	features = normalizeRankFeaturesWithHealth(paths, health, false)
	if features[0].connectLatency <= features[1].connectLatency || features[2].connectLatency >= features[0].connectLatency {
		t.Fatal("same measured response phase did not outrank slower/unknown priors", features)
	}
}
