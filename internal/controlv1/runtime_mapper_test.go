package controlv1

import (
	"testing"

	"github.com/seanbao/netpilot/internal/model"
)

const mapperMaxUint32 = uint64(1<<32 - 1)

func TestNonnegativeUint32HonorsBoundsOnEveryHostWidth(t *testing.T) {
	maximumValid := maximumRepresentableUint32Input()
	tests := []struct {
		name  string
		input int
		want  uint32
	}{
		{name: "zero", input: 0, want: 0},
		{name: "maximum representable valid input", input: maximumValid, want: uint32(maximumValid)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := nonnegativeUint32(test.input, "count")
			if err != nil {
				t.Fatalf("nonnegativeUint32(%d): %v", test.input, err)
			}
			if got != test.want {
				t.Fatalf("nonnegativeUint32(%d) = %d, want %d", test.input, got, test.want)
			}
		})
	}

	if _, err := nonnegativeUint32(-1, "count"); err == nil {
		t.Fatal("nonnegativeUint32(-1) unexpectedly succeeded")
	}
	if overflow, ok := uint32OverflowInput(); ok {
		if _, err := nonnegativeUint32(overflow, "count"); err == nil {
			t.Fatalf("nonnegativeUint32(%d) unexpectedly accepted a uint32 overflow", overflow)
		}
	}
}

func TestRuntimeMapperUint32FieldsHonorPortableUpperBound(t *testing.T) {
	maximumValid := maximumRepresentableUint32Input()
	want := uint32(maximumValid)

	policy := validRuntimePolicyForMapperTest()
	policy.SuspectThreshold = maximumValid
	policy.ProbeTimeoutMS = maximumValid
	mappedPolicy, err := runtimePolicyMessage(policy, policy.ProfileID)
	if err != nil {
		t.Fatalf("map maximum valid runtime policy: %v", err)
	}
	if mappedPolicy.GetSuspectThreshold() != want || mappedPolicy.GetProbeTimeoutMs() != want {
		t.Fatalf(
			"mapped runtime policy bounds = (%d, %d), want (%d, %d)",
			mappedPolicy.GetSuspectThreshold(),
			mappedPolicy.GetProbeTimeoutMs(),
			want,
			want,
		)
	}

	cache := validDecisionCacheForMapperTest()
	cache.SampleCount = maximumValid
	mappedCache, err := decisionCacheMessage(cache, cache.ProfileID)
	if err != nil {
		t.Fatalf("map maximum valid decision cache: %v", err)
	}
	if mappedCache.GetSampleCount() != want {
		t.Fatalf("mapped sample_count = %d, want %d", mappedCache.GetSampleCount(), want)
	}

	config := validRuntimeConfigForMapperTest()
	config.ObservationTotal = maximumValid
	config.MetricSampleTotal = maximumValid
	mappedConfig, err := runtimeConfigResponse(&config)
	if err != nil {
		t.Fatalf("map maximum valid runtime totals: %v", err)
	}
	if mappedConfig.GetObservationTotal() != want || mappedConfig.GetMetricSampleTotal() != want {
		t.Fatalf(
			"mapped runtime totals = (%d, %d), want (%d, %d)",
			mappedConfig.GetObservationTotal(),
			mappedConfig.GetMetricSampleTotal(),
			want,
			want,
		)
	}

	overflow, ok := uint32OverflowInput()
	if !ok {
		return
	}
	for _, mutate := range []struct {
		name string
		set  func(*model.RuntimePolicy)
	}{
		{name: "suspect threshold", set: func(value *model.RuntimePolicy) { value.SuspectThreshold = overflow }},
		{name: "probe timeout", set: func(value *model.RuntimePolicy) { value.ProbeTimeoutMS = overflow }},
	} {
		t.Run(mutate.name+" overflow", func(t *testing.T) {
			value := validRuntimePolicyForMapperTest()
			mutate.set(&value)
			if _, err := runtimePolicyMessage(value, value.ProfileID); err == nil {
				t.Fatalf("runtimePolicyMessage unexpectedly accepted %s=%d", mutate.name, overflow)
			}
		})
	}

	t.Run("sample count overflow", func(t *testing.T) {
		value := validDecisionCacheForMapperTest()
		value.SampleCount = overflow
		if _, err := decisionCacheMessage(value, value.ProfileID); err == nil {
			t.Fatalf("decisionCacheMessage unexpectedly accepted sample_count=%d", overflow)
		}
	})

	for _, mutate := range []struct {
		name string
		set  func(*model.RuntimeConfig)
	}{
		{name: "observation total", set: func(value *model.RuntimeConfig) { value.ObservationTotal = overflow }},
		{name: "metric sample total", set: func(value *model.RuntimeConfig) { value.MetricSampleTotal = overflow }},
	} {
		t.Run(mutate.name+" overflow", func(t *testing.T) {
			value := validRuntimeConfigForMapperTest()
			mutate.set(&value)
			if _, err := runtimeConfigResponse(&value); err == nil {
				t.Fatalf("runtimeConfigResponse unexpectedly accepted %s=%d", mutate.name, overflow)
			}
		})
	}
}

func maximumRepresentableUint32Input() int {
	maximumInt := int(^uint(0) >> 1)
	if uint64(maximumInt) <= mapperMaxUint32 {
		return maximumInt
	}
	maximumUint32 := mapperMaxUint32
	return int(maximumUint32)
}

func uint32OverflowInput() (int, bool) {
	maximumInt := int(^uint(0) >> 1)
	if uint64(maximumInt) <= mapperMaxUint32 {
		return 0, false
	}
	overflow := mapperMaxUint32 + 1
	return int(overflow), true
}

func validRuntimePolicyForMapperTest() model.RuntimePolicy {
	return model.RuntimePolicy{
		ProfileID:        "profile-1",
		CandidatePaths:   []model.PathRef{{Type: "direct"}},
		Strategy:         "balanced",
		LogLevel:         "info",
		CacheTTLSeconds:  60,
		SuspectThreshold: 1,
		ProbeTimeoutMS:   1,
		ProbeExpected:    "auto",
		BandwidthBytes:   1,
	}
}

func validDecisionCacheForMapperTest() model.DecisionCache {
	return model.DecisionCache{
		ID:           "cache-1",
		ProfileID:    "profile-1",
		MatchKind:    "DOMAIN",
		MatchValue:   "example.com",
		SelectedPath: model.PathRef{Type: "direct"},
		Strategy:     "balanced",
		Confidence:   1,
		SuccessRate:  1,
		SampleCount:  1,
	}
}

func validRuntimeConfigForMapperTest() model.RuntimeConfig {
	policy := validRuntimePolicyForMapperTest()
	return model.RuntimeConfig{
		ProfileID: "profile-1",
		StateVersion: model.StateVersion{
			Lineage:    "s1:11111111111111111111111111111111",
			Generation: 1,
		},
		RuntimePolicy:  policy,
		AvailablePaths: []model.PathRef{{Type: "direct"}},
	}
}
