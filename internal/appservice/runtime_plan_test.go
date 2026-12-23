package appservice

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/policycatalog"
	"github.com/seanbao/netpilot/internal/routing"
)

const runtimePlanProfileSHA256 = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func TestPlanRuntimePathAppliesFirstMatchingOverlayThroughCanonicalRank(t *testing.T) {
	direct := model.PathRef{Type: "direct"}
	proxy := model.PathRef{Type: "proxy_group", Name: "primary"}
	config := runtimePlanConfig(
		model.RuntimePolicy{
			Enabled: true, CandidatePaths: []model.PathRef{proxy}, LogLevel: "INFO",
			SuspectThreshold: 99, ProbeTimeoutMS: 200, ProbeExpected: "204",
		},
		[]model.RuleOverlay{
			{Enabled: false, Kind: "MATCH", FixedPath: &proxy},
			{Enabled: true, Kind: "DOMAIN-SUFFIX", Value: "example.com", FixedPath: &direct},
			{Enabled: true, Kind: "MATCH", FixedPath: &proxy},
		},
		[]model.PathRef{direct, proxy},
	)
	plan := planRuntimePathForTest(t, "api.example.com", config)

	if plan.Source != "rule_overlay_fixed" ||
		!reflect.DeepEqual(runtimePlanPaths(plan), []model.PathRef{direct}) ||
		plan.RoutePlan.ReasonCode != routing.RoutePlanReasonFixedPath ||
		plan.RoutePlan.Secondary != nil {
		t.Fatalf("plan = %#v", plan)
	}
	if plan.MatchKey != (model.RuntimeMatchKey{Kind: "DOMAIN-SUFFIX", Value: "example.com"}) {
		t.Fatalf("match key = %#v", plan.MatchKey)
	}
	if plan.ProbePolicy.LogLevel != "info" || plan.ProbePolicy.SuspectThreshold != 10 ||
		plan.ProbePolicy.ProbeTimeoutMS != 1000 || plan.ProbePolicy.ProbeExpected != "204" {
		t.Fatalf("probe policy = %#v", plan.ProbePolicy)
	}
}

func TestPlanRuntimePathDisabledPolicyUsesAvailablePathsButKeepsManualOverlays(t *testing.T) {
	paths := []model.PathRef{{Type: "direct"}, {Type: "proxy_group", Name: "fallback"}}
	tests := []struct {
		name       string
		host       string
		overlay    []model.RuleOverlay
		wantSource string
		wantPaths  []model.PathRef
	}{
		{
			name: "fixed", host: "www.service.example.co.uk",
			overlay:    []model.RuleOverlay{{Enabled: true, Kind: "MATCH", FixedPath: &paths[1]}},
			wantSource: "rule_overlay_fixed", wantPaths: []model.PathRef{paths[1]},
		},
		{
			name: "candidate", host: "api.example.com",
			overlay: []model.RuleOverlay{{
				Enabled: true, Kind: "DOMAIN-SUFFIX", Value: "example.com",
				CandidatePaths: []model.PathRef{paths[1], paths[0]},
			}},
			wantSource: "rule_overlay", wantPaths: []model.PathRef{paths[1], paths[0]},
		},
		{
			name: "global disabled", host: "www.service.example.co.uk",
			wantSource: "available_paths", wantPaths: paths,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			plan := planRuntimePathForTest(t, test.host, runtimePlanConfig(
				model.RuntimePolicy{Enabled: false, CandidatePaths: []model.PathRef{paths[1]}},
				test.overlay,
				paths,
			))
			if plan.Source != test.wantSource || !reflect.DeepEqual(runtimePlanPaths(plan), test.wantPaths) {
				t.Fatalf("plan = %#v", plan)
			}
			if plan.ProbePolicy.Enabled {
				t.Fatalf("disabled policy unexpectedly enabled probes: %#v", plan.ProbePolicy)
			}
		})
	}
}

func TestPlanRuntimePathNeverConsumesDecisionCacheEntries(t *testing.T) {
	direct := model.PathRef{Type: "direct"}
	proxy := model.PathRef{Type: "proxy_group", Name: "cached"}
	config := runtimePlanConfig(
		model.RuntimePolicy{Enabled: true, CandidatePaths: []model.PathRef{direct}},
		nil,
		[]model.PathRef{direct, proxy},
	)
	config.DecisionCache = []model.DecisionCache{{
		ID: "expired-plan-cache", MatchKind: "DOMAIN", MatchValue: "expired-plan.example",
		SelectedPath: proxy, ExpiresAt: 1,
	}}
	plan := planRuntimePathForTest(t, "expired-plan.example", config)
	if plan.Source != "runtime_policy" || !reflect.DeepEqual(runtimePlanPaths(plan), []model.PathRef{direct}) {
		t.Fatalf("runtime path plan consumed decision-cache route: %#v", plan)
	}
}

func TestPlanRuntimePathFailsClosedForInvalidCanonicalAuthority(t *testing.T) {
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
		{name: "missing Profile", mutate: func(config *model.RuntimeConfig, _ *model.RuntimePathPlanRequest) { config.Profile = nil }},
		{name: "invalid Profile hash", mutate: func(config *model.RuntimeConfig, _ *model.RuntimePathPlanRequest) {
			config.Profile.ContentSHA256 = "invalid"
		}},
		{name: "unsupported strategy", mutate: func(config *model.RuntimeConfig, _ *model.RuntimePathPlanRequest) {
			config.RuntimePolicy.Strategy = "second-ranker"
		}},
		{name: "unknown candidate", mutate: func(config *model.RuntimeConfig, _ *model.RuntimePathPlanRequest) {
			config.RuntimePolicy.CandidatePaths = []model.PathRef{{Type: "node", Name: "missing"}}
		}},
		{name: "valid until overflow", mutate: func(_ *model.RuntimeConfig, request *model.RuntimePathPlanRequest) { request.NowUnixMS = math.MaxInt64 }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			config := *base
			profile := *base.Profile
			config.Profile = &profile
			config.RuntimePolicy = base.RuntimePolicy
			config.RuntimePolicy.CandidatePaths = append([]model.PathRef(nil), base.RuntimePolicy.CandidatePaths...)
			request := model.RuntimePathPlanRequest{RuntimeConfig: &config, Host: "example.com", NowUnixMS: 1_000_000}
			test.mutate(&config, &request)
			if result, err := PlanRuntimePath(request); err == nil || result.RoutePlan != nil {
				t.Fatalf("invalid authority returned result=%#v err=%v", result, err)
			}
		})
	}
}

func TestRuntimeOverlayMatcherCoversEverySupportedMatchKind(t *testing.T) {
	tests := []struct {
		overlay model.RuleOverlay
		host    string
		want    bool
	}{
		{overlay: model.RuleOverlay{Kind: "DOMAIN", Value: "api.example.com"}, host: "API.EXAMPLE.COM", want: true},
		{overlay: model.RuleOverlay{Kind: "DOMAIN-KEYWORD", Value: "example"}, host: "api.example.com", want: true},
		{overlay: model.RuleOverlay{Kind: "IP-CIDR", Value: "192.0.2.0/24"}, host: "192.0.2.9", want: true},
		{overlay: model.RuleOverlay{Kind: "DOMAIN", Value: ""}, host: "api.example.com", want: false},
		{overlay: model.RuleOverlay{Kind: "unsupported", Value: "example.com"}, host: "example.com", want: false},
	}
	for _, test := range tests {
		if got := runtimeOverlayMatchesHost(test.overlay, test.host); got != test.want {
			t.Errorf("runtimeOverlayMatchesHost(%#v, %q) = %v, want %v", test.overlay, test.host, got, test.want)
		}
	}
}

func TestPlanRuntimePathAllBuiltInsAndEquivalentCustomUseSameRank(t *testing.T) {
	profile := &model.Profile{
		ID: "profile-builtins", ContentSHA256: runtimePlanProfileSHA256,
		ProxyGroups: []model.ProxyGroup{{Name: "AUTO"}},
	}
	selected := model.PathRef{Type: "proxy_group", Name: "AUTO"}
	for _, template := range policycatalog.Templates() {
		t.Run(template.Ref.ID, func(t *testing.T) {
			options := policycatalog.ResolveOptions{}
			if strings.Contains(template.Ref.ID, "-first-") {
				options.SelectedProxyPath = &selected
			}
			resolved, err := policycatalog.Resolve(profile, template.Ref, options)
			if err != nil || resolved.Bundle == nil {
				t.Fatalf("resolve: bundle=%#v err=%v", resolved.Bundle, err)
			}
			config := runtimePlanConfig(
				resolved.Bundle.RuntimePolicy,
				nil,
				policycatalog.AvailablePaths(profile),
			)
			config.ProfileID = profile.ID
			config.Profile = profile
			config.RuntimePolicy.ProfileID = profile.ID
			builtIn := planRuntimePathForTest(t, "example.com", config)
			customPolicy := resolved.Bundle.RuntimePolicy
			custom := runtimePlanConfig(customPolicy, nil, policycatalog.AvailablePaths(profile))
			custom.ProfileID = profile.ID
			custom.Profile = profile
			custom.RuntimePolicy.ProfileID = profile.ID
			customPlan := planRuntimePathForTest(t, "example.com", custom)
			builtInBytes, err := routing.CanonicalRoutePlanBytes(*builtIn.RoutePlan)
			if err != nil {
				t.Fatal(err)
			}
			customBytes, err := routing.CanonicalRoutePlanBytes(*customPlan.RoutePlan)
			if err != nil {
				t.Fatal(err)
			}
			if string(builtInBytes) != string(customBytes) {
				t.Fatalf("built-in/custom OP123 plans differ:\n%s\n%s", builtInBytes, customBytes)
			}
		})
	}
}

func TestRuntimeDomainSuffixUsesPublicSuffixList(t *testing.T) {
	t.Parallel()
	tests := map[string]string{
		"api.example.co.nz":         "example.co.nz",
		"www.city.kawasaki.jp":      "city.kawasaki.jp",
		"service.example.github.io": "example.github.io",
		"localhost":                 "localhost",
	}
	for host, want := range tests {
		if got := runtimeDomainSuffix(host); got != want {
			t.Errorf("runtimeDomainSuffix(%q) = %q, want %q", host, got, want)
		}
	}
}

func TestRuntimeProfileGraphGenerationTracksOnlyProfileContent(t *testing.T) {
	first := runtimeProfileGraphGeneration(runtimePlanProfileSHA256)
	if first == 0 || runtimeProfileGraphGeneration(runtimePlanProfileSHA256) != first {
		t.Fatalf("Profile graph generation is zero or unstable: %d", first)
	}
	changed := runtimeProfileGraphGeneration(
		"sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
	)
	if changed == first {
		t.Fatalf("different Profile content reused graph generation %d", first)
	}
}

func TestPlanRuntimePathDerivesOpaqueIsolatedNetworkContext(t *testing.T) {
	direct := model.PathRef{Type: "direct"}
	config := runtimePlanConfig(
		model.RuntimePolicy{Enabled: true, CandidatePaths: []model.PathRef{direct}},
		nil,
		[]model.PathRef{direct},
	)
	firstObservation := &model.RuntimeNetworkContextObservation{
		AndroidNetworkGeneration: 7,
		Revision:                 3,
		Transport:                "wifi",
		IPv4Available:            true,
		DNSEpoch:                 3,
		RouteEpoch:               3,
	}
	request := model.RuntimePathPlanRequest{
		RuntimeConfig: config, Host: "example.com", NetworkContext: firstObservation,
		NowUnixMS: 1_000_000,
	}
	first, err := PlanRuntimePath(request)
	if err != nil {
		t.Fatal(err)
	}
	repeated, err := PlanRuntimePath(request)
	if err != nil {
		t.Fatal(err)
	}
	if first.RoutePlan.NetworkContextID == "" ||
		first.RoutePlan.NetworkContextID != repeated.RoutePlan.NetworkContextID ||
		strings.Contains(first.RoutePlan.NetworkContextID, "wifi") {
		t.Fatalf("opaque context identity = %q repeated=%q", first.RoutePlan.NetworkContextID, repeated.RoutePlan.NetworkContextID)
	}
	changedObservation := *firstObservation
	changedObservation.Revision++
	request.NetworkContext = &changedObservation
	changed, err := PlanRuntimePath(request)
	if err != nil {
		t.Fatal(err)
	}
	if changed.RoutePlan.NetworkContextID == first.RoutePlan.NetworkContextID {
		t.Fatalf("network revision reused context %q", changed.RoutePlan.NetworkContextID)
	}

	invalid := changedObservation
	invalid.Transport = "vpn"
	request.NetworkContext = &invalid
	if result, err := PlanRuntimePath(request); err == nil || result.RoutePlan != nil {
		t.Fatalf("invalid network context returned result=%#v err=%v", result, err)
	}
}

func TestPlanRuntimePathKeepsNetworkIdentityIndependentOfPolicyAndCoreGeneration(t *testing.T) {
	direct := model.PathRef{Type: "direct"}
	proxy := model.PathRef{Type: "proxy_group", Name: "AUTO"}
	config := runtimePlanConfig(
		model.RuntimePolicy{
			Enabled: true, CandidatePaths: []model.PathRef{direct, proxy}, Strategy: "latency_first",
		},
		nil,
		[]model.PathRef{direct, proxy},
	)
	config.Profile.ProxyGroups = []model.ProxyGroup{{Name: "AUTO"}}
	observation := &model.RuntimeNetworkContextObservation{
		AndroidNetworkGeneration: 7, Revision: 3, Transport: "wifi",
		IPv4Available: true, DNSEpoch: 3, RouteEpoch: 3,
	}
	for _, network := range []*model.RuntimeNetworkContextObservation{nil, observation} {
		first, err := PlanRuntimePath(model.RuntimePathPlanRequest{
			RuntimeConfig: config, Host: "example.com", NetworkContext: network, NowUnixMS: 1_000_000,
		})
		if err != nil {
			t.Fatal(err)
		}
		changed := *config
		changed.StateVersion.Generation++
		changed.RuntimePolicy = cloneRuntimePolicy(config.RuntimePolicy)
		changed.RuntimePolicy.Strategy = "bandwidth_first"
		second, err := PlanRuntimePath(model.RuntimePathPlanRequest{
			RuntimeConfig: &changed, Host: "example.com", NetworkContext: network, NowUnixMS: 1_001_000,
		})
		if err != nil {
			t.Fatal(err)
		}
		if first.RoutePlan.NetworkContextID != second.RoutePlan.NetworkContextID ||
			first.RoutePlan.PolicySHA256 == second.RoutePlan.PolicySHA256 {
			t.Fatalf("network/policy fences first=%#v second=%#v", first.RoutePlan, second.RoutePlan)
		}
	}
}

func TestPlanRuntimePathDoesNotPromoteManualEndpointProbeToPathHealth(t *testing.T) {
	direct := model.PathRef{Type: "direct"}
	proxy := model.PathRef{Type: "proxy_group", Name: "AUTO"}
	config := runtimePlanConfig(
		model.RuntimePolicy{
			Enabled: true, CandidatePaths: []model.PathRef{direct, proxy}, Strategy: "latency_first",
		},
		nil,
		[]model.PathRef{direct, proxy},
	)
	observation := &model.RuntimeNetworkContextObservation{
		AndroidNetworkGeneration: 11, Revision: 5, Transport: "wifi",
		IPv4Available: true, DNSEpoch: 5, RouteEpoch: 5,
	}
	request := model.RuntimePathPlanRequest{
		RuntimeConfig: config, Host: "health.example", NetworkContext: observation,
		NowUnixMS: 10_000,
	}
	seed, err := PlanRuntimePath(request)
	if err != nil {
		t.Fatal(err)
	}
	contextID := seed.RoutePlan.NetworkContextID
	// The ManualProbe receipt is an arbitrary endpoint diagnostic. Sharing the
	// current network context cannot promote its fast result to path health.
	config.MetricSamples = []model.MetricSample{
		{ID: "health-direct", ProfileID: config.ProfileID, MatchKind: "DOMAIN", MatchValue: "health.example", Path: direct, Success: true, LatencyMS: 200, RecordedAt: 8, NetworkContextID: contextID, RoutePlanGeneration: seed.RoutePlan.Generation, AttemptSource: "passive"},
		{ID: "health-proxy", ProfileID: config.ProfileID, MatchKind: "DOMAIN", MatchValue: "health.example", Path: proxy, Success: true, LatencyMS: 20, RecordedAt: 9, NetworkContextID: contextID, RoutePlanGeneration: seed.RoutePlan.Generation, AttemptSource: "warm_probe", Provenance: &model.RuntimeEvidenceProvenance{Producer: model.RuntimeEvidenceProducerRef{Kind: model.RuntimeEvidenceProducerManualProbe}}},
	}
	ranked, err := PlanRuntimePath(request)
	if err != nil {
		t.Fatal(err)
	}
	if ranked.RoutePlan.Primary.Type != routing.PathTypeDirect {
		t.Fatalf("manual endpoint diagnostic selected another path = %#v", ranked.RoutePlan)
	}
	health := runtimeProbeScopeHealth(t, config, observation, request.NowUnixMS)
	for _, path := range health.Paths {
		if path.Path.Name == "AUTO" && path.ConnectLatencyP50MS != 0 {
			t.Fatalf("manual endpoint diagnostic became global proxy latency: %+v", path)
		}
	}

	changed := *observation
	changed.Revision++
	changed.DNSEpoch++
	changed.RouteEpoch++
	request.NetworkContext = &changed
	isolated, err := PlanRuntimePath(request)
	if err != nil {
		t.Fatal(err)
	}
	if isolated.RoutePlan.NetworkContextID == contextID || isolated.RoutePlan.ConfidenceBPS != 0 ||
		isolated.RoutePlan.Primary.Type != routing.PathTypeDirect {
		t.Fatalf("new network reused old health: %#v", isolated.RoutePlan)
	}
}

func TestRuntimeFlowAttemptSourceUsesOneTypedPassiveAndProbeMapping(t *testing.T) {
	tests := []struct {
		name       string
		sample     model.MetricSample
		wantSource routing.FlowAttemptSource
	}{
		{name: "explicit warm", sample: model.MetricSample{AttemptSource: "warm_probe"}, wantSource: routing.FlowAttemptSourceWarmProbe},
		{name: "explicit reactive", sample: model.MetricSample{AttemptSource: "reactive_probe"}, wantSource: routing.FlowAttemptSourceReactiveProbe},
		{name: "explicit half open", sample: model.MetricSample{AttemptSource: "half_open"}, wantSource: routing.FlowAttemptSourceHalfOpen},
		{name: "explicit passive", sample: model.MetricSample{AttemptSource: "passive"}, wantSource: routing.FlowAttemptSourcePassive},
		{
			name: "legacy automatic probe",
			sample: model.MetricSample{Provenance: &model.RuntimeEvidenceProvenance{
				Producer: model.RuntimeEvidenceProducerRef{Kind: model.RuntimeEvidenceProducerAutomaticProbe},
			}},
			wantSource: routing.FlowAttemptSourceReactiveProbe,
		},
		{
			name: "legacy manual probe",
			sample: model.MetricSample{Provenance: &model.RuntimeEvidenceProvenance{
				Producer: model.RuntimeEvidenceProducerRef{Kind: model.RuntimeEvidenceProducerManualProbe},
			}},
			wantSource: routing.FlowAttemptSourceWarmProbe,
		},
		{
			name: "legacy startup probe",
			sample: model.MetricSample{Provenance: &model.RuntimeEvidenceProvenance{
				Producer: model.RuntimeEvidenceProducerRef{Kind: model.RuntimeEvidenceProducerStartupSelfTest},
			}},
			wantSource: routing.FlowAttemptSourceWarmProbe,
		},
		{
			name: "legacy connection monitor",
			sample: model.MetricSample{Provenance: &model.RuntimeEvidenceProvenance{
				Producer: model.RuntimeEvidenceProducerRef{Kind: model.RuntimeEvidenceProducerConnectionMonitor},
			}},
			wantSource: routing.FlowAttemptSourcePassive,
		},
		{name: "missing provenance", sample: model.MetricSample{}, wantSource: routing.FlowAttemptSourcePassive},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := runtimeFlowAttemptSource(test.sample); got != test.wantSource {
				t.Fatalf("runtimeFlowAttemptSource(%#v) = %q, want %q", test.sample, got, test.wantSource)
			}
		})
	}
}

func TestPlanRuntimePathSupportsCIDRIPAndSnapshotFreeMatchKeys(t *testing.T) {
	direct := model.PathRef{Type: "direct"}
	plan := planRuntimePathForTest(t, "2001:db8::4", runtimePlanConfig(
		model.RuntimePolicy{Enabled: true, CandidatePaths: []model.PathRef{direct}},
		[]model.RuleOverlay{{
			Enabled: true, Kind: "IP-CIDR6", Value: "2001:db8::/32",
			CandidatePaths: []model.PathRef{direct},
		}},
		[]model.PathRef{direct},
	))
	if plan.Source != "rule_overlay" || !reflect.DeepEqual(runtimePlanPaths(plan), []model.PathRef{direct}) ||
		plan.MatchKey != (model.RuntimeMatchKey{Kind: "IP-CIDR6", Value: "2001:db8::/32"}) {
		t.Fatalf("plan = %#v", plan)
	}

	derived, err := PlanRuntimePath(model.RuntimePathPlanRequest{Host: "192.0.2.7"})
	if err != nil || derived.RoutePlan != nil ||
		derived.MatchKey != (model.RuntimeMatchKey{Kind: "IP-CIDR", Value: "192.0.2.7/32"}) {
		t.Fatalf("snapshot-free plan = %#v err=%v", derived, err)
	}
}

func FuzzRuntimePathPlan(f *testing.F) {
	f.Add("api.example.com", "DOMAIN-SUFFIX", "example.com", true, uint8(0), uint16(2), uint16(5000))
	f.Add("[2001:db8::1]", "IP-CIDR6", "2001:db8::/32", true, uint8(1), uint16(99), uint16(65535))
	f.Add("", "MATCH", "", false, uint8(2), uint16(0), uint16(0))
	f.Fuzz(func(
		t *testing.T,
		host string,
		matchKind string,
		matchValue string,
		enabled bool,
		selector uint8,
		suspectThreshold uint16,
		probeTimeoutMS uint16,
	) {
		if len(host) > 2048 || len(matchKind) > 128 || len(matchValue) > 2048 {
			t.Skip()
		}
		direct := model.PathRef{Type: "direct"}
		proxy := model.PathRef{Type: "proxy_group", Name: "fuzz"}
		paths := []model.PathRef{direct, proxy}
		overlay := model.RuleOverlay{
			Enabled: enabled, Kind: matchKind, Value: matchValue, CandidatePaths: paths,
		}
		if selector%2 == 0 {
			overlay.FixedPath = &paths[int(selector)%len(paths)]
		}
		result, err := PlanRuntimePath(model.RuntimePathPlanRequest{
			Host: host, NowUnixMS: 1_000_000,
			RuntimeConfig: runtimePlanConfig(
				model.RuntimePolicy{
					Enabled: true, CandidatePaths: paths,
					SuspectThreshold: int(suspectThreshold), ProbeTimeoutMS: int(probeTimeoutMS),
				},
				[]model.RuleOverlay{overlay},
				paths,
			),
		})
		if err != nil {
			return
		}
		if result.RoutePlan == nil || len(result.RoutePlan.OrderedCandidates) == 0 ||
			len(result.RoutePlan.OrderedCandidates) > routing.MaxRoutePlanCandidates {
			t.Fatalf("successful plan must contain bounded paths: %#v", result)
		}
		if result.ProbePolicy.SuspectThreshold < 1 || result.ProbePolicy.SuspectThreshold > 10 ||
			result.ProbePolicy.ProbeTimeoutMS < 1000 || result.ProbePolicy.ProbeTimeoutMS > 30000 ||
			result.ProbePolicy.ProbeExpected == "" {
			t.Fatalf("probe policy is outside bounds: %#v", result.ProbePolicy)
		}
	})
}

func planRuntimePathForTest(t testing.TB, host string, config *model.RuntimeConfig) RuntimePathPlanResult {
	t.Helper()
	result, err := PlanRuntimePath(model.RuntimePathPlanRequest{
		RuntimeConfig: config,
		Host:          host,
		NowUnixMS:     1_000_000,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.RoutePlan == nil {
		t.Fatal("authoritative config returned no RoutePlan")
	}
	return result
}

func runtimePlanConfig(
	policy model.RuntimePolicy,
	overlays []model.RuleOverlay,
	paths []model.PathRef,
) *model.RuntimeConfig {
	profileID := "profile-runtime-plan"
	policy.ProfileID = profileID
	if policy.Strategy == "" {
		policy.Strategy = "balanced"
	}
	if policy.LogLevel == "" {
		policy.LogLevel = "error"
	}
	if policy.CacheTTLSeconds <= 0 {
		policy.CacheTTLSeconds = 60
	}
	if policy.SuspectThreshold <= 0 {
		policy.SuspectThreshold = 2
	}
	if policy.ProbeTimeoutMS <= 0 {
		policy.ProbeTimeoutMS = 5000
	}
	if policy.ProbeExpected == "" {
		policy.ProbeExpected = "auto"
	}
	if policy.BandwidthBytes <= 0 {
		policy.BandwidthBytes = 1
	}
	if len(policy.CandidatePaths) == 0 {
		policy.CandidatePaths = append([]model.PathRef(nil), paths...)
	}
	profile := &model.Profile{ID: profileID, ContentSHA256: runtimePlanProfileSHA256}
	for _, path := range paths {
		switch path.Type {
		case "proxy_group":
			profile.ProxyGroups = append(profile.ProxyGroups, model.ProxyGroup{Name: path.Name})
		case "node":
			profile.Nodes = append(profile.Nodes, model.Node{DisplayName: path.Name})
		}
	}
	for index := range overlays {
		overlays[index].ProfileID = profileID
	}
	return &model.RuntimeConfig{
		ProfileID: profileID,
		StateVersion: model.StateVersion{
			Lineage: "s1:11111111111111111111111111111111", Generation: 9,
		},
		Profile:        profile,
		RuntimePolicy:  policy,
		RuleOverlays:   overlays,
		AvailablePaths: append([]model.PathRef(nil), paths...),
	}
}

func runtimePlanPaths(result RuntimePathPlanResult) []model.PathRef {
	paths := make([]model.PathRef, len(result.RoutePlan.OrderedCandidates))
	for index, path := range result.RoutePlan.OrderedCandidates {
		paths[index] = model.PathRef{Type: string(path.Type), Name: path.Name}
	}
	return paths
}

func monitorPlanFixture() (model.RuntimePathPlanRequest, []string) {
	direct := model.PathRef{Type: "direct"}
	proxy := model.PathRef{Type: "proxy_group", Name: "primary"}
	paths := []model.PathRef{direct, proxy}
	cfg := runtimePlanConfig(model.RuntimePolicy{Enabled: true, CandidatePaths: paths},
		[]model.RuleOverlay{
			{Enabled: false, Kind: "MATCH", FixedPath: &proxy},
			{Enabled: true, Kind: "DOMAIN", Value: "exact.alpha.test", FixedPath: &proxy},
			{Enabled: true, Kind: "DOMAIN-SUFFIX", Value: "alpha.test", FixedPath: &direct},
		}, paths)
	return model.RuntimePathPlanRequest{RuntimeConfig: cfg, NowUnixMS: 1_000_000}, []string{
		"a.alpha.test", "exact.alpha.test", "b.alpha.test", "alpha.test",
		"one.example.org", "two.example.com", "203.0.113.7", "2001:db8::10",
		"c.beta.net", "d.delta.net", "f.alpha.test", "e.alpha.test",
		"e.ok.test", "sub.one.example.org", "203.0.113.1", "beta.net",
	}
}

func TestPlanRuntimePathBatchMatchesSeparateRulesAndRetainsNoAuthority(t *testing.T) {
	req, hosts := monitorPlanFixture()
	batch, err := PlanRuntimePath(req, hosts...)
	if err != nil {
		t.Fatal(err)
	}
	if len(batch.Additional) != len(hosts) {
		t.Fatal("incomplete results")
	}
	for i, h := range hosts {
		single := planRuntimePathForTest(t, h, req.RuntimeConfig)
		if !reflect.DeepEqual(single, batch.Additional[i]) {
			t.Fatalf("%d: shared policy changed the independent result", i)
		}
	}
	// Equal graph/overlay inputs are safe to share, not mutable outputs.
	first := batch.Additional[0].RoutePlan
	if first == batch.Additional[2].RoutePlan || &first.OrderedCandidates[0] == &batch.Additional[2].RoutePlan.OrderedCandidates[0] {
		t.Fatal("two hosts share writable result storage")
	}
	req.RuntimeConfig.RuleOverlays[2].Enabled = false
	req.RuntimeConfig.StateVersion.Generation++
	again, err := PlanRuntimePath(req, hosts...)
	if err != nil {
		t.Fatal(err)
	}
	if again.Additional[0].Source != "runtime_policy" || first.Generation+1 != again.Additional[0].RoutePlan.Generation {
		t.Fatal("an earlier plan leaked into the next state")
	}
}

func BenchmarkRuntimeMonitorPlanRead(b *testing.B) {
	req, hosts := monitorPlanFixture()
	b.Run("separate", func(b *testing.B) {
		all := append([]string{""}, hosts...)
		b.ReportAllocs()
		for b.Loop() {
			for _, h := range all {
				req.Host = h
				if _, err := PlanRuntimePath(req); err != nil {
					b.Fatal(err)
				}
			}
		}
	})
	req.Host = ""
	b.Run("batch", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := PlanRuntimePath(req, hosts...); err != nil {
				b.Fatal(err)
			}
		}
	})
}
