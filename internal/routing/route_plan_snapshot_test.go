package routing

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestBuildRoutePlanSnapshotBindsConstraintScopeAndPlanIdentity(t *testing.T) {
	graph, policy := rankFixture(t, "balanced", 401)
	network := rankNetwork(t, graph, policy)
	defaultEntry := snapshotEntry(t, graph, policy, network, "MATCH", "", 1, 9_000)
	domainEntry := snapshotEntry(t, graph, policy, network, "DOMAIN", "api.example.com", 2, 8_000)

	snapshot, err := BuildRoutePlanSnapshot(RoutePlanSnapshotBuildInput{
		Graph:        graph,
		Policy:       policy,
		Network:      network,
		Generation:   1,
		DefaultEntry: defaultEntry,
		Entries:      []RoutePlanSnapshotEntry{domainEntry},
	})
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.SchemaVersion != RoutePlanSnapshotSchemaVersion ||
		snapshot.Generation != 1 || snapshot.SourcePlanCount != 2 || snapshot.DroppedPlanCount != 0 ||
		!validSHA256(snapshot.ContentSHA256) ||
		!validSHA256(snapshot.DefaultEntry.PlanIdentitySHA256) ||
		!validSHA256(snapshot.Entries[0].PlanIdentitySHA256) {
		t.Fatalf("snapshot identity = %#v", snapshot)
	}
	if err := ValidateRoutePlanSnapshot(graph, policy, network, snapshot); err != nil {
		t.Fatal(err)
	}
	firstBytes, err := CanonicalRoutePlanSnapshotBytes(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	second, err := BuildRoutePlanSnapshot(RoutePlanSnapshotBuildInput{
		Graph: graph, Policy: policy, Network: network, Generation: 1,
		DefaultEntry: defaultEntry, Entries: []RoutePlanSnapshotEntry{domainEntry},
	})
	if err != nil {
		t.Fatal(err)
	}
	secondBytes, err := CanonicalRoutePlanSnapshotBytes(second)
	if err != nil {
		t.Fatal(err)
	}
	if string(firstBytes) != string(secondBytes) {
		t.Fatalf("snapshot build is nondeterministic:\n%s\n%s", firstBytes, secondBytes)
	}

	domainEntry.Plan.MatchKey.Value = "caller-mutated"
	domainEntry.Scope.Candidates[0].Name = "caller-mutated"
	if snapshot.Entries[0].Plan.MatchKey.Value == "caller-mutated" ||
		snapshot.Entries[0].Scope.Candidates[0].Name == "caller-mutated" {
		t.Fatalf("snapshot retained caller aliases: %#v", snapshot)
	}
}

func TestRoutePlanSnapshotRejectsEveryIdentityAndConstraintMismatch(t *testing.T) {
	graph, policy := rankFixture(t, "balanced", 402)
	network := rankNetwork(t, graph, policy)
	snapshot, err := BuildRoutePlanSnapshot(RoutePlanSnapshotBuildInput{
		Graph: graph, Policy: policy, Network: network, Generation: 1,
		DefaultEntry: snapshotEntry(t, graph, policy, network, "MATCH", "", 1, 9_000),
		Entries: []RoutePlanSnapshotEntry{
			snapshotEntry(t, graph, policy, network, "DOMAIN", "example.com", 2, 8_000),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		mutate func(*RoutePlanSnapshot)
	}{
		{name: "schema", mutate: func(value *RoutePlanSnapshot) { value.SchemaVersion++ }},
		{name: "generation", mutate: func(value *RoutePlanSnapshot) { value.Generation++ }},
		{name: "profile", mutate: func(value *RoutePlanSnapshot) { value.ProfileIdentity.ID = "other" }},
		{name: "graph hash", mutate: func(value *RoutePlanSnapshot) { value.GraphSHA256 = "sha256:" + strings.Repeat("0", 64) }},
		{name: "policy hash", mutate: func(value *RoutePlanSnapshot) { value.PolicySHA256 = "sha256:" + strings.Repeat("0", 64) }},
		{name: "context", mutate: func(value *RoutePlanSnapshot) { value.NetworkContextID = "network:other" }},
		{name: "android network", mutate: func(value *RoutePlanSnapshot) { value.AndroidNetworkGeneration++ }},
		{name: "network generation", mutate: func(value *RoutePlanSnapshot) { value.NetworkGeneration++ }},
		{name: "content hash", mutate: func(value *RoutePlanSnapshot) { value.ContentSHA256 = "sha256:" + strings.Repeat("0", 64) }},
		{name: "plan generation", mutate: func(value *RoutePlanSnapshot) { value.Entries[0].Plan.Generation++ }},
		{name: "constraint class", mutate: func(value *RoutePlanSnapshot) { value.Entries[0].Constraint.Class = RuleConstraintFixed }},
		{name: "scope", mutate: func(value *RoutePlanSnapshot) {
			value.Entries[0].Scope.Candidates = value.Entries[0].Scope.Candidates[:1]
		}},
		{name: "entry identity", mutate: func(value *RoutePlanSnapshot) {
			value.Entries[0].PlanIdentitySHA256 = "sha256:" + strings.Repeat("0", 64)
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			candidate := cloneRoutePlanSnapshot(snapshot)
			test.mutate(&candidate)
			if err := ValidateRoutePlanSnapshot(graph, policy, network, candidate); !errors.Is(err, ErrInvalidRoutePlanSnapshot) && !errors.Is(err, ErrRoutePlanSnapshotFence) {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

func TestRoutePlanSnapshotCompressionKeepsHighestConfidenceDeterministically(t *testing.T) {
	graph, policy := rankFixture(t, "balanced", 403)
	network := rankNetwork(t, graph, policy)
	entries := make([]RoutePlanSnapshotEntry, 0, 6)
	for index, confidence := range []uint16{1_000, 9_000, 3_000, 8_000, 2_000, 7_000} {
		entries = append(entries, snapshotEntry(
			t, graph, policy, network, "DOMAIN", fmt.Sprintf("%d.example.com", index),
			uint64(index+2), confidence,
		))
	}
	input := RoutePlanSnapshotBuildInput{
		Graph: graph, Policy: policy, Network: network, Generation: 1,
		DefaultEntry: snapshotEntry(t, graph, policy, network, "MATCH", "", 1, 10_000),
		Entries:      entries,
	}
	first, err := buildRoutePlanSnapshotWithLimits(input, routePlanSnapshotLimits{
		maxPlans:      4,
		maxBytes:      MaxRoutePlanSnapshotBytes,
		maxInputPlans: 16,
	})
	if err != nil {
		t.Fatal(err)
	}
	secondInput := input
	secondInput.Entries = append([]RoutePlanSnapshotEntry(nil), entries...)
	for left, right := 0, len(secondInput.Entries)-1; left < right; left, right = left+1, right-1 {
		secondInput.Entries[left], secondInput.Entries[right] = secondInput.Entries[right], secondInput.Entries[left]
	}
	second, err := buildRoutePlanSnapshotWithLimits(secondInput, routePlanSnapshotLimits{
		maxPlans:      4,
		maxBytes:      MaxRoutePlanSnapshotBytes,
		maxInputPlans: 16,
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.SourcePlanCount != 7 || first.DroppedPlanCount != 3 || len(first.Entries) != 3 {
		t.Fatalf("compressed counts = %#v", first)
	}
	values := make([]string, len(first.Entries))
	for index, entry := range first.Entries {
		values[index] = entry.Plan.MatchKey.Value
	}
	if !reflect.DeepEqual(values, []string{"1.example.com", "3.example.com", "5.example.com"}) {
		t.Fatalf("retained entries = %#v", values)
	}
	firstBytes, _ := CanonicalRoutePlanSnapshotBytes(first)
	secondBytes, _ := CanonicalRoutePlanSnapshotBytes(second)
	if string(firstBytes) != string(secondBytes) {
		t.Fatalf("compression depends on input order:\n%s\n%s", firstBytes, secondBytes)
	}
}

func TestRoutePlanSnapshotByteBudgetFailsClosedWhenDefaultCannotFit(t *testing.T) {
	graph, policy := rankFixture(t, "balanced", 404)
	network := rankNetwork(t, graph, policy)
	input := RoutePlanSnapshotBuildInput{
		Graph: graph, Policy: policy, Network: network, Generation: 1,
		DefaultEntry: snapshotEntry(t, graph, policy, network, "MATCH", "", 1, 9_000),
	}
	if _, err := buildRoutePlanSnapshotWithLimits(input, routePlanSnapshotLimits{
		maxPlans:      1,
		maxBytes:      32,
		maxInputPlans: 1,
	}); !errors.Is(err, ErrRoutePlanSnapshotCapacity) {
		t.Fatalf("tiny byte budget error = %v", err)
	}
}

func TestRoutePlanSnapshotMaximumPlanInputCompressesWithinOneMiB(t *testing.T) {
	graph, policy := rankFixture(t, "balanced", 407)
	network := rankNetwork(t, graph, policy)
	defaultEntry := snapshotEntry(t, graph, policy, network, "MATCH", "", 1, 10_000)
	base := snapshotEntry(t, graph, policy, network, "DOMAIN", "base.example.com", 2, 5_000)
	entries := make([]RoutePlanSnapshotEntry, MaxRoutePlanSnapshotPlans-1)
	for index := range entries {
		entry := cloneRoutePlanSnapshotEntry(base)
		entry.Plan.MatchKey.Value = fmt.Sprintf("%04d.example.com", index)
		entry.Plan.ConfidenceBPS = uint16(index % (PolicyWeightScale + 1))
		fingerprint := fmt.Sprintf("sha256:%064x", index+2)
		entry.Constraint.MatchedRuleFingerprint = fingerprint
		entry.Scope.MatchedRuleFingerprint = fingerprint
		entry.PlanIdentitySHA256 = ""
		entries[index] = entry
	}
	snapshot, err := BuildRoutePlanSnapshot(RoutePlanSnapshotBuildInput{
		Graph: graph, Policy: policy, Network: network, Generation: 1,
		DefaultEntry: defaultEntry, Entries: entries,
	})
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := CanonicalRoutePlanSnapshotBytes(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.SourcePlanCount != MaxRoutePlanSnapshotPlans ||
		len(snapshot.Entries)+1 > MaxRoutePlanSnapshotPlans || snapshot.DroppedPlanCount == 0 ||
		len(encoded) > MaxRoutePlanSnapshotBytes {
		t.Fatalf(
			"maximum snapshot source=%d retained=%d dropped=%d bytes=%d",
			snapshot.SourcePlanCount,
			len(snapshot.Entries)+1,
			snapshot.DroppedPlanCount,
			len(encoded),
		)
	}
}

func TestRoutePlanSnapshotBuilderRejectsInvalidFencesAndDuplicateInputs(t *testing.T) {
	graph, policy := rankFixture(t, "balanced", 408)
	network := rankNetwork(t, graph, policy)
	defaultEntry := snapshotEntry(t, graph, policy, network, "MATCH", "", 1, 9_000)
	domainEntry := snapshotEntry(t, graph, policy, network, "DOMAIN", "example.com", 2, 8_000)
	base := RoutePlanSnapshotBuildInput{
		Graph: graph, Policy: policy, Network: network, Generation: 1,
		DefaultEntry: defaultEntry, Entries: []RoutePlanSnapshotEntry{domainEntry},
	}
	tests := []struct {
		name   string
		mutate func(*RoutePlanSnapshotBuildInput)
	}{
		{name: "zero generation", mutate: func(value *RoutePlanSnapshotBuildInput) { value.Generation = 0 }},
		{name: "wrong network policy", mutate: func(value *RoutePlanSnapshotBuildInput) {
			value.Network.PolicySHA256 = "sha256:" + strings.Repeat("0", 64)
		}},
		{name: "duplicate entry", mutate: func(value *RoutePlanSnapshotBuildInput) {
			value.Entries = append(value.Entries, cloneRoutePlanSnapshotEntry(value.Entries[0]))
		}},
		{name: "non fallback default", mutate: func(value *RoutePlanSnapshotBuildInput) {
			value.DefaultEntry = cloneRoutePlanSnapshotEntry(value.Entries[0])
		}},
		{name: "entry generation", mutate: func(value *RoutePlanSnapshotBuildInput) {
			value.Entries[0].Plan.Generation++
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			candidate := base
			candidate.DefaultEntry = cloneRoutePlanSnapshotEntry(base.DefaultEntry)
			candidate.Entries = cloneRoutePlanSnapshotEntries(base.Entries)
			test.mutate(&candidate)
			if _, err := BuildRoutePlanSnapshot(candidate); err == nil {
				t.Fatal("invalid snapshot input was accepted")
			}
		})
	}
	if _, err := buildRoutePlanSnapshotWithLimits(base, routePlanSnapshotLimits{
		maxPlans: 0, maxBytes: MaxRoutePlanSnapshotBytes, maxInputPlans: 1,
	}); !errors.Is(err, ErrRoutePlanSnapshotCapacity) {
		t.Fatalf("invalid limit error = %v", err)
	}
	if _, err := buildRoutePlanSnapshotWithLimits(base, routePlanSnapshotLimits{
		maxPlans: 1, maxBytes: MaxRoutePlanSnapshotBytes, maxInputPlans: 1,
	}); !errors.Is(err, ErrRoutePlanSnapshotCapacity) {
		t.Fatalf("source limit error = %v", err)
	}
}

func TestRoutePlanSnapshotAcceptsFixedEntryWithoutSecondary(t *testing.T) {
	graph, policy := rankFixture(t, "balanced", 409)
	network := rankNetwork(t, graph, policy)
	fixedPath := policy.PreferenceOrder[0]
	constraint, err := ResolveRuleConstraint(RuleConstraintResolutionInput{
		Graph: graph, Policy: policy,
		Evidence: RuleResolutionEvidence{Kind: RuleResolutionMissing, OriginalPath: fixedPath},
	})
	if err != nil {
		t.Fatal(err)
	}
	scope, err := BuildCandidateScope(graph, policy, constraint)
	if err != nil {
		t.Fatal(err)
	}
	plan := snapshotEntry(t, graph, policy, network, "DOMAIN", "fixed.example.com", 2, 10_000).Plan
	plan.OrderedCandidates = []BoundPathRef{fixedPath}
	plan.Primary = fixedPath
	plan.Secondary = nil
	plan.HedgeDelayMS = 0
	plan.EligibleCandidateCount = 1
	plan.ReasonCode = RoutePlanReasonFixedPath
	snapshot, err := BuildRoutePlanSnapshot(RoutePlanSnapshotBuildInput{
		Graph: graph, Policy: policy, Network: network, Generation: 1,
		DefaultEntry: snapshotEntry(t, graph, policy, network, "MATCH", "", 1, 9_000),
		Entries:      []RoutePlanSnapshotEntry{{Constraint: constraint, Scope: scope, Plan: plan}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Entries[0].Plan.Secondary != nil ||
		snapshot.Entries[0].Constraint.Class != RuleConstraintFixed {
		t.Fatalf("fixed snapshot entry = %#v", snapshot.Entries[0])
	}
}

func TestRoutePlanSnapshotBindsPerRulePolicyHashWithoutSerializingPolicySpec(t *testing.T) {
	graph, basePolicy := rankFixture(t, "balanced", 411)
	baseNetwork := rankNetwork(t, graph, basePolicy)
	entryPolicy := compileRankPolicy(t, graph, "latency_first", nil)
	entryPolicy.EnforcementMode = basePolicy.EnforcementMode
	entryPolicySHA, err := CanonicalPolicySHA256(entryPolicy)
	if err != nil {
		t.Fatal(err)
	}
	entryNetwork := baseNetwork
	entryNetwork.PolicySHA256 = entryPolicySHA
	constraint, err := ResolveRuleConstraint(RuleConstraintResolutionInput{
		Graph: graph, Policy: entryPolicy,
		Evidence: RuleResolutionEvidence{
			Kind:                   RuleResolutionProfileFallback,
			OriginalPath:           entryPolicy.PreferenceOrder[0],
			MatchedRuleFingerprint: "sha256:" + strings.Repeat("9", 64),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	scope, err := BuildCandidateScope(graph, entryPolicy, constraint)
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := PrepareRankContext(graph, entryPolicy)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := Rank(RankInput{
		Flow:           FlowContext{MatchKey: RouteMatchKey{Kind: "DOMAIN", Value: "latency.example.com"}},
		Health:         unknownRankHealth(entryNetwork.OpaqueID),
		Network:        entryNetwork,
		NowUnixMS:      1_000_000,
		PlanGeneration: 1,
		Prepared:       prepared,
	})
	if err != nil {
		t.Fatal(err)
	}
	if plan.PolicySHA256 != entryPolicySHA {
		t.Fatalf("entry plan policy hash = %s, want %s", plan.PolicySHA256, entryPolicySHA)
	}
	snapshot, err := BuildRoutePlanSnapshot(RoutePlanSnapshotBuildInput{
		Graph: graph, Policy: basePolicy, Network: baseNetwork, Generation: 1,
		DefaultEntry: snapshotEntry(t, graph, basePolicy, baseNetwork, "MATCH", "", 1, 9_000),
		Entries: []RoutePlanSnapshotEntry{{
			BuildPolicy: &entryPolicy,
			Constraint:  constraint,
			Scope:       scope,
			Plan:        plan,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Entries[0].Plan.PolicySHA256 != entryPolicySHA ||
		snapshot.Entries[0].Plan.PolicySHA256 == snapshot.PolicySHA256 ||
		snapshot.Entries[0].BuildPolicy != nil {
		t.Fatalf("per-rule policy identity = %#v", snapshot.Entries[0])
	}
	if err := ValidateRoutePlanSnapshot(graph, basePolicy, baseNetwork, snapshot); err != nil {
		t.Fatal(err)
	}
}

func TestRoutePlanSnapshotPublicValidatorsRejectMissingAuthoritiesAndCapacity(t *testing.T) {
	graph, policy := rankFixture(t, "balanced", 410)
	network := rankNetwork(t, graph, policy)
	snapshot, err := BuildRoutePlanSnapshot(RoutePlanSnapshotBuildInput{
		Graph: graph, Policy: policy, Network: network, Generation: 1,
		DefaultEntry: snapshotEntry(t, graph, policy, network, "MATCH", "", 1, 9_000),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateRoutePlanSnapshot(graph, policy, NetworkContext{}, snapshot); !errors.Is(err, ErrRoutePlanSnapshotFence) {
		t.Fatalf("missing network error = %v", err)
	}
	tampered := cloneRoutePlanSnapshot(snapshot)
	tampered.ContentSHA256 = "sha256:" + strings.Repeat("0", 64)
	if _, err := CanonicalRoutePlanSnapshotBytes(tampered); !errors.Is(err, ErrRoutePlanSnapshotFence) {
		t.Fatalf("content hash error = %v", err)
	}
	tampered = cloneRoutePlanSnapshot(snapshot)
	tampered.Entries = nil
	if _, err := CanonicalRoutePlanSnapshotBytes(tampered); !errors.Is(err, ErrRoutePlanSnapshotCapacity) {
		t.Fatalf("nil entries error = %v", err)
	}
	if _, err := ParseCanonicalRoutePlanSnapshot(nil); !errors.Is(err, ErrRoutePlanSnapshotCapacity) {
		t.Fatalf("empty parse error = %v", err)
	}
	if _, err := ParseCanonicalRoutePlanSnapshot(make([]byte, MaxRoutePlanSnapshotBytes+1)); !errors.Is(err, ErrRoutePlanSnapshotCapacity) {
		t.Fatalf("oversize parse error = %v", err)
	}
}

func TestParseCanonicalRoutePlanSnapshotRejectsAlternateOrUnknownJSON(t *testing.T) {
	graph, policy := rankFixture(t, "balanced", 405)
	network := rankNetwork(t, graph, policy)
	snapshot, err := BuildRoutePlanSnapshot(RoutePlanSnapshotBuildInput{
		Graph: graph, Policy: policy, Network: network, Generation: 1,
		DefaultEntry: snapshotEntry(t, graph, policy, network, "MATCH", "", 1, 9_000),
	})
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := CanonicalRoutePlanSnapshotBytes(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseCanonicalRoutePlanSnapshot(encoded)
	if err != nil || !reflect.DeepEqual(parsed, snapshot) {
		t.Fatalf("parsed=%#v err=%v", parsed, err)
	}
	invalid := [][]byte{
		append([]byte(" "), encoded...),
		append(append([]byte(nil), encoded...), '\n'),
		append(append([]byte(nil), encoded...), []byte(`{}`)...),
		append(append([]byte(nil), encoded...), 'x'),
		[]byte(`{"unknown":true}`),
	}
	for index, payload := range invalid {
		if _, err := ParseCanonicalRoutePlanSnapshot(payload); !errors.Is(err, ErrInvalidRoutePlanSnapshot) {
			t.Fatalf("invalid payload %d error = %v", index, err)
		}
	}
}

func FuzzParseCanonicalRoutePlanSnapshot(f *testing.F) {
	graph, policy := rankFixture(f, "balanced", 406)
	network := rankNetwork(f, graph, policy)
	snapshot, err := BuildRoutePlanSnapshot(RoutePlanSnapshotBuildInput{
		Graph: graph, Policy: policy, Network: network, Generation: 1,
		DefaultEntry: snapshotEntry(f, graph, policy, network, "MATCH", "", 1, 9_000),
	})
	if err != nil {
		f.Fatal(err)
	}
	encoded, err := CanonicalRoutePlanSnapshotBytes(snapshot)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(encoded)
	f.Add([]byte(`{"schema_version":1}`))
	f.Add(append([]byte(" "), encoded...))
	f.Fuzz(func(t *testing.T, payload []byte) {
		if len(payload) > MaxRoutePlanSnapshotBytes+1 {
			t.Skip()
		}
		parsed, err := ParseCanonicalRoutePlanSnapshot(payload)
		if err != nil {
			return
		}
		canonical, err := CanonicalRoutePlanSnapshotBytes(parsed)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(canonical, payload) {
			t.Fatalf("accepted non-canonical payload: %q", payload)
		}
	})
}

func snapshotEntry(
	t testing.TB,
	graph PathGraph,
	policy CanonicalPolicySpec,
	network NetworkContext,
	matchKind string,
	matchValue string,
	fingerprintSeed uint64,
	confidence uint16,
) RoutePlanSnapshotEntry {
	t.Helper()
	fingerprint := fmt.Sprintf("sha256:%064x", fingerprintSeed)
	constraint, err := ResolveRuleConstraint(RuleConstraintResolutionInput{
		Graph:  graph,
		Policy: policy,
		Evidence: RuleResolutionEvidence{
			Kind:                   RuleResolutionProfileFallback,
			OriginalPath:           policy.PreferenceOrder[0],
			MatchedRuleFingerprint: fingerprint,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	scope, err := BuildCandidateScope(graph, policy, constraint)
	if err != nil {
		t.Fatal(err)
	}
	input := rankInput(graph, policy, network, unknownRankHealth(network.OpaqueID))
	input.Flow.MatchKey = RouteMatchKey{Kind: matchKind, Value: matchValue}
	plan, err := Rank(input)
	if err != nil {
		t.Fatal(err)
	}
	plan.ConfidenceBPS = confidence
	return RoutePlanSnapshotEntry{Constraint: constraint, Scope: scope, Plan: plan}
}
