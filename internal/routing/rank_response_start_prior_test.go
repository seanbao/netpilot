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

func TestShortExchangeComparisonNeedsIndependentMeasurementsOnTwoPaths(t *testing.T) {
	paths := []BoundPathRef{{Type: "node", Name: "early-hello", GraphGeneration: 1}, {Type: "node", Name: "early-body", GraphGeneration: 1}, {Type: "node", Name: "unknown", GraphGeneration: 1}}
	health := map[pathIdentity]PathHealth{}
	put := func(i int, raw, exchange, count uint32) {
		health[pathIdentityOf(paths[i])] = PathHealth{State: PathHealthHealthy, EvidenceCount: 3, ResponseStartWaitingP50MS: raw, ResponseStartSampleCount: 3, ShortExchangeWaitingP50MS: exchange, ShortExchangeSampleCount: count}
	}
	put(0, 8, 176, 3)
	put(1, 78, 92, 2)
	f := normalizeRankFeaturesWithHealth(paths, health, false)
	if f[0].connectLatency <= f[1].connectLatency {
		t.Fatal("two later samples displaced the earlier comparable phase", f)
	}
	put(1, 78, 92, 3)
	f = normalizeRankFeaturesWithHealth(paths, health, false)
	if f[1].connectLatency <= f[0].connectLatency || f[2].connectLatency >= f[1].connectLatency {
		t.Fatal("three independent exchanges on both did not favor the faster later exchange", f)
	}
}

// All candidates receive the same score inputs except the measured phase.
// The later phase is a waiting time, not a source of bandwidth or health.
func TestInitialBlockWaitRequiresComparableCoverage(t *testing.T) {
	paths := []BoundPathRef{{Type: "node", Name: "early-reply", GraphGeneration: 1}, {Type: "node", Name: "early-data", GraphGeneration: 1}, {Type: "node", Name: "unmeasured", GraphGeneration: 1}}
	a := PathHealth{State: PathHealthHealthy, EvidenceCount: 3, ResponseStartWaitingP50MS: 30, ResponseStartSampleCount: 3, Initial64KiBWaitingP50MS: 470, Initial64KiBSampleCount: 3}
	b := a
	b.ResponseStartWaitingP50MS, b.Initial64KiBWaitingP50MS = 150, 180
	paired := func(x, y PathHealth) []normalizedFeatures {
		return normalizeRankFeaturesWithHealth(paths, map[pathIdentity]PathHealth{pathIdentityOf(paths[0]): x, pathIdentityOf(paths[1]): y}, false)
	}
	winner := paired(a, b)
	if winner[1].connectLatency <= winner[0].connectLatency || winner[1].connectLatency <= winner[2].connectLatency || winner[0].throughput != winner[1].throughput {
		t.Fatal("later data did not resolve the latency reversal", winner)
	}
	rank := ScopedNativeRankResult{OrderedCandidateIdentities: []string{"B", "A", "C"}}
	hedgeBlocked := func(other PathHealth) bool {
		return rank.InitialTLSRaceHasMeasuredLead([]ScopedNativeRankHealth{{Identity: "B", Health: b}, {Identity: "A", Health: other}})
	}
	if !hedgeBlocked(a) {
		t.Fatal("handshake would reverse comparable downstream evidence")
	}
	for _, name := range []string{"few", "minority", "weak", "mixed-phase"} {
		t.Run(name, func(t *testing.T) {
			other := a
			switch name {
			case "few":
				other.Initial64KiBSampleCount = 2
			case "minority":
				other.ResponseStartSampleCount = 7
			case "weak":
				other.EvidenceCount = 2
			case "mixed-phase":
				other.Initial64KiBSampleCount, other.Initial64KiBWaitingP50MS = 0, 0
				other.ShortExchangeSampleCount, other.ShortExchangeWaitingP50MS = 3, 410
			}
			noData := other
			noData.Initial64KiBSampleCount, noData.Initial64KiBWaitingP50MS = 0, 0
			f, g := paired(other, b), paired(noData, b)
			if f[0] != g[0] || f[1] != g[1] || hedgeBlocked(other) {
				t.Fatal("unpaired data changed rank or blocked a comparison", f, g)
			}
		})
	}
	// A third path with only first-byte timing keeps its own location.
	c := a
	c.Initial64KiBWaitingP50MS, c.Initial64KiBSampleCount = 0, 0
	c.ResponseStartWaitingP50MS = 85
	m := map[pathIdentity]PathHealth{pathIdentityOf(paths[0]): a, pathIdentityOf(paths[1]): b, pathIdentityOf(paths[2]): c}
	f := normalizeRankFeaturesWithHealth(paths, m, false)
	noB := b
	noB.Initial64KiBWaitingP50MS, noB.Initial64KiBSampleCount = 0, 0
	m[pathIdentityOf(paths[1])] = noB
	g := normalizeRankFeaturesWithHealth(paths, m, false)
	if f[2] != g[2] || f[1].connectLatency <= f[0].connectLatency {
		t.Fatal("partial coverage changed an unrelated candidate", f, g)
	}
}

func TestLatencyGapIsIndependentOfSlowerBackups(t *testing.T) {
	for _, best := range []uint64{1, 35, 155, 1000, 30000} {
		last := uint16(PolicyWeightScale)
		for wait := best; wait <= 120000; wait++ {
			a := normalizedResponseSpeed(wait, best, wait, true)
			b := normalizedResponseSpeed(wait, best, 120000, true)
			if a != b || a > last || wait == best && a != PolicyWeightScale {
				t.Fatal("changed gap", best, wait, a, b, last)
			}
			last = a
		}
	}
	if normalizedResponseSpeed(0, 0, 0, false) != 5000 || normalizedResponseSpeed(250, 200, 250, true) != 5000 {
		t.Fatal("neutral score or characteristic scale changed")
	}
}

func TestResponsePayloadRequiresSameBoundaryOnBothPaths(t *testing.T) {
	paths := []BoundPathRef{{Type: "node", Name: "quick-first-block", GraphGeneration: 1}, {Type: "node", Name: "quick-body", GraphGeneration: 1}}
	a := PathHealth{State: PathHealthHealthy, EvidenceCount: 4, ResponseStartWaitingP50MS: 18, ResponseStartSampleCount: 4, Initial64KiBWaitingP50MS: 128, Initial64KiBSampleCount: 4, Initial512KiBWaitingP50MS: 983, Initial512KiBSampleCount: 4}
	b := a
	b.ResponseStartWaitingP50MS, b.Initial64KiBWaitingP50MS, b.Initial512KiBWaitingP50MS = 179, 237, 315
	result := ScopedNativeRankResult{OrderedCandidateIdentities: []string{"B", "A"}}
	for _, tt := range []string{"both", "first-only", "few", "minority", "unhealthy"} {
		t.Run(tt, func(t *testing.T) {
			other := b
			switch tt {
			case "first-only":
				other.Initial512KiBSampleCount, other.Initial512KiBWaitingP50MS = 0, 0
			case "few":
				other.Initial512KiBSampleCount = 2
			case "minority":
				other.ResponseStartSampleCount, other.Initial64KiBSampleCount = 10, 8
			case "unhealthy":
				other.State = PathHealthDegraded
			}
			rows := []ScopedNativeRankHealth{{Identity: "A", Health: a}, {Identity: "B", Health: other}}
			features := normalizeRankFeaturesWithHealth(paths, map[pathIdentity]PathHealth{pathIdentityOf(paths[0]): a, pathIdentityOf(paths[1]): other}, false)
			want := tt == "both"
			if result.InitialTLSRaceHasMeasuredLead(rows) != want || (features[1].connectLatency > features[0].connectLatency) != want || features[0].throughput != features[1].throughput {
				t.Fatal("download wait was mixed with another phase or became throughput", features)
			}
		})
	}
}
