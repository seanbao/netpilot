package routing

import "testing"

func TestScopedTransferSuccessorAvailability(t *testing.T) {
	const now = int64(100)
	healthy := PathHealth{State: PathHealthHealthy, EvidenceCount: 3, AvailabilityConfidenceBPS: 9800}
	for _, tc := range []struct {
		name                          string
		fallback, baseline, candidate PathHealth
		want                          bool
	}{
		{"eligible", healthy, healthy, healthy, true},
		{"unmeasured", healthy, healthy, PathHealth{}, true},
		{"failed ordinary winner", PathHealth{ConsecutiveFailures: 1}, healthy, healthy, false},
		{"cooling measured baseline", healthy, PathHealth{CircuitOpenUntilUnixMS: 101}, healthy, false},
		{"challenger failed", healthy, healthy, PathHealth{State: PathHealthUnhealthy, EvidenceCount: 3}, false},
		{"challenger quarantined", healthy, healthy, PathHealth{State: PathHealthQuarantined}, false},
		{"candidate below minimum", healthy, healthy, PathHealth{State: PathHealthHealthy, EvidenceCount: 3, AvailabilityConfidenceBPS: 6500}, false},
		{"challenger less available", healthy, healthy, PathHealth{State: PathHealthHealthy, EvidenceCount: 3, AvailabilityConfidenceBPS: 9100}, false},
		{"baseline less available", healthy, PathHealth{State: PathHealthHealthy, EvidenceCount: 3, AvailabilityConfidenceBPS: 9100}, healthy, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := TransferSuccessorAvailabilityAllows(tc.fallback, tc.baseline, tc.candidate, 7000, now); got != tc.want {
				t.Errorf("availability allowed %t, want %t", got, tc.want)
			}
		})
	}
}
