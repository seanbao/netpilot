package appservice

import (
	"math"
	"reflect"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

func TestBuildRuntimeRoutePlanSnapshotUsesOriginalYAMLFinalAsAdaptiveFallback(t *testing.T) {
	direct := model.PathRef{Type: "direct"}
	proxy := model.PathRef{Type: "proxy_group", Name: "AUTO"}
	config := runtimePlanConfig(
		model.RuntimePolicy{
			Enabled:        true,
			CandidatePaths: []model.PathRef{direct, proxy},
			Strategy:       "latency_first",
		},
		nil,
		[]model.PathRef{direct, proxy},
	)
	config.Profile.ProxyGroups = []model.ProxyGroup{{Name: "AUTO"}}
	config.Profile.Rules = []model.RouteRule{
		{Raw: "DOMAIN,internal.example,DIRECT", Kind: "DOMAIN", Target: "internal.example", Policy: "DIRECT"},
		{Raw: "MATCH,AUTO", Kind: "MATCH", Policy: "AUTO"},
	}
	request := model.RuntimePathPlanRequest{
		RuntimeConfig: config,
		NetworkContext: &model.RuntimeNetworkContextObservation{
			AndroidNetworkGeneration: 7,
			Revision:                 3,
			Transport:                "wifi",
			IPv4Available:            true,
			DNSEpoch:                 3,
			RouteEpoch:               3,
		},
		NowUnixMS: 1_000_000,
	}
	result, err := BuildRuntimeRoutePlanSnapshot(request)
	if err != nil {
		t.Fatal(err)
	}
	entry := result.Snapshot.DefaultEntry
	if entry.Plan.MatchKey != (routing.RouteMatchKey{Kind: "MATCH"}) ||
		entry.Constraint.Class != routing.RuleConstraintFallback ||
		entry.Constraint.OriginalPath.Type != routing.PathTypeProxyGroup ||
		entry.Constraint.OriginalPath.Name != "AUTO" ||
		entry.Constraint.EnforcementMode != routing.RouteEnforcementEnforce ||
		entry.Plan.Primary.Type != routing.PathTypeDirect ||
		result.Snapshot.SourcePlanCount != 1 || result.Snapshot.DroppedPlanCount != 0 {
		t.Fatalf("default adaptive snapshot = %#v", result.Snapshot)
	}
	parsed, err := routing.ParseCanonicalRoutePlanSnapshot(result.CanonicalPayload)
	if err != nil || !reflect.DeepEqual(parsed, result.Snapshot) {
		t.Fatalf("canonical payload parsed=%#v err=%v", parsed, err)
	}
	if result.ProfileID != config.ProfileID || result.SourceStateVersion != config.StateVersion {
		t.Fatalf("result owner = %#v", result)
	}
}

func TestBuildRuntimeRoutePlanSnapshotUsesDirectForProvablyUnmatchedProfile(t *testing.T) {
	direct := model.PathRef{Type: "direct"}
	config := runtimePlanConfig(
		model.RuntimePolicy{Enabled: true, CandidatePaths: []model.PathRef{direct}},
		nil,
		[]model.PathRef{direct},
	)
	config.Profile.Rules = []model.RouteRule{{
		Raw: "DOMAIN,internal.example,DIRECT", Kind: "DOMAIN", Target: "internal.example", Policy: "DIRECT",
	}}
	result, err := BuildRuntimeRoutePlanSnapshot(model.RuntimePathPlanRequest{
		RuntimeConfig: config,
		NowUnixMS:     1_000_000,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Snapshot.DefaultEntry.Constraint.OriginalPath.Type != routing.PathTypeDirect {
		t.Fatalf("unmatched default = %#v", result.Snapshot.DefaultEntry.Constraint)
	}
}

func TestBuildRuntimeRoutePlanSnapshotIncludesFixedAndCandidateOverlayEntries(t *testing.T) {
	direct := model.PathRef{Type: "direct"}
	proxy := model.PathRef{Type: "proxy_group", Name: "AUTO"}
	config := runtimePlanConfig(
		model.RuntimePolicy{
			Enabled: true, CandidatePaths: []model.PathRef{direct, proxy}, Strategy: "balanced",
		},
		[]model.RuleOverlay{
			{
				ID: "fixed", Enabled: true, Kind: "DOMAIN", Value: "fixed.example.com",
				FixedPath: &direct,
			},
			{
				ID: "adaptive", Enabled: true, Kind: "DOMAIN-SUFFIX", Value: "example.com",
				CandidatePaths: []model.PathRef{proxy, direct}, Strategy: "latency_first",
			},
		},
		[]model.PathRef{direct, proxy},
	)
	config.Profile.ProxyGroups = []model.ProxyGroup{{Name: "AUTO"}}
	config.Profile.Rules = []model.RouteRule{{Raw: "MATCH,DIRECT", Kind: "MATCH", Policy: "DIRECT"}}
	result, err := BuildRuntimeRoutePlanSnapshot(model.RuntimePathPlanRequest{
		RuntimeConfig: config,
		NowUnixMS:     1_000_000,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Snapshot.SourcePlanCount != 3 || len(result.Snapshot.Entries) != 2 {
		t.Fatalf("overlay snapshot counts = %#v", result.Snapshot)
	}
	fixed := result.Snapshot.Entries[0]
	adaptive := result.Snapshot.Entries[1]
	if fixed.Plan.MatchKey.Kind != "DOMAIN" || fixed.Constraint.Class != routing.RuleConstraintFixed ||
		fixed.Plan.Primary.Type != routing.PathTypeDirect || fixed.Plan.Secondary != nil ||
		fixed.BuildPolicy != nil {
		t.Fatalf("fixed entry = %#v", fixed)
	}
	if adaptive.Plan.MatchKey.Kind != "DOMAIN-SUFFIX" ||
		adaptive.Constraint.Class != routing.RuleConstraintAdaptive ||
		adaptive.Constraint.Source != routing.RuleConstraintSourceSelectedRule ||
		adaptive.BuildPolicy != nil || adaptive.Plan.PolicySHA256 == result.Snapshot.PolicySHA256 {
		t.Fatalf("adaptive entry = %#v", adaptive)
	}
}

func TestBuildRuntimeRoutePlanSnapshotKeepsFirstDuplicateOverlay(t *testing.T) {
	direct := model.PathRef{Type: "direct"}
	config := runtimePlanConfig(
		model.RuntimePolicy{Enabled: true, CandidatePaths: []model.PathRef{direct}},
		[]model.RuleOverlay{
			{
				ID: "first", Enabled: true, Kind: "DOMAIN", Value: "same.example.com",
				FixedPath: &direct,
			},
			{
				ID: "shadowed", Enabled: true, Kind: "DOMAIN", Value: "same.example.com",
				FixedPath: &direct,
			},
		},
		[]model.PathRef{direct},
	)
	config.Profile.Rules = []model.RouteRule{{Raw: "MATCH,DIRECT", Kind: "MATCH", Policy: "DIRECT"}}
	result, err := BuildRuntimeRoutePlanSnapshot(model.RuntimePathPlanRequest{
		RuntimeConfig: config,
		NowUnixMS:     1_000_000,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Snapshot.SourcePlanCount != 2 || len(result.Snapshot.Entries) != 1 ||
		result.Snapshot.Entries[0].Plan.MatchKey != (routing.RouteMatchKey{
			Kind: "DOMAIN", Value: "same.example.com",
		}) {
		t.Fatalf("first-match overlay snapshot = %#v", result.Snapshot)
	}
}

func TestBuildRuntimeRoutePlanSnapshotFailsClosedForNonRoutableFinalTarget(t *testing.T) {
	direct := model.PathRef{Type: "direct"}
	config := runtimePlanConfig(
		model.RuntimePolicy{Enabled: true, CandidatePaths: []model.PathRef{direct}},
		nil,
		[]model.PathRef{direct},
	)
	config.Profile.Rules = []model.RouteRule{{Raw: "MATCH,REJECT", Kind: "MATCH", Policy: "REJECT"}}
	if result, err := BuildRuntimeRoutePlanSnapshot(model.RuntimePathPlanRequest{
		RuntimeConfig: config,
		NowUnixMS:     1_000_000,
	}); err == nil || result.CanonicalPayload != nil {
		t.Fatalf("non-routable final returned result=%#v err=%v", result, err)
	}
}

func TestBuildRuntimeRoutePlanSnapshotRejectsInvalidAuthorityPolicyNetworkAndClock(t *testing.T) {
	direct := model.PathRef{Type: "direct"}
	base := runtimePlanConfig(
		model.RuntimePolicy{Enabled: true, CandidatePaths: []model.PathRef{direct}},
		nil,
		[]model.PathRef{direct},
	)
	tests := []struct {
		name   string
		mutate func(*model.RuntimeConfig, *model.RuntimePathPlanRequest)
	}{
		{name: "missing profile", mutate: func(config *model.RuntimeConfig, _ *model.RuntimePathPlanRequest) { config.Profile = nil }},
		{name: "unsupported strategy", mutate: func(config *model.RuntimeConfig, _ *model.RuntimePathPlanRequest) {
			config.RuntimePolicy.Strategy = "another-pipeline"
		}},
		{name: "invalid network", mutate: func(_ *model.RuntimeConfig, request *model.RuntimePathPlanRequest) {
			request.NetworkContext = &model.RuntimeNetworkContextObservation{
				AndroidNetworkGeneration: 1, Revision: 1, Transport: "vpn",
				IPv4Available: true, DNSEpoch: 1, RouteEpoch: 1,
			}
		}},
		{name: "overflow clock", mutate: func(_ *model.RuntimeConfig, request *model.RuntimePathPlanRequest) {
			request.NowUnixMS = math.MaxInt64
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			config := *base
			profile := *base.Profile
			config.Profile = &profile
			config.RuntimePolicy = base.RuntimePolicy
			config.RuntimePolicy.CandidatePaths = append([]model.PathRef(nil), base.RuntimePolicy.CandidatePaths...)
			request := model.RuntimePathPlanRequest{RuntimeConfig: &config, NowUnixMS: 1_000_000}
			test.mutate(&config, &request)
			if result, err := BuildRuntimeRoutePlanSnapshot(request); err == nil || result.CanonicalPayload != nil {
				t.Fatalf("invalid authority returned result=%#v err=%v", result, err)
			}
		})
	}
	if result, err := BuildRuntimeRoutePlanSnapshot(model.RuntimePathPlanRequest{NowUnixMS: 1}); err == nil || result.CanonicalPayload != nil {
		t.Fatalf("nil authority returned result=%#v err=%v", result, err)
	}
}
